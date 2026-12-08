-- +goose Up
ALTER TABLE user_suspensions
    DROP CONSTRAINT IF EXISTS user_suspensions_suspended_by_fkey,
    DROP CONSTRAINT IF EXISTS user_suspensions_lifted_by_fkey;

ALTER TABLE user_invites
    DROP CONSTRAINT IF EXISTS user_invites_invited_by_fkey;

ALTER TABLE security_alerts
    DROP CONSTRAINT IF EXISTS security_alerts_resolved_by_fkey;

-- +goose Down
ALTER TABLE security_alerts
    ADD CONSTRAINT security_alerts_resolved_by_fkey FOREIGN KEY (resolved_by) REFERENCES users(id) ON DELETE SET NULL NOT VALID;

ALTER TABLE user_invites
    ADD CONSTRAINT user_invites_invited_by_fkey FOREIGN KEY (invited_by) REFERENCES users(id) ON DELETE SET NULL NOT VALID;

ALTER TABLE user_suspensions
    ADD CONSTRAINT user_suspensions_lifted_by_fkey FOREIGN KEY (lifted_by) REFERENCES users(id) ON DELETE SET NULL NOT VALID,
    ADD CONSTRAINT user_suspensions_suspended_by_fkey FOREIGN KEY (suspended_by) REFERENCES users(id) ON DELETE SET NULL NOT VALID;
