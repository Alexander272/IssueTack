-- +goose Up
-- +goose StatementBegin

-- Срок выполнения создаваемой задачи в днях от даты её создания
-- (0 — срок не задаём, применится дефолт категории). Для периодических
-- срок из create_ahead_days (плановая дата) имеет приоритет над DueDays.
ALTER TABLE public.equipment_type_periodic_tasks
    ADD COLUMN due_days INT NOT NULL DEFAULT 0 CHECK (due_days >= 0);

ALTER TABLE public.equipment_operation_tasks
    ADD COLUMN due_days INT NOT NULL DEFAULT 0 CHECK (due_days >= 0);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

ALTER TABLE public.equipment_operation_tasks
    DROP COLUMN IF EXISTS due_days;

ALTER TABLE public.equipment_type_periodic_tasks
    DROP COLUMN IF EXISTS due_days;

-- +goose StatementEnd
