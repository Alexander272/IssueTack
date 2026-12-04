-- +goose Up
-- +goose StatementBegin

-- Новый вариант автоматической задачи: приближение срока возврата выданного
-- оборудования. Пользует те же days_before, что и service_life_expiring, но
-- горизонт задаётся отдельной настройкой equipment_return_notify_before.
ALTER TABLE public.equipment_operation_tasks
    DROP CONSTRAINT IF EXISTS equipment_operation_tasks_operation_check;
ALTER TABLE public.equipment_operation_tasks
    ADD CONSTRAINT equipment_operation_tasks_operation_check
    CHECK (operation IN ('assign', 'unassign', 'service_life_expiring', 'return_due_expiring'));
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE public.equipment_operation_tasks
    DROP CONSTRAINT IF EXISTS equipment_operation_tasks_operation_check;
ALTER TABLE public.equipment_operation_tasks
    ADD CONSTRAINT equipment_operation_tasks_operation_check
    CHECK (operation IN ('assign', 'unassign', 'service_life_expiring'));
-- +goose StatementEnd
