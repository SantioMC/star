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

type PortalIconSource string

const (
	PortalIconUpload  PortalIconSource = "upload"
	PortalIconFavicon PortalIconSource = "favicon"
)

// PortalIcon is cosmetic and read on every Portal view, so it is deliberately not sealed
type PortalIcon struct {
	EntryID   string           `db:"entry_id"`
	Source    PortalIconSource `db:"source"`
	Data      []byte           `db:"data"`
	Type      string           `db:"type"`
	UpdatedAt time.Time        `db:"updated_at"`
}

const effectiveIconOrder = `ORDER BY entry_id, (source = 'upload') DESC`

func (db *Database) GetPortalIcon(ctx context.Context, entryID string) *PortalIcon {
	icon, err := sqlx.OneContext[PortalIcon](
		ctx,
		db.DB(),
		`SELECT DISTINCT ON (entry_id) * FROM portal_icons WHERE entry_id = $1 `+effectiveIconOrder,
		entryID,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil
	} else if err != nil {
		slog.Error("failed to get portal icon", "err", err, "entry", entryID)
		return nil
	}

	return &icon
}

// GetPortalIconSummaries reads every entry's icon, or only the given entries' icons, without the image data
func (db *Database) GetPortalIconSummaries(ctx context.Context, entryIDs ...string) map[string]PortalIcon {
	var filter pq.StringArray
	if len(entryIDs) > 0 {
		filter = entryIDs
	}

	icons, err := sqlx.ListContext[PortalIcon](
		ctx,
		db.DB(),
		`
		SELECT DISTINCT ON (entry_id) entry_id, source, ''::bytea AS data, type, updated_at FROM portal_icons
		WHERE $1::text[] IS NULL OR entry_id = ANY($1)
		`+effectiveIconOrder,
		filter,
	)

	summaries := make(map[string]PortalIcon, len(icons))
	if err != nil {
		slog.Error("failed to get portal icons", "err", err)
		return summaries
	}

	for _, icon := range icons {
		summaries[icon.EntryID] = icon
	}

	return summaries
}

func (db *Database) HasPortalIcon(ctx context.Context, entryID string, source PortalIconSource) bool {
	exists, err := sqlx.OneContext[bool](
		ctx,
		db.DB(),
		`SELECT EXISTS (SELECT 1 FROM portal_icons WHERE entry_id = $1 AND source = $2)`,
		entryID,
		source,
	)

	return err == nil && exists
}

func (db *Database) SavePortalIcon(ctx context.Context, entryID string, source PortalIconSource, data []byte, contentType string) error {
	_, err := db.DB().ExecContext(
		ctx,
		`
		INSERT INTO portal_icons (entry_id, source, data, type, updated_at) VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (entry_id, source) DO UPDATE SET data = EXCLUDED.data, type = EXCLUDED.type, updated_at = EXCLUDED.updated_at
		`,
		entryID,
		source,
		data,
		contentType,
		time.Now(),
	)

	return err
}

func (db *Database) DeletePortalIcon(ctx context.Context, entryID string, source PortalIconSource) error {
	_, err := db.DB().ExecContext(ctx, `DELETE FROM portal_icons WHERE entry_id = $1 AND source = $2`, entryID, source)
	return err
}

func (db *Database) FindFolderSpelling(ctx context.Context, name string, excludeID string) string {
	spelling, err := sqlx.OneContext[string](
		ctx,
		db.DB(),
		`
		SELECT folder FROM (
			SELECT id, folder FROM applications UNION ALL SELECT id, folder FROM shortcuts
		) entries
		WHERE LOWER(folder) = LOWER($1) AND id <> $2
		LIMIT 1
		`,
		name,
		excludeID,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return name
	} else if err != nil {
		slog.Error("failed to look up a folder's spelling", "err", err, "folder", name)
		return name
	}

	return spelling
}
