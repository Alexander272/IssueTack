-- +goose Up
-- +goose StatementBegin

-- Суммировать ли аванс (create_ahead_days) со сроком выполнения (due_days):
-- при включённом тумблере срок заявки = плановая дата + due_days, то есть
-- итоговое окно от создания = аванс + срок. Без него срок при авансе равен
-- плановой дате (due_days не применяется).
ALTER TABLE public.equipment_type_periodic_tasks
    ADD COLUMN sum_ahead_and_due BOOLEAN NOT NULL DEFAULT false;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

ALTER TABLE public.equipment_type_periodic_tasks
    DROP COLUMN IF EXISTS sum_ahead_and_due;

-- +goose StatementEnd
