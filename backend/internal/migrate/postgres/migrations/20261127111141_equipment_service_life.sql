-- +goose Up
-- +goose StatementBegin
ALTER TABLE equipment
    ADD COLUMN IF NOT EXISTS service_life_until DATE;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE equipment DROP COLUMN IF EXISTS service_life_until;
-- +goose StatementEnd
