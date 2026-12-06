package database

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"time"

	"github.com/tubblelive/star/internal/tampering"
)

type OpenIn string

const (
	OpenInNewTab  OpenIn = "new_tab"
	OpenInSameTab OpenIn = "same_tab"
)

var OpenInValues = []OpenIn{OpenInNewTab, OpenInSameTab}

const ShortcutKey = "sct"
const ShortcutRoleBindingKey = "srb"

type Shortcut struct {
	tampering.Seal
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	URL            string    `json:"url"`
	Description    string    `json:"description"`
	OpenIn         OpenIn    `json:"open_in" db:"open_in"`
	Folder         string    `json:"folder"`
	RoleRestricted bool      `json:"role_restricted" db:"role_restricted"`
	CreatedAt      time.Time `json:"created_at" db:"created_at"`
}

type ShortcutRoleBinding struct {
	tampering.Seal
	ID         string    `json:"id"`
	ShortcutID string    `json:"shortcut_id" db:"shortcut_id"`
	RoleID     string    `json:"role_id" db:"role_id"`
	CreatedAt  time.Time `json:"created_at" db:"created_at"`
}

func (shortcut *Shortcut) SealTable() string {
	return "shortcuts"
}

func (shortcut *Shortcut) SealID() string {
	return shortcut.ID
}

func (binding *ShortcutRoleBinding) SealTable() string {
	return "shortcut_role_bindings"
}

func (binding *ShortcutRoleBinding) SealID() string {
	return binding.ID
}

func (db *Database) GetShortcuts(ctx context.Context) []Shortcut {
	shortcuts, err := list[Shortcut](ctx, db, db.DB(), `SELECT * FROM shortcuts ORDER BY LOWER(name)`)
	if err != nil {
		slog.Error("failed to get shortcuts", "err", err)
		return []Shortcut{}
	}

	return shortcuts
}

func (db *Database) GetShortcutByID(ctx context.Context, id string) *Shortcut {
	shortcut, err := one[Shortcut](ctx, db, db.DB(), `SELECT * FROM shortcuts WHERE id = $1 LIMIT 1`, id)

	if errors.Is(err, sql.ErrNoRows) {
		return nil
	} else if err != nil {
		slog.Error("failed to get shortcut by id", "err", err)
		return nil
	}

	return &shortcut
}

func (db *Database) SaveShortcut(ctx context.Context, shortcut *Shortcut, roleIDs []string, created bool) error {
	tx, err := db.DB().BeginTxx(ctx, nil)
	if err != nil {
		return err
	}

	defer tx.Rollback()

	if created {
		err = sealedInsert[Shortcut](
			ctx,
			db,
			tx,
			shortcut.ID,
			`
			INSERT INTO shortcuts (id, name, url, description, open_in, folder, role_restricted, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			`,
			shortcut.ID,
			shortcut.Name,
			shortcut.URL,
			shortcut.Description,
			shortcut.OpenIn,
			shortcut.Folder,
			shortcut.RoleRestricted,
			shortcut.CreatedAt,
		)
	} else {
		_, err = sealedUpdate[Shortcut](
			ctx,
			db,
			tx,
			[]string{shortcut.ID},
			`
			UPDATE shortcuts
			SET name = $1, url = $2, description = $3, open_in = $4, folder = $5, role_restricted = $6
			WHERE id = ANY($7)
			`,
			shortcut.Name,
			shortcut.URL,
			shortcut.Description,
			shortcut.OpenIn,
			shortcut.Folder,
			shortcut.RoleRestricted,
		)
	}

	if err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM shortcut_role_bindings WHERE shortcut_id = $1`, shortcut.ID); err != nil {
		return err
	}

	for _, roleID := range roleIDs {
		bindingID := CreateID(ShortcutRoleBindingKey)

		err := sealedInsert[ShortcutRoleBinding](
			ctx,
			db,
			tx,
			bindingID,
			`INSERT INTO shortcut_role_bindings (id, shortcut_id, role_id, created_at) VALUES ($1, $2, $3, $4)`,
			bindingID,
			shortcut.ID,
			roleID,
			time.Now(),
		)

		if err != nil {
			return err
		}
	}

	return tx.Commit()
}

func (db *Database) DeleteShortcutByID(ctx context.Context, id string) error {
	tx, err := db.DB().BeginTxx(ctx, nil)
	if err != nil {
		return err
	}

	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `DELETE FROM shortcuts WHERE id = $1`, id); err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM portal_icons WHERE entry_id = $1`, id); err != nil {
		return err
	}

	return tx.Commit()
}

func (db *Database) GetShortcutRoleIDs(ctx context.Context, shortcutID string) []string {
	bindings, err := list[ShortcutRoleBinding](
		ctx,
		db,
		db.DB(),
		`SELECT * FROM shortcut_role_bindings WHERE shortcut_id = $1`,
		shortcutID,
	)

	if err != nil {
		slog.Error("failed to get shortcut roles", "err", err, "shortcut", shortcutID)
		return []string{}
	}

	roleIDs := make([]string, len(bindings))
	for idx, binding := range bindings {
		roleIDs[idx] = binding.RoleID
	}

	return roleIDs
}

func (db *Database) GetAllShortcutRoleBindings(ctx context.Context) []ShortcutRoleBinding {
	bindings, err := list[ShortcutRoleBinding](ctx, db, db.DB(), `SELECT * FROM shortcut_role_bindings`)
	if err != nil {
		slog.Error("failed to get all shortcut role bindings", "err", err)
		return []ShortcutRoleBinding{}
	}

	return bindings
}
