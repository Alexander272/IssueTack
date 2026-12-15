-- +goose Up
-- +goose StatementBegin

-- Дата активации лицензии (ключ активирован у вендора/на портале): между
-- покупкой и окончанием; NULL — ещё не активирована или не ведётся.
ALTER TABLE public.licenses ADD COLUMN IF NOT EXISTS activation_date DATE;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

ALTER TABLE public.licenses DROP COLUMN IF EXISTS activation_date;

-- +goose StatementEnd
