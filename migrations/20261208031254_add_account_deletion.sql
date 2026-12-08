-- +goose Up
ALTER TABLE settings
    ADD COLUMN allow_account_deletion BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN deletion_email_confirmation BOOLEAN NOT NULL DEFAULT TRUE;

CREATE TABLE user_deletions (
    id VARCHAR(64) PRIMARY KEY,
    user_id VARCHAR(64) NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    requested_by VARCHAR(64),
    scheduled_for TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    mac TEXT
);

CREATE UNIQUE INDEX user_deletions_user_lookup ON user_deletions (user_id);
CREATE INDEX user_deletions_schedule_lookup ON user_deletions (scheduled_for);

CREATE TABLE deletion_requests (
    id VARCHAR(64) PRIMARY KEY,
    user_id VARCHAR(64) NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token TEXT NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    mac TEXT
);

CREATE UNIQUE INDEX deletion_requests_user_lookup ON deletion_requests (user_id);
CREATE UNIQUE INDEX deletion_requests_token_lookup ON deletion_requests (token);

-- +goose Down
DROP TABLE deletion_requests;
DROP TABLE user_deletions;

ALTER TABLE settings
    DROP COLUMN deletion_email_confirmation,
    DROP COLUMN allow_account_deletion;
