-- +goose Up
-- +goose StatementBegin

-- Настройки периодических напоминаний по приоритету на реалм: интервал
-- отправки, окно «за сколько до срока начинать» и заголовок DM. Строка на
-- пару (realm, priority); отсутствие строки означает значения из конфига
-- (tickets.notify_*_priority_interval / notify_priority_reminder_before),
-- строка появляется при первом сохранении из UI. Удаление реалма удаляет
-- и его настройки (ON DELETE CASCADE), джобы снимает хук жизненного цикла.
CREATE TABLE IF NOT EXISTS public.priority_reminder_settings (
    realm_id         UUID NOT NULL REFERENCES realms(id) ON DELETE CASCADE,
    priority         TEXT NOT NULL CHECK (priority IN ('high', 'urgent')),
    enabled          BOOLEAN NOT NULL DEFAULT TRUE,
    interval_minutes INT NOT NULL CHECK (interval_minutes > 0),
    -- Окно до срока: 0 — без ограничения (заявки без срока напоминаются всегда).
    before_minutes   INT NOT NULL DEFAULT 0 CHECK (before_minutes >= 0),
    title            TEXT NOT NULL,
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    PRIMARY KEY (realm_id, priority)
);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DROP TABLE IF EXISTS public.priority_reminder_settings;

-- +goose StatementEnd
