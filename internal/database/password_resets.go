package database

import (
	"context"
	"time"

	"github.com/tubblelive/star/internal/cryptography"
	"github.com/tubblelive/star/internal/password"
	"github.com/tubblelive/star/internal/tampering"
)

const PasswordResetKey = "pwr"

type PasswordReset struct {
	tampering.Seal
	ID        string    `json:"id"`
	UserID    string    `json:"user_id" db:"user_id"`
	Token     string    `json:"-"`
	ExpiresAt time.Time `json:"expires_at" db:"expires_at"`
	CreatedAt time.Time `json:"created_at" db:"created_at"`
}

func (r *PasswordReset) SealTable() string {
	return "password_resets"
}

func (r *PasswordReset) SealID() string {
	return r.ID
}

func (r *PasswordReset) SealDisposable() {}

func CreatePasswordResetToken() string {
	return cryptography.CreateSecureString(48)
}

func (db *Database) GetPasswordResetByToken(ctx context.Context, token string) *PasswordReset {
	return userTokenByValue[PasswordReset](ctx, db, token)
}

func (db *Database) IssuePasswordReset(ctx context.Context, reset *PasswordReset) (bool, error) {
	return issueUserToken[PasswordReset](ctx, db, reset.ID, reset.UserID, reset.Token, reset.ExpiresAt, reset.CreatedAt)
}

func (db *Database) CompletePasswordReset(ctx context.Context, reset *PasswordReset, hashed string, alg password.Algorithm) (bool, error) {
	tx, err := db.DB().BeginTxx(ctx, nil)
	if err != nil {
		return false, err
	}

	defer tx.Rollback()

	if consumed, err := consumeUserToken[PasswordReset](ctx, tx, reset.ID); err != nil || !consumed {
		return false, err
	}

	accounts, err := list[Account](
		ctx,
		db,
		tx,
		`SELECT * FROM accounts WHERE user_id = $1 AND type = 'internal' AND password IS NOT NULL FOR UPDATE`,
		reset.UserID,
	)

	if err != nil {
		return false, err
	}

	updated, err := sealedUpdate[Account](
		ctx,
		db,
		tx,
		idsOf(accounts),
		`UPDATE accounts SET password = $1, password_alg = $2, password_change_required = FALSE WHERE id = ANY($3)`,
		hashed,
		alg,
	)

	if err != nil || updated == 0 {
		return false, err
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM login_attempts WHERE user_id = $1`, reset.UserID); err != nil {
		return false, err
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = $1`, reset.UserID); err != nil {
		return false, err
	}

	if err := db.revokeAuthorizations(ctx, tx, &reset.UserID); err != nil {
		return false, err
	}

	if err := db.revokeUser(ctx, tx, reset.UserID, RevocationReasonPasswordReset); err != nil {
		return false, err
	}

	return true, tx.Commit()
}

func (db *Database) DeleteExpiredPasswordResets(ctx context.Context) (int64, error) {
	return deleteExpiredUserTokens[PasswordReset](ctx, db)
}
