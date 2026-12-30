package database

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"time"

	"github.com/lib/pq"
	"github.com/vinovest/sqlx"
)

func issueUserToken[E any, T sealable[E]](
	ctx context.Context,
	db *Database,
	q sqlx.ExtContext,
	id string,
	userID string,
	token string,
	expiresAt time.Time,
	createdAt time.Time,
) (bool, error) {
	table := T(new(E)).SealTable()
	var issued int64

	err := db.transaction(ctx, q, func(tx sqlx.ExtContext) error {
		result, err := tx.ExecContext(
			ctx,
			`
			INSERT INTO `+table+` (id, user_id, token, expires_at, created_at)
			VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (user_id) DO UPDATE
			SET id = EXCLUDED.id, token = EXCLUDED.token, expires_at = EXCLUDED.expires_at, created_at = EXCLUDED.created_at
			WHERE `+table+`.created_at < $6
			`,
			id,
			userID,
			db.config.Keys.Hash(token),
			expiresAt,
			createdAt,
			createdAt.Add(-time.Minute),
		)

		if err != nil {
			return err
		}

		if issued, err = result.RowsAffected(); err != nil || issued == 0 {
			return err
		}

		return reseal[E, T](ctx, db, tx, []string{id}, nil)
	})

	return issued > 0, err
}

func userTokenByValue[E any, T sealable[E]](ctx context.Context, db *Database, token string) *E {
	table := T(new(E)).SealTable()
	row, err := one[E](
		ctx,
		db,
		db.DB(),
		`SELECT * FROM `+table+` WHERE token = ANY($1) AND expires_at > $2 LIMIT 1`,
		pq.StringArray(db.config.Keys.Hashes(token)),
		time.Now(),
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil
	} else if err != nil {
		slog.Error("failed to get user token", "table", table, "err", err)
		return nil
	}

	return &row
}

func consumeUserToken[E any, T sealable[E]](ctx context.Context, execer sqlx.ExecerContext, id string) (bool, error) {
	consumed, err := execer.ExecContext(
		ctx,
		`DELETE FROM `+T(new(E)).SealTable()+` WHERE id = $1 AND expires_at > $2`,
		id,
		time.Now(),
	)

	if err != nil {
		return false, err
	}

	affected, err := consumed.RowsAffected()
	return affected > 0, err
}

func deleteExpiredUserTokens[E any, T sealable[E]](ctx context.Context, db *Database) (int64, error) {
	result, err := db.DB().ExecContext(
		ctx,
		`DELETE FROM `+T(new(E)).SealTable()+` WHERE expires_at < $1`,
		time.Now(),
	)

	if err != nil {
		return 0, err
	}

	return result.RowsAffected()
}
