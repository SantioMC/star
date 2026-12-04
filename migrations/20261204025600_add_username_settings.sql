-- +goose Up
ALTER TABLE settings
    ADD COLUMN username_settings JSONB NOT NULL DEFAULT '{}';

-- +goose Down
ALTER TABLE settings
    DROP COLUMN username_settings;
