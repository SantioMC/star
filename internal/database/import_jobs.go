package database

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"slices"
	"time"

	"github.com/lib/pq"
	"github.com/vinovest/sqlx"
)

const ImportJobKey = "imp"

type ImportStatus string

const (
	ImportStatusUploading ImportStatus = "uploading"
	ImportStatusQueued    ImportStatus = "queued"
	ImportStatusRunning   ImportStatus = "running"
	ImportStatusSucceeded ImportStatus = "succeeded"
	ImportStatusFailed    ImportStatus = "failed"
	ImportStatusCancelled ImportStatus = "cancelled"
)

var ImportStatusesActive = []ImportStatus{ImportStatusUploading, ImportStatusQueued, ImportStatusRunning}

type ImportJob struct {
	ID            string       `json:"id"`
	Status        ImportStatus `json:"status"`
	FileName      string       `json:"file_name" db:"file_name"`
	UploadedBytes int64        `json:"uploaded_bytes" db:"uploaded_bytes"`
	BytesRead     int64        `json:"bytes_read" db:"bytes_read"`
	NextLine      int64        `json:"next_line" db:"next_line"`
	Imported      int64        `json:"imported"`
	Failed        int64        `json:"failed"`
	Error         *string      `json:"error_message" db:"error"`
	CreatedBy     *string      `json:"created_by" db:"created_by"`
	CreatedAt     time.Time    `json:"created_at" db:"created_at"`
	UpdatedAt     time.Time    `json:"updated_at" db:"updated_at"`
	StartedAt     *time.Time   `json:"started_at" db:"started_at"`
	FinishedAt    *time.Time   `json:"finished_at" db:"finished_at"`
}

type ImportFailure struct {
	JobID  string `json:"-" db:"job_id"`
	Line   int64  `json:"line"`
	UserID string `json:"id" db:"user_id"`
	Reason string `json:"reason"`
}

type ImportProgress struct {
	BytesRead int64
	NextLine  int64
	Imported  int64
	Failed    int64
	Failures  []ImportFailure
}

func (db *Database) CreateImportJob(ctx context.Context, job *ImportJob) error {
	_, err := db.DB().ExecContext(
		ctx,
		`
		INSERT INTO import_jobs (id, status, file_name, created_by, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $5)
		`,
		job.ID,
		job.Status,
		job.FileName,
		job.CreatedBy,
		job.CreatedAt,
	)

	return err
}

func (db *Database) GetImportJob(ctx context.Context, id string) *ImportJob {
	job, err := one[ImportJob](ctx, db, db.DB(), `SELECT * FROM import_jobs WHERE id = $1`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	} else if err != nil {
		slog.Error("failed to get import job", "err", err)
		return nil
	}

	return &job
}

func (db *Database) GetImportJobs(ctx context.Context, limit int) ([]ImportJob, error) {
	return list[ImportJob](ctx, db, db.DB(), `SELECT * FROM import_jobs ORDER BY created_at DESC LIMIT $1`, limit)
}

func (db *Database) GetImportJobsByStatus(ctx context.Context, statuses []ImportStatus) ([]ImportJob, error) {
	return list[ImportJob](
		ctx,
		db,
		db.DB(),
		`SELECT * FROM import_jobs WHERE status = ANY($1) ORDER BY created_at`,
		pq.StringArray(statusStrings(statuses)),
	)
}

func (db *Database) AppendImportUpload(ctx context.Context, id string, offset int64, size int64) (bool, error) {
	result, err := db.DB().ExecContext(
		ctx,
		`
		UPDATE import_jobs SET uploaded_bytes = uploaded_bytes + $3, updated_at = $4
		WHERE id = $1 AND status = $5 AND uploaded_bytes = $2
		`,
		id,
		offset,
		size,
		time.Now(),
		ImportStatusUploading,
	)

	if err != nil {
		return false, err
	}

	affected, err := result.RowsAffected()
	return affected > 0, err
}

