-- +goose Up
ALTER TABLE settings
    ADD COLUMN allow_passwords BOOLEAN NOT NULL DEFAULT TRUE;

-- +goose Down
ALTER TABLE settings
    DROP COLUMN allow_passwords;
