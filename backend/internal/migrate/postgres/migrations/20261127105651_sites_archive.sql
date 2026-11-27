-- +goose Up
-- +goose StatementBegin
ALTER TABLE sites
    ADD COLUMN IF NOT EXISTS is_archived boolean NOT NULL DEFAULT false;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE sites DROP COLUMN IF EXISTS is_archived;
-- +goose StatementEnd