func (db *Database) TransitionImportJob(ctx context.Context, id string, from []ImportStatus, to ImportStatus, message *string) (bool, error) {
	now := time.Now()

	var finished *time.Time
	if !slices.Contains(ImportStatusesActive, to) {
		finished = &now
	}

	result, err := db.DB().ExecContext(
		ctx,
		`
		UPDATE import_jobs SET status = $2, error = $3, updated_at = $4, finished_at = $5
		WHERE id = $1 AND status = ANY($6)
		`,
		id,
		to,
		message,
		now,
		finished,
		pq.StringArray(statusStrings(from)),
	)

	if err != nil {
		return false, err
	}

	affected, err := result.RowsAffected()
	return affected > 0, err
}

func (db *Database) ClaimImportJob(ctx context.Context) (*ImportJob, error) {
	job, err := one[ImportJob](
		ctx,
		db,
		db.DB(),
		`
		UPDATE import_jobs SET status = $1, started_at = COALESCE(started_at, $2), updated_at = $2
		WHERE id = (
			SELECT id FROM import_jobs WHERE status = $3 ORDER BY created_at LIMIT 1 FOR UPDATE SKIP LOCKED
		)
		RETURNING *
		`,
		ImportStatusRunning,
		time.Now(),
		ImportStatusQueued,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}

	return &job, err
}

func recordImportProgress(ctx context.Context, tx sqlx.ExtContext, id string, progress *ImportProgress) error {
	if err := insertImportFailures(ctx, tx, id, progress.Failures); err != nil {
		return err
	}

	_, err := tx.ExecContext(
		ctx,
		`
		UPDATE import_jobs SET bytes_read = $2, next_line = $3, imported = $4, failed = $5, updated_at = $6
		WHERE id = $1
		`,
		id,
		progress.BytesRead,
		progress.NextLine,
		progress.Imported,
		progress.Failed,
		time.Now(),
	)

	return err
}

func insertImportFailures(ctx context.Context, tx sqlx.ExtContext, id string, failures []ImportFailure) error {
	if len(failures) == 0 {
		return nil
	}

	lines := make([]int64, len(failures))
	userIDs := make([]string, len(failures))
	reasons := make([]string, len(failures))

	for idx, failure := range failures {
		lines[idx] = failure.Line
		userIDs[idx] = failure.UserID
		reasons[idx] = failure.Reason
	}

	_, err := tx.ExecContext(
		ctx,
		`
		INSERT INTO import_failures (job_id, line, user_id, reason)
		SELECT $1, line, user_id, reason FROM unnest($2::BIGINT[], $3::TEXT[], $4::TEXT[]) AS failed(line, user_id, reason)
		ON CONFLICT DO NOTHING
		`,
		id,
		lines,
		userIDs,
		reasons,
	)

	return err
}

func (db *Database) GetImportFailures(ctx context.Context, id string, afterLine int64, limit int) ([]ImportFailure, error) {
	return list[ImportFailure](
		ctx,
		db,
		db.DB(),
		`SELECT * FROM import_failures WHERE job_id = $1 AND line > $2 ORDER BY line LIMIT $3`,
		id,
		afterLine,
		limit,
	)
}

func (db *Database) DeleteImportJobsFinishedBefore(ctx context.Context, before time.Time) error {
	return db.transaction(ctx, db.DB(), func(tx sqlx.ExtContext) error {
		ids, err := list[string](
			ctx,
			db,
			tx,
			`DELETE FROM import_jobs WHERE finished_at < $1 RETURNING id`,
			before,
		)

		if err != nil || len(ids) == 0 {
			return err
		}

		_, err = tx.ExecContext(ctx, `DELETE FROM import_failures WHERE job_id = ANY($1)`, pq.StringArray(ids))
		return err
	})
}

func (db *Database) DeleteImportFailuresFinishedBefore(ctx context.Context, before time.Time, batch int) (int64, error) {
	result, err := db.DB().ExecContext(
		ctx,
		`
		DELETE FROM import_failures
		WHERE (job_id, line) IN (
			SELECT failure.job_id, failure.line FROM import_failures failure
			LEFT JOIN import_jobs job ON job.id = failure.job_id
			WHERE job.id IS NULL OR job.finished_at < $1
			LIMIT $2
		)
		`,
		before,
		batch,
	)

	if err != nil {
		return 0, err
	}

	return result.RowsAffected()
}

func statusStrings(statuses []ImportStatus) []string {
	values := make([]string, len(statuses))
	for idx, status := range statuses {
		values[idx] = string(status)
	}

	return values
}
