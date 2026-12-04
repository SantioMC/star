package server

import (
	"log/slog"
	"sync"

	"github.com/gofiber/fiber/v3"
	"github.com/tubblelive/star/internal/audit"
	"github.com/tubblelive/star/internal/importer"
	"github.com/tubblelive/star/internal/server/common"
	"github.com/tubblelive/star/internal/server/request"
	"github.com/tubblelive/star/internal/server/types"
)

var importLock sync.Mutex

func importUsers(ctx fiber.Ctx) error {
	star := common.GetState(ctx)

	requesterID, err := request.GetUserID(ctx)
	if err != nil {
		return err
	}

	var data types.ImportUsersRequest
	if err := ctx.Bind().Body(&data); err != nil {
		return err
	}

	importLock.Lock()
	defer importLock.Unlock()

	result, err := importer.Users(ctx, star.Database, star.Settings.Load(), data.Users)
	if err != nil {
		return err
	}

	slog.Info("users imported", "imported", result.Imported, "failed", len(result.Failed), "by", requesterID)
	audit.Log(ctx, audit.UserImport, audit.With("imported", result.Imported), audit.With("failed", len(result.Failed)))

	return ctx.JSON(result)
}
