-- +goose Up
-- +goose StatementBegin
-- Бракованная лицензия: не активируется у вендора. Исключается из статистики
-- мест и прогноза (свободные места на ней не станут доступны).
ALTER TABLE public.licenses
    ADD COLUMN is_defective BOOLEAN NOT NULL DEFAULT false;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE public.licenses
    DROP COLUMN IF EXISTS is_defective;
-- +goose StatementEnd
