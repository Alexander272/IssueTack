-- +goose Up
-- +goose StatementBegin

-- Цена покупки реестру не нужна (решение владельца): колонку убираем совсем,
-- данные в ней не хранились как значимые.
ALTER TABLE public.licenses DROP COLUMN IF EXISTS purchase_price;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

ALTER TABLE public.licenses ADD COLUMN IF NOT EXISTS purchase_price NUMERIC(14, 2);

-- +goose StatementEnd
