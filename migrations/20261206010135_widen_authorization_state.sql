-- +goose Up
ALTER TABLE authorization_codes
    ALTER COLUMN state TYPE TEXT,
    ALTER COLUMN nonce TYPE TEXT;

-- +goose Down
ALTER TABLE authorization_codes
    ALTER COLUMN state TYPE VARCHAR(255) USING LEFT(state, 255),
    ALTER COLUMN nonce TYPE VARCHAR(255) USING LEFT(nonce, 255);
