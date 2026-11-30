-- +goose Up
-- +goose StatementBegin

-- Скрытые площадки: видны только в оборудовании, не предлагаются при создании/редактировании заявок.
ALTER TABLE IF EXISTS public.sites
    ADD COLUMN IF NOT EXISTS is_hidden BOOLEAN NOT NULL DEFAULT FALSE;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

ALTER TABLE IF EXISTS public.sites DROP COLUMN IF EXISTS is_hidden;

-- +goose StatementEnd
