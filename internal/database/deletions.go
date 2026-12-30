package database

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/tubblelive/star/internal/cryptography"
	"github.com/tubblelive/star/internal/tampering"
	"github.com/vinovest/sqlx"
)

const UserDeletionKey = "del"
const DeletionRequestKey = "delr"

type UserDeletion struct {
	tampering.Seal
	ID              string    `json:"id"`
	UserID          string    `json:"user_id" db:"user_id"`
	RequestedBy     *string   `json:"requested_by" db:"requested_by"`
	RequestedByName *string   `json:"requested_by_name" db:"requested_by_name" seal:"-"`
	ScheduledFor    time.Time `json:"scheduled_for" db:"scheduled_for"`
	CreatedAt       time.Time `json:"created_at" db:"created_at"`
}

func (d *UserDeletion) SealTable() string {
	return "user_deletions"
}

func (d *UserDeletion) SealID() string {
	return d.ID
}

type DeletionRequest struct {
	tampering.Seal
	ID        string    `json:"id"`
	UserID    string    `json:"user_id" db:"user_id"`
	Token     string    `json:"-"`
	ExpiresAt time.Time `json:"expires_at" db:"expires_at"`
	CreatedAt time.Time `json:"created_at" db:"created_at"`
}

func (r *DeletionRequest) SealTable() string {
	return "deletion_requests"
}

func (r *DeletionRequest) SealID() string {
	return r.ID
}

func (r *DeletionRequest) SealDisposable() {}

func CreateDeletionRequestToken() string {
	return cryptography.CreateSecureString(48)
}

func (db *Database) GetUserDeletion(ctx context.Context, userID string) (*UserDeletion, error) {
	deletion, err := one[UserDeletion](
		ctx,
		db,
		db.DB(),
		`
		SELECT deletions.*, requester.name AS requested_by_name
		FROM user_deletions deletions
		LEFT JOIN users requester ON requester.id = deletions.requested_by
		WHERE deletions.user_id = $1
		`,
		userID,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}

	return &deletion, nil
}

func (db *Database) ScheduleUserDeletion(ctx context.Context, deletion *UserDeletion) error {
	tx, err := db.DB().BeginTxx(ctx, nil)
	if err != nil {
		return err
	}

	defer tx.Rollback()

	if err := db.scheduleUserDeletion(ctx, tx, deletion); err != nil {
		return err
	}

	return tx.Commit()
}

func (db *Database) scheduleUserDeletion(ctx context.Context, tx *sqlx.Tx, deletion *UserDeletion) error {
	if _, err := tx.ExecContext(ctx, `SELECT id FROM users WHERE id = $1 FOR UPDATE`, deletion.UserID); err != nil {
		return err
	}

	result, err := tx.ExecContext(
		ctx,
		`
		INSERT INTO user_deletions (id, user_id, requested_by, scheduled_for, created_at)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (user_id) DO NOTHING
		`,
		deletion.ID,
		deletion.UserID,
		deletion.RequestedBy,
		deletion.ScheduledFor,
		deletion.CreatedAt,
	)

	if err != nil {
		return err
	}

	inserted, err := result.RowsAffected()
	if err != nil {
		return err
	} else if inserted == 0 {
		return ErrDuplicate
	}

	if err := reseal[UserDeletion](ctx, db, tx, []string{deletion.ID}, nil); err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM deletion_requests WHERE user_id = $1`, deletion.UserID); err != nil {
		return err
	}

	return db.revokeUserSessions(ctx, tx, deletion.UserID, RevocationReasonUserDeletionScheduled)
}

func (db *Database) CancelUserDeletion(ctx context.Context, userID string) (bool, error) {
	result, err := db.DB().ExecContext(ctx, `DELETE FROM user_deletions WHERE user_id = $1`, userID)
	if err != nil {
		return false, err
	}

	affected, err := result.RowsAffected()
	return affected > 0, err
}

func (db *Database) CompleteDeletionRestore(ctx context.Context, loginFlow *LoginFlow) (bool, error) {
	tx, err := db.DB().BeginTxx(ctx, nil)
	if err != nil {
		return false, err
	}

	defer tx.Rollback()

	if consumed, err := consumeLoginFlow(ctx, tx, loginFlow, StageRestore); err != nil || !consumed {
		return false, err
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM user_deletions WHERE user_id = $1`, loginFlow.UserID); err != nil {
		return false, err
	}

	return true, tx.Commit()
}

func (db *Database) GetDueUserDeletions(ctx context.Context) ([]UserDeletion, error) {
	return list[UserDeletion](
		ctx,
		db,
		db.DB(),
		`SELECT * FROM user_deletions WHERE scheduled_for <= $1 ORDER BY scheduled_for LIMIT 100`,
		time.Now(),
	)
}

func (db *Database) DeleteScheduledUser(ctx context.Context, deletion *UserDeletion) (bool, error) {
	tx, err := db.DB().BeginTxx(ctx, nil)
	if err != nil {
		return false, err
	}

	defer tx.Rollback()

	due, err := list[UserDeletion](
		ctx,
		db,
		tx,
		`SELECT * FROM user_deletions WHERE id = $1 AND user_id = $2 AND scheduled_for <= $3 FOR UPDATE`,
		deletion.ID,
		deletion.UserID,
		time.Now(),
	)

	if err != nil || len(due) == 0 {
		return false, err
	}

	if err := db.deleteUser(ctx, tx, deletion.UserID); err != nil {
		return false, err
	}

	return true, tx.Commit()
}

func (db *Database) GetDeletionRequestByToken(ctx context.Context, token string) *DeletionRequest {
	return userTokenByValue[DeletionRequest](ctx, db, token)
}

func (db *Database) IssueDeletionRequest(ctx context.Context, request *DeletionRequest) (bool, error) {
	return issueUserToken[DeletionRequest](ctx, db, db.DB(), request.ID, request.UserID, request.Token, request.ExpiresAt, request.CreatedAt)
}

func (db *Database) ConfirmDeletionRequest(ctx context.Context, request *DeletionRequest, deletion *UserDeletion) (bool, error) {
	tx, err := db.DB().BeginTxx(ctx, nil)
	if err != nil {
		return false, err
	}

	defer tx.Rollback()

	if consumed, err := consumeUserToken[DeletionRequest](ctx, tx, request.ID); err != nil || !consumed {
		return false, err
	}

	if err := db.scheduleUserDeletion(ctx, tx, deletion); err != nil {
		return false, err
	}

	return true, tx.Commit()
}

func (db *Database) DeleteExpiredDeletionRequests(ctx context.Context) (int64, error) {
	return deleteExpiredUserTokens[DeletionRequest](ctx, db)
}
