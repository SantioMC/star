-- +goose Up
DELETE FROM password_resets;
ALTER TABLE password_resets ADD COLUMN email_id VARCHAR(64) REFERENCES user_emails(id) ON DELETE CASCADE;

-- +goose Down
DELETE FROM password_resets;
ALTER TABLE password_resets DROP COLUMN email_id;
