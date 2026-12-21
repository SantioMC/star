-- +goose Up
ALTER TABLE sessions ADD COLUMN fingerprint_version SMALLINT;
ALTER TABLE authorization_codes ADD COLUMN fingerprint_version SMALLINT;
ALTER TABLE device_authorizations ADD COLUMN fingerprint_version SMALLINT;
ALTER TABLE audit_logs ADD COLUMN fingerprint_version SMALLINT;

UPDATE sessions SET fingerprint_version = 1 WHERE fingerprint_full IS NOT NULL;
UPDATE authorization_codes SET fingerprint_version = 1 WHERE fingerprint_full IS NOT NULL;
UPDATE device_authorizations SET fingerprint_version = 1 WHERE fingerprint_full IS NOT NULL;
UPDATE audit_logs SET fingerprint_version = 1 WHERE fingerprint_full IS NOT NULL;

-- +goose Down
ALTER TABLE audit_logs DROP COLUMN fingerprint_version;
ALTER TABLE device_authorizations DROP COLUMN fingerprint_version;
ALTER TABLE authorization_codes DROP COLUMN fingerprint_version;
ALTER TABLE sessions DROP COLUMN fingerprint_version;
