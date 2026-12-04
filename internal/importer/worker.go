package importer

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"time"

	"github.com/tubblelive/star/internal/audit"
	"github.com/tubblelive/star/internal/database"
	"github.com/tubblelive/star/internal/state"
)

var errInterrupted = errors.New("the import was interrupted")

var wake = make(chan struct{}, 1)

type countingReader struct {
	reader io.Reader
	read   int64
}

func (c *countingReader) Read(buffer []byte) (int, error) {
	count, err := c.reader.Read(buffer)
	c.read += int64(count)
	return count, err
}

type run struct {
	star     *state.StarServer
	job      *database.ImportJob
	counter  *countingReader
	progress database.ImportProgress
	rows     []json.RawMessage
	lines    []int64
	invalid  []database.ImportFailure
}

func wakeWorker() {
	select {
	case wake <- struct{}{}:
	default:
	}
}

func StartWorker(star *state.StarServer) {
	recoverJobs(context.Background(), star)

	go func() {
		ticker := time.NewTicker(time.Minute)

		for {
			select {
			case <-wake:
			case <-ticker.C:
				sweep(context.Background(), star)
			}

			if !star.Restoring.Load() {
				drain(context.Background(), star)
			}
		}
	}()

	wakeWorker()
}

func recoverJobs(ctx context.Context, star *state.StarServer) {
	jobs, err := star.Database.GetImportJobsByStatus(ctx, []database.ImportStatus{database.ImportStatusRunning, database.ImportStatusQueued})
	if err != nil {
		slog.Error("failed to load unfinished imports", "err", err)
		return
	}

	for _, job := range jobs {
		if !uploadExists(job.ID) {
			fail(ctx, star, &job, "Star restarted and the uploaded file is no longer available, upload it again to continue")
			continue
		}

		if _, err := star.Database.TransitionImportJob(ctx, job.ID, []database.ImportStatus{database.ImportStatusRunning}, database.ImportStatusQueued, nil); err != nil {
			slog.Error("failed to requeue import", "job", job.ID, "err", err)
		}
	}
}

func sweep(ctx context.Context, star *state.StarServer) {
	jobs, err := star.Database.GetImportJobsByStatus(ctx, []database.ImportStatus{database.ImportStatusUploading})
	if err != nil {
		slog.Error("failed to load pending import uploads", "err", err)
		return
	}

	for _, job := range jobs {
		if time.Since(job.UpdatedAt) > time.Hour {
			fail(ctx, star, &job, "The upload stopped before it finished")
		}
	}

	if err := star.Database.DeleteImportJobsFinishedBefore(ctx, time.Now().AddDate(0, 0, -30)); err != nil {
		slog.Error("failed to delete old imports", "err", err)
	}
}

func drain(ctx context.Context, star *state.StarServer) {
	for !star.Restoring.Load() {
		job, err := star.Database.ClaimImportJob(ctx)
		if err != nil {
			slog.Error("failed to claim an import", "err", err)
			return
		} else if job == nil {
			return
		}

		process(ctx, star, job)
	}
}

func process(ctx context.Context, star *state.StarServer, job *database.ImportJob) {
	slog.Info("import started", "job", job.ID, "file", job.FileName, "from_line", job.NextLine)

	err := execute(ctx, star, job)
	if errors.Is(err, errInterrupted) {
		return
	}

	if err != nil {
		slog.Error("import failed", "job", job.ID, "err", err)
		fail(ctx, star, job, "The import stopped unexpectedly, check the server logs for details")
		return
	}

	finished, err := star.Database.TransitionImportJob(ctx, job.ID, []database.ImportStatus{database.ImportStatusRunning}, database.ImportStatusSucceeded, nil)
	if err != nil {
		slog.Error("failed to finish import", "job", job.ID, "err", err)
	}

	removeUpload(job.ID)

	if finished {
		finish(ctx, star, job.ID, database.ImportStatusSucceeded)
	}
}

