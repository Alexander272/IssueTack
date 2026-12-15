-- +goose Up
-- +goose StatementBegin

-- Не создавать авто-задачу для лицензий с включённым автопродлением вендора
-- (вендор продлевает сам — задача не нужна). Дефолт false сохраняет прежнее
-- поведение до явного включения в UI.
ALTER TABLE public.license_task_settings
    ADD COLUMN IF NOT EXISTS skip_auto_renew BOOLEAN NOT NULL DEFAULT false;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

ALTER TABLE public.license_task_settings DROP COLUMN IF EXISTS skip_auto_renew;

-- +goose StatementEnd
