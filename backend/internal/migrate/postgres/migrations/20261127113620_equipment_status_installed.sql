-- +goose NO TRANSACTION

-- +goose Up
ALTER TYPE equipment_status ADD VALUE IF NOT EXISTS 'installed';

-- +goose Down
-- PostgreSQL не поддерживает удаление значения из ENUM без пересоздания типа.
-- Откат намеренно пустой: значение 'installed' не мешает, если не используется.
SELECT 1;
