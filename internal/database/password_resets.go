package database

import (
	"context"
	"time"

	"github.com/tubblelive/star/internal/cryptography"
	"github.com/tubblelive/star/internal/password"
	"github.com/tubblelive/star/internal/tampering"
	"github.com/vinovest/sqlx"
)

const PasswordResetKey = "pwr"

type PasswordReset struct {
	tampering.Seal
	ID        string    `json:"id"`
	UserID    string    `json:"user_id" db:"user_id"`
	EmailID   *string   `json:"email_id" db:"email_id"`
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
	var issued bool

	err := db.transaction(ctx, db.DB(), func(tx sqlx.ExtContext) error {
		var err error
		issued, err = issueUserToken[PasswordReset](ctx, db, tx, reset.ID, reset.UserID, reset.Token, reset.ExpiresAt, reset.CreatedAt)

		if err != nil || !issued {
			return err
		}

		_, err = sealedUpdate[PasswordReset](
			ctx,
			db,
			tx,
			[]string{reset.ID},
			`UPDATE password_resets SET email_id = $1 WHERE id = ANY($2)`,
			reset.EmailID,
		)

		return err
	})

	return issued, err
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

	if reset.EmailID != nil {
		if err := db.verifyResetEmail(ctx, tx, reset.UserID, *reset.EmailID); err != nil {
			return false, err
		}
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
