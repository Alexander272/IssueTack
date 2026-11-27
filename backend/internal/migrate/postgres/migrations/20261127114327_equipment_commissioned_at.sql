-- +goose Up
-- +goose StatementBegin
ALTER TABLE equipment
    ADD COLUMN IF NOT EXISTS commissioned_at DATE;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE equipment DROP COLUMN IF EXISTS commissioned_at;
-- +goose StatementEnd
