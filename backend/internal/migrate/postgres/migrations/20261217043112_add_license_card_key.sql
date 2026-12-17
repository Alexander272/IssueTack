-- +goose Up
-- +goose StatementBegin
-- Ключ на карточке от поставщика (активация на сайте поставщика) — отдельный
-- секрет рядом с продуктовым ключом: нужен для переустановки/переноса.
ALTER TABLE public.licenses
    ADD COLUMN card_key TEXT NOT NULL DEFAULT '';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE public.licenses
    DROP COLUMN IF EXISTS card_key;
-- +goose StatementEnd
