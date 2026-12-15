-- +goose Up
-- +goose StatementBegin
ALTER TABLE public.license_key_history
    ADD COLUMN reason TEXT;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE public.license_key_history
    DROP COLUMN IF EXISTS reason;
-- +goose StatementEnd
