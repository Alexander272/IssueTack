-- +goose Up
-- +goose StatementBegin

-- Эскалация просрочки менеджеру: после escalation_after_days дней просрочки
-- напоминания исполнителю продолжаются как раньше, но дополнительно каждые
-- escalation_days дней уходит напоминание менеджеру тикета (только если у
-- него включён opt-in overdue). Оба поля 0 — эскалация выключена; дефолты
-- для реалмов без строк задаёт код (лестница порогов по приоритетам).
ALTER TABLE public.overdue_reminder_settings
    ADD COLUMN escalation_after_days INT NOT NULL DEFAULT 0 CHECK (escalation_after_days >= 0),
    ADD COLUMN escalation_days INT NOT NULL DEFAULT 0 CHECK (escalation_days >= 0);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

ALTER TABLE public.overdue_reminder_settings
    DROP COLUMN IF EXISTS escalation_days,
    DROP COLUMN IF EXISTS escalation_after_days;

-- +goose StatementEnd
