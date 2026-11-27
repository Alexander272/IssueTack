-- +goose Up
-- +goose StatementBegin
ALTER TABLE public.equipment_operation_tasks
    ADD COLUMN IF NOT EXISTS days_before INT NOT NULL DEFAULT 0;

ALTER TABLE public.equipment_operation_tasks
    DROP CONSTRAINT IF EXISTS equipment_operation_tasks_operation_check;

ALTER TABLE public.equipment_operation_tasks
    ADD CONSTRAINT equipment_operation_tasks_operation_check
    CHECK (operation IN ('assign', 'unassign', 'service_life_expiring'));
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE public.equipment_operation_tasks
    DROP CONSTRAINT IF EXISTS equipment_operation_tasks_operation_check;

ALTER TABLE public.equipment_operation_tasks
    ADD CONSTRAINT equipment_operation_tasks_operation_check
    CHECK (operation IN ('assign', 'unassign'));

ALTER TABLE public.equipment_operation_tasks
    DROP COLUMN IF EXISTS days_before;
-- +goose StatementEnd
