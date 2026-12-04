package importer

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/tubblelive/star/internal/database"
)

var ErrNotUploading = errors.New("this import is no longer accepting uploads")
var ErrTooLarge = errors.New("imports may be at most 2 GiB after compression")
var ErrEmptyUpload = errors.New("nothing has been uploaded for this import yet")
var ErrJobFinished = errors.New("this import has already finished")

type OffsetError struct {
	Expected int64
}

func (e *OffsetError) Error() string {
	return fmt.Sprintf("the upload must continue from byte %d", e.Expected)
}

var uploads sync.Mutex

func uploadDir() string {
	return filepath.Join(os.TempDir(), "star-imports")
}

func uploadPath(id string) string {
	return filepath.Join(uploadDir(), id)
}

func removeUpload(id string) {
	if err := os.Remove(uploadPath(id)); err != nil && !errors.Is(err, os.ErrNotExist) {
		slog.Error("failed to remove import upload", "job", id, "err", err)
	}
}

func uploadExists(id string) bool {
	_, err := os.Stat(uploadPath(id))
	return err == nil
}

func CreateJob(ctx context.Context, db *database.Database, fileName string, userID string) (*database.ImportJob, error) {
	if err := os.MkdirAll(uploadDir(), 0o700); err != nil {
		return nil, err
	}

	job := &database.ImportJob{
		ID:        database.CreateID(database.ImportJobKey),
		Status:    database.ImportStatusUploading,
		FileName:  filepath.Base(fileName),
		NextLine:  1,
		CreatedBy: &userID,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	file, err := os.OpenFile(uploadPath(job.ID), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return nil, err
	}

	if err := file.Close(); err != nil {
		return nil, err
	}

	if err := db.CreateImportJob(ctx, job); err != nil {
		removeUpload(job.ID)
		return nil, err
	}

	return job, nil
}

func AppendChunk(ctx context.Context, db *database.Database, id string, offset int64, data []byte) (*database.ImportJob, error) {
	uploads.Lock()
	defer uploads.Unlock()

	job := db.GetImportJob(ctx, id)
	if job == nil || job.Status != database.ImportStatusUploading {
		return job, ErrNotUploading
	}

	size := int64(len(data))
	if offset+size == job.UploadedBytes {
		return job, nil
	} else if offset != job.UploadedBytes {
		return job, &OffsetError{Expected: job.UploadedBytes}
	} else if offset+size > 2<<30 {
		return job, ErrTooLarge
	}

	if err := writeAt(uploadPath(id), offset, data); err != nil {
		return job, err
	}

	if _, err := db.AppendImportUpload(ctx, id, offset, size); err != nil {
		return job, err
	}

	job.UploadedBytes += size
	return job, nil
}

func writeAt(path string, offset int64, data []byte) error {
	file, err := os.OpenFile(path, os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}

	defer file.Close()

	if err := file.Truncate(offset); err != nil {
		return err
	}

	if _, err := file.WriteAt(data, offset); err != nil {
		return err
	}

	return file.Close()
}

func Queue(ctx context.Context, db *database.Database, id string) error {
	uploads.Lock()
	defer uploads.Unlock()

	job := db.GetImportJob(ctx, id)
	if job == nil || job.Status != database.ImportStatusUploading {
		return ErrNotUploading
	} else if job.UploadedBytes == 0 {
		return ErrEmptyUpload
	}

	queued, err := db.TransitionImportJob(ctx, id, []database.ImportStatus{database.ImportStatusUploading}, database.ImportStatusQueued, nil)
	if err != nil {
		return err
	} else if !queued {
		return ErrNotUploading
	}

	wakeWorker()
	return nil
}

func Cancel(ctx context.Context, db *database.Database, id string) error {
	uploads.Lock()
	defer uploads.Unlock()

	job := db.GetImportJob(ctx, id)
	if job == nil {
		return ErrJobFinished
	}

	cancelled, err := db.TransitionImportJob(ctx, id, database.ImportStatusesActive, database.ImportStatusCancelled, nil)
	if err != nil {
		return err
	} else if !cancelled {
		return ErrJobFinished
	}

	if job.Status != database.ImportStatusRunning {
		removeUpload(id)
	}

	return nil
}