func execute(ctx context.Context, star *state.StarServer, job *database.ImportJob) error {
	file, err := os.Open(uploadPath(job.ID))
	if err != nil {
		return err
	}

	defer file.Close()

	current := &run{
		star:    star,
		job:     job,
		counter: &countingReader{reader: file},
		progress: database.ImportProgress{
			NextLine: job.NextLine,
			Imported: job.Imported,
			Failed:   job.Failed,
		},
	}

	reader, err := decompress(current.counter)
	if err != nil {
		return err
	}

	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)

	line := int64(0)
	for scanner.Scan() {
		line++
		if line < job.NextLine {
			continue
		}

		current.add(line, scanner.Bytes())

		if len(current.rows) >= 1000 {
			if err := current.flush(ctx, line); err != nil {
				return err
			}
		}
	}

	if errors.Is(scanner.Err(), bufio.ErrTooLong) {
		current.invalid = append(current.invalid, database.ImportFailure{
			Line:   line + 1,
			Reason: "line is longer than 1 MB, the rest of the file was skipped",
		})
	} else if scanner.Err() != nil {
		return scanner.Err()
	}

	return current.flush(ctx, line)
}

func decompress(counter *countingReader) (io.Reader, error) {
	buffered := bufio.NewReader(counter)
	magic, err := buffered.Peek(2)

	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}

	if bytes.Equal(magic, []byte{0x1f, 0x8b}) {
		return gzip.NewReader(buffered)
	}

	return buffered, nil
}

func (r *run) add(line int64, raw []byte) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return
	}

	if !json.Valid(trimmed) {
		r.invalid = append(r.invalid, database.ImportFailure{Line: line, Reason: "line is not valid JSON"})
		return
	}

	r.rows = append(r.rows, bytes.Clone(trimmed))
	r.lines = append(r.lines, line)
}

func (r *run) flush(ctx context.Context, line int64) error {
	if err := r.checkpoint(ctx); err != nil {
		return err
	}

	prepared := prepare(r.star.Settings.Load(), r.rows, r.lines)
	prepared.failures = append(prepared.failures, r.invalid...)

	progress, err := r.commit(ctx, prepared, line)
	if err != nil {
		return err
	}

	r.progress = progress
	r.rows = nil
	r.lines = nil
	r.invalid = nil
	return nil
}

func (r *run) checkpoint(ctx context.Context) error {
	if r.star.Restoring.Load() {
		if _, err := r.star.Database.TransitionImportJob(ctx, r.job.ID, []database.ImportStatus{database.ImportStatusRunning}, database.ImportStatusQueued, nil); err != nil {
			return err
		}

		return errInterrupted
	}

	current := r.star.Database.GetImportJob(ctx, r.job.ID)
	if current == nil || current.Status != database.ImportStatusRunning {
		removeUpload(r.job.ID)
		return errInterrupted
	}

	return nil
}

func (r *run) commit(ctx context.Context, prepared *batch, line int64) (database.ImportProgress, error) {
	var next database.ImportProgress

	checkpoint := func(conflicts map[string]database.ImportConflict) (string, *database.ImportProgress) {
		imported, failures := prepared.resolve(conflicts)
		next = database.ImportProgress{
			BytesRead: r.counter.read,
			NextLine:  line + 1,
			Imported:  r.progress.Imported + imported,
			Failed:    r.progress.Failed + int64(len(failures)),
			Failures:  failures,
		}

		return r.job.ID, &next
	}

	var err error
	for attempt := range 3 {
		if err = r.star.Database.ImportIdentities(ctx, prepared.identities, checkpoint); err == nil {
			return next, nil
		}

		slog.Warn("import batch failed, retrying", "job", r.job.ID, "attempt", attempt+1, "err", err)
		time.Sleep(time.Duration(attempt+1) * 2 * time.Second)
	}

	return next, err
}

func fail(ctx context.Context, star *state.StarServer, job *database.ImportJob, message string) {
	failed, err := star.Database.TransitionImportJob(ctx, job.ID, database.ImportStatusesActive, database.ImportStatusFailed, &message)
	if err != nil {
		slog.Error("failed to mark import as failed", "job", job.ID, "err", err)
	}

	removeUpload(job.ID)

	if failed {
		finish(ctx, star, job.ID, database.ImportStatusFailed)
	}
}

func finish(ctx context.Context, star *state.StarServer, id string, status database.ImportStatus) {
	job := star.Database.GetImportJob(ctx, id)
	if job == nil {
		return
	}

	slog.Info("import finished", "job", job.ID, "status", status, "imported", job.Imported, "failed", job.Failed)
	audit.LogSystem(
		ctx,
		star,
		audit.UserImportFinish,
		audit.On(audit.TargetImport, job.ID, job.FileName),
		audit.With("status", status),
		audit.With("imported", job.Imported),
		audit.With("failed", job.Failed),
	)
}
