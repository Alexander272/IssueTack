-- +goose Up
-- +goose StatementBegin

-- Сид дедупа эскалации: всем уже просроченным активным тикетам ставим
-- sent_at = now() по ключу overdue_escalation. Без этого в первый тик после
-- включения эскалации в каком-то реалме менеджеры получили бы эскалации
-- по всем давно просроченным тикетам разом (дайджест смягчает, но не убирает
-- сам факт пачки); с сидом первая эскалация по таким тикетам придёт не
-- раньше периодичности эскалации от выкатки. Сид ставится только отсутствующим
-- строкам (ON CONFLICT DO NOTHING) и не трогает уже занятые слоты.

INSERT INTO public.reminder_last_sent (ticket_id, event, sent_at)
SELECT id, 'overdue_escalation', NOW()
FROM public.tickets
WHERE due_date < NOW()
  AND closed_at IS NULL
  AND status IN ('open', 'in_progress')
ON CONFLICT (ticket_id, event) DO NOTHING;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

-- Сид необратим по построению: откат миграции — no-op.
SELECT 1;

-- +goose StatementEnd
