-- +goose Up
-- +goose StatementBegin

-- Поставщик переименован в магазин (как у оборудования: подсказки свободного
-- ввода, значение хранится текстом) и добавлен номер заказа.
ALTER TABLE public.licenses RENAME COLUMN supplier TO shop;
ALTER TABLE public.licenses ADD COLUMN IF NOT EXISTS order_number TEXT NOT NULL DEFAULT '';

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

ALTER TABLE public.licenses DROP COLUMN IF EXISTS order_number;
ALTER TABLE public.licenses RENAME COLUMN shop TO supplier;

-- +goose StatementEnd
