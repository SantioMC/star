-- +goose Up
ALTER TABLE applications
    ADD COLUMN portal_hidden BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN description VARCHAR(255) NOT NULL DEFAULT '',
    ADD COLUMN open_in VARCHAR(16) NOT NULL DEFAULT 'new_tab',
    ADD COLUMN folder VARCHAR(64) NOT NULL DEFAULT '';

CREATE TABLE shortcuts (
    id VARCHAR(64) PRIMARY KEY,
    name VARCHAR(64) NOT NULL,
    url VARCHAR(255) NOT NULL,
    description VARCHAR(255) NOT NULL DEFAULT '',
    open_in VARCHAR(16) NOT NULL DEFAULT 'new_tab',
    folder VARCHAR(64) NOT NULL DEFAULT '',
    role_restricted BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL,
    mac TEXT
);

CREATE TABLE shortcut_role_bindings (
    id VARCHAR(64) PRIMARY KEY,
    shortcut_id VARCHAR(64) NOT NULL REFERENCES shortcuts(id) ON DELETE CASCADE,
    role_id VARCHAR(64) NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL,
    mac TEXT
);

CREATE UNIQUE INDEX shortcut_role_bindings_unique ON shortcut_role_bindings (shortcut_id, role_id);
CREATE INDEX shortcut_role_bindings_role_lookup ON shortcut_role_bindings (role_id);

CREATE TABLE portal_icons (
    entry_id VARCHAR(64) NOT NULL,
    source VARCHAR(16) NOT NULL CHECK (source IN ('upload', 'favicon')),
    data BYTEA NOT NULL,
    type VARCHAR(32) NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (entry_id, source)
);

-- +goose Down
DROP TABLE IF EXISTS portal_icons;
DROP TABLE IF EXISTS shortcut_role_bindings;
DROP TABLE IF EXISTS shortcuts;
ALTER TABLE applications
    DROP COLUMN folder,
    DROP COLUMN open_in,
    DROP COLUMN description,
    DROP COLUMN portal_hidden;
