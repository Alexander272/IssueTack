-- +goose Up
-- +goose StatementBegin

-- Раскаточный сид дедупа периодической просрочки: бэкфилл из прошлой миграции
-- ставил sent_at в момент последнего разосланного оповещения, и давно
-- просроченные тикеты (оповещены недели назад) на первом же тике разом
-- проходили дедуп — лавина повторных напоминаний. Здесь всем уже
-- просроченным активным тикетам (open/in_progress, срок прошёл) выставляем
-- sent_at = now(): следующее напоминание придёт не раньше интервала правила
-- от выкатки, и нагрузка распределится по лестнице, а не одним всплеском.
-- Фаза отправки при этом не меняется: её определяет журнал notifications.
UPDATE public.reminder_last_sent
SET sent_at = NOW()
WHERE event = 'overdue'
  AND ticket_id IN (
      SELECT id FROM public.tickets
      WHERE due_date < NOW()
        AND closed_at IS NULL
        AND status IN ('open', 'in_progress')
  );

INSERT INTO public.reminder_last_sent (ticket_id, event, sent_at)
SELECT id, 'overdue', NOW()
FROM public.tickets
WHERE due_date < NOW()
  AND closed_at IS NULL
  AND status IN ('open', 'in_progress')
ON CONFLICT (ticket_id, event) DO NOTHING;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

-- Сид необратим по построению (нельзя отличить выставленные здесь строки
-- от обычных): откат миграции — no-op, таблица настроек не трогается.
SELECT 1;

-- +goose StatementEnd
