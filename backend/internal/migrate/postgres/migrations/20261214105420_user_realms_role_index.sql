-- +goose Up
-- +goose StatementBegin
CREATE INDEX IF NOT EXISTS idx_user_realms_role ON user_realms(role_id);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS idx_user_realms_role;
-- +goose StatementEnd
