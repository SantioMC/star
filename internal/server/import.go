package server

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strconv"

	"github.com/gofiber/fiber/v3"
	"github.com/tubblelive/star/internal/audit"
	"github.com/tubblelive/star/internal/database"
	"github.com/tubblelive/star/internal/importer"
	"github.com/tubblelive/star/internal/openid"
	"github.com/tubblelive/star/internal/permission"
	"github.com/tubblelive/star/internal/server/common"
	"github.com/tubblelive/star/internal/server/middleware"
	"github.com/tubblelive/star/internal/server/request"
	"github.com/tubblelive/star/internal/server/transformer"
	"github.com/tubblelive/star/internal/server/types"
)

func importRouter(router fiber.Router) {
	readScope := middleware.RequireScope(openid.ScopeAdminUsersRead)
	writeScope := middleware.RequireScope(openid.ScopeAdminUsersWrite)
	importPermission := middleware.RequirePermission(permission.PermissionAdminImportUsers)

	router.Get("/jobs", middleware.RequireAuth, readScope, importPermission, getImportJobs)
	router.Post("/jobs", middleware.RequireAuth, writeScope, importPermission, createImportJob)
	router.Get("/jobs/:job", middleware.RequireAuth, readScope, importPermission, getImportJob)
	router.Put("/jobs/:job/upload", middleware.RequireAuth, writeScope, importPermission, uploadImportChunk)
	router.Post("/jobs/:job/start", middleware.RequireAuth, writeScope, importPermission, startImportJob)
	router.Post("/jobs/:job/cancel", middleware.RequireAuth, writeScope, importPermission, cancelImportJob)
	router.Get("/jobs/:job/failures", middleware.RequireAuth, readScope, importPermission, downloadImportFailures)
}

func importJob(ctx fiber.Ctx) (*database.ImportJob, error) {
	job := common.GetState(ctx).Database.GetImportJob(ctx, ctx.Params("job"))
	if job == nil {
		return nil, fiber.NewError(404, "Import not found")
	}

	return job, nil
}

func importTarget(job *database.ImportJob) audit.Option {
	return audit.On(audit.TargetImport, job.ID, job.FileName)
}

func importError(err error) error {
	var offset *importer.OffsetError

	switch {
	case errors.As(err, &offset):
		return fiber.NewError(409, offset.Error())
	case errors.Is(err, importer.ErrTooLarge):
		return fiber.NewError(413, err.Error())
	case errors.Is(err, importer.ErrNotUploading), errors.Is(err, importer.ErrJobFinished):
		return fiber.NewError(409, err.Error())
	case errors.Is(err, importer.ErrEmptyUpload):
		return fiber.NewError(400, err.Error())
	}

	return err
}

func getImportJobs(ctx fiber.Ctx) error {
	jobs, err := common.GetState(ctx).Database.GetImportJobs(ctx, 10)
	if err != nil {
		return err
	}

	return ctx.JSON(jobs)
}

func createImportJob(ctx fiber.Ctx) error {
	star := common.GetState(ctx)

	requesterID, err := request.GetUserID(ctx)
	if err != nil {
		return err
	}

	var data types.CreateImportJobRequest
	if err := ctx.Bind().Body(&data); err != nil {
		return err
	}

	job, err := importer.CreateJob(ctx, star.Database, data.FileName, requesterID)
	if err != nil {
		return err
	}

	return ctx.JSON(job)
}

func getImportJob(ctx fiber.Ctx) error {
	job, err := importJob(ctx)
	if err != nil {
		return err
	}

	failures, err := common.GetState(ctx).Database.GetImportFailures(ctx, job.ID, 0, 50)
	if err != nil {
		return err
	}

	return ctx.JSON(transformer.ImportJobDetail{ImportJob: *job, Failures: failures})
}

func uploadImportChunk(ctx fiber.Ctx) error {
	offset, err := strconv.ParseInt(ctx.Query("offset"), 10, 64)
	if err != nil || offset < 0 {
		return fiber.NewError(400, "A valid offset is required")
	}

	body := ctx.Body()
	if len(body) == 0 {
		return fiber.NewError(400, "The upload chunk is empty")
	}

	job, err := importer.AppendChunk(ctx, common.GetState(ctx).Database, ctx.Params("job"), offset, body)
	if err != nil {
		return importError(err)
	}

	return ctx.JSON(job)
}

func startImportJob(ctx fiber.Ctx) error {
	star := common.GetState(ctx)

	job, err := importJob(ctx)
	if err != nil {
		return err
	}

	if err := importer.Queue(ctx, star.Database, job.ID); err != nil {
		return importError(err)
	}

	slog.Info("import queued", "job", job.ID, "file", job.FileName, "bytes", job.UploadedBytes)
	audit.Log(ctx, audit.UserImport, importTarget(job), audit.With("uploaded_bytes", job.UploadedBytes))

	return ctx.JSON(star.Database.GetImportJob(ctx, job.ID))
}

func cancelImportJob(ctx fiber.Ctx) error {
	star := common.GetState(ctx)

	job, err := importJob(ctx)
	if err != nil {
		return err
	}

	if err := importer.Cancel(ctx, star.Database, job.ID); err != nil {
		return importError(err)
	}

	audit.Log(ctx, audit.UserImportCancel, importTarget(job))
	return ctx.JSON(star.Database.GetImportJob(ctx, job.ID))
}

func downloadImportFailures(ctx fiber.Ctx) error {
	star := common.GetState(ctx)

	job, err := importJob(ctx)
	if err != nil {
		return err
	}

	ctx.Set(fiber.HeaderContentType, "application/x-ndjson")
	ctx.Attachment(job.ID + "-failures.jsonl")

	return ctx.SendStreamWriter(func(writer *bufio.Writer) {
		encoder := json.NewEncoder(writer)
		after := int64(0)

		for {
			failures, err := star.Database.GetImportFailures(context.Background(), job.ID, after, 5000)
			if err != nil {
				slog.Error("failed to stream import failures", "job", job.ID, "err", err)
				return
			}

			for _, failure := range failures {
				if err := encoder.Encode(failure); err != nil {
					return
				}
			}

			if len(failures) < 5000 {
				return
			}

			after = failures[len(failures)-1].Line
		}
	})
}
