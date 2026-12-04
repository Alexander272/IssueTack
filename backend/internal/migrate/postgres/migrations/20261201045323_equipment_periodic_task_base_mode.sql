-- +goose Up
-- +goose StatementBegin

-- База расчёта следующего запуска и создание заявки заранее.
-- base_mode:
--   plan       — следующий запуск = плановое расписание + период (прежнее поведение);
--   completion — следующий запуск = дата выполнения заявки + период.
-- create_ahead_days — за сколько дней до плановой даты (scheduled_at) создавать
-- заявку. Плановая дата одновременно становится сроком выполнения (due_date)
-- заявки; при нуле заявка создаётся ровно в scheduled_at и срок ей не
-- проставляется (прежнее поведение).
ALTER TABLE public.equipment_type_periodic_tasks
    ADD COLUMN IF NOT EXISTS base_mode TEXT NOT NULL DEFAULT 'plan',
    ADD COLUMN IF NOT EXISTS create_ahead_days INT NOT NULL DEFAULT 0;

ALTER TABLE public.equipment_type_periodic_tasks
    DROP CONSTRAINT IF EXISTS equipment_type_periodic_tasks_base_mode_check;
ALTER TABLE public.equipment_type_periodic_tasks
    ADD CONSTRAINT equipment_type_periodic_tasks_base_mode_check
        CHECK (base_mode IN ('plan', 'completion'));

ALTER TABLE public.equipment_type_periodic_tasks
    DROP CONSTRAINT IF EXISTS equipment_type_periodic_tasks_create_ahead_days_check;
ALTER TABLE public.equipment_type_periodic_tasks
    ADD CONSTRAINT equipment_type_periodic_tasks_create_ahead_days_check
        CHECK (create_ahead_days >= 0);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE public.equipment_type_periodic_tasks
    DROP CONSTRAINT IF EXISTS equipment_type_periodic_tasks_create_ahead_days_check;
ALTER TABLE public.equipment_type_periodic_tasks
    DROP CONSTRAINT IF EXISTS equipment_type_periodic_tasks_base_mode_check;
ALTER TABLE public.equipment_type_periodic_tasks
    DROP COLUMN IF EXISTS create_ahead_days;
ALTER TABLE public.equipment_type_periodic_tasks
    DROP COLUMN IF EXISTS base_mode;
-- +goose StatementEnd
