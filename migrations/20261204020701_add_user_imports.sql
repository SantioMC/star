-- +goose Up
CREATE TABLE import_jobs (
    id VARCHAR(64) PRIMARY KEY,
    status VARCHAR(16) NOT NULL,
    file_name VARCHAR(255) NOT NULL,
    uploaded_bytes BIGINT NOT NULL DEFAULT 0,
    bytes_read BIGINT NOT NULL DEFAULT 0,
    next_line BIGINT NOT NULL DEFAULT 1,
    imported BIGINT NOT NULL DEFAULT 0,
    failed BIGINT NOT NULL DEFAULT 0,
    error TEXT,
    created_by VARCHAR(64),
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    started_at TIMESTAMPTZ,
    finished_at TIMESTAMPTZ
);

CREATE INDEX import_jobs_created ON import_jobs (created_at DESC);
CREATE INDEX import_jobs_status ON import_jobs (status, created_at);

CREATE TABLE import_failures (
    job_id VARCHAR(64) NOT NULL,
    line BIGINT NOT NULL,
    user_id VARCHAR(255) NOT NULL DEFAULT '',
    reason TEXT NOT NULL,
    PRIMARY KEY (job_id, line)
);

-- +goose Down
DROP TABLE IF EXISTS import_failures;
DROP TABLE IF EXISTS import_jobs;
