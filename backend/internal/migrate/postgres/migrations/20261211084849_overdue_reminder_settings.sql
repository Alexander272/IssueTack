-- +goose Up
-- +goose StatementBegin

-- Настройки периодических напоминаний о просроченных заявках на реалм и
-- приоритет: интервал повторных напоминаний и заголовок DM. Строка на пару
-- (realm, priority) по всем четырём приоритетам; отсутствие строки означает
-- дефолты кода (лестница urgent 1ч / high 3ч / medium 6ч / low 24ч в
-- models.DefaultOverdueReminderDefaults), строка появляется при первом
-- сохранении из UI. Удаление реалма удаляет и его настройки.
CREATE TABLE IF NOT EXISTS public.overdue_reminder_settings (
    realm_id         UUID NOT NULL REFERENCES realms(id) ON DELETE CASCADE,
    priority         TEXT NOT NULL CHECK (priority IN ('low', 'medium', 'high', 'urgent')),
    enabled          BOOLEAN NOT NULL DEFAULT TRUE,
    interval_minutes INT NOT NULL CHECK (interval_minutes > 0),
    title            TEXT NOT NULL,
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    PRIMARY KEY (realm_id, priority)
);

-- Бэкфилл дедупа периодической просрочки: раньше оповещение о просрочке
-- уходило один раз (проверка строки в notifications), теперь оно повторяется
-- по интервалу и дедуплицируется через reminder_last_sent. Переносим момент
-- последнего разосланного оповещения, чтобы выкатка не разослала повторные
-- напоминания по уже оповещённым заявкам в первый же тик.
INSERT INTO public.reminder_last_sent (ticket_id, event, sent_at)
SELECT (data->>'ticket_id')::uuid, 'overdue', MAX(created_at)
FROM public.notifications
WHERE type = 'ticket.overdue'
  AND data->>'ticket_id' IS NOT NULL
GROUP BY data->>'ticket_id'
ON CONFLICT (ticket_id, event) DO NOTHING;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DELETE FROM public.reminder_last_sent WHERE event = 'overdue';

DROP TABLE IF EXISTS public.overdue_reminder_settings;

-- +goose StatementEnd
