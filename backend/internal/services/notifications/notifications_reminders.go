package notifications

import (
	"context"
	"fmt"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
)

// reminderDedupInterval вычисляет минимальный интервал между напоминаниями из
// настроенной частоты: чуть меньше самой частоты, чтобы повторный прогон cron в
// пределах одного периода не отправил напоминание дважды.
func reminderDedupInterval(interval time.Duration) time.Duration {
	if interval <= 0 {
		return time.Minute
	}
	margin := interval / 4
	if margin > 5*time.Minute {
		margin = 5 * time.Minute
	}
	dedup := interval - margin
	if dedup < time.Minute {
		dedup = time.Minute
	}
	return dedup
}

// NotifyReminderHigh — периодическое напоминание по активным тикетам с высоким приоритетом.
// Дедупликация временная: не чаще выведенного из interval Dedup-интервала
// (защита от повторных прогонов cron).
func (s *NotificationService) NotifyReminderHigh(ctx context.Context, ticket *models.Ticket, interval time.Duration) error {
	return s.NotifyPriorityReminder(ctx, ticket, &models.PriorityReminderRule{
		Priority: models.PriorityHigh,
		Interval: interval,
		Title:    models.PriorityReminderTitle(models.PriorityHigh),
	})
}

// NotifyReminderUrgent — периодическое напоминание по активным тикетам с критичным приоритетом.
func (s *NotificationService) NotifyReminderUrgent(ctx context.Context, ticket *models.Ticket, interval time.Duration) error {
	return s.NotifyPriorityReminder(ctx, ticket, &models.PriorityReminderRule{
		Priority: models.PriorityUrgent,
		Interval: interval,
		Title:    models.PriorityReminderTitle(models.PriorityUrgent),
	})
}

// priorityReminderEvent возвращает пару (событие подписок, тип уведомления) приоритета.
func priorityReminderEvent(priority models.Priority) (string, string, bool) {
	switch priority {
	case models.PriorityHigh:
		return models.EventReminderHigh, string(models.NotificationTicketReminderHigh), true
	case models.PriorityUrgent:
		return models.EventReminderUrgent, string(models.NotificationTicketReminderUrgent), true
	default:
		return "", "", false
	}
}

// collectPriorityRecipients собирает получателей напоминания по приоритету:
// исполнителя и только явно подписавшихся на событие (opt-in по категории/группе).
// Менеджер по роли не добавляется — у него другая задача, контроль выполнения;
// автоподписка согласием не считается (subscribersByEvent не используется).
func (s *NotificationService) collectPriorityRecipients(ctx context.Context, ticket *models.Ticket, event string) (map[uuid.UUID]struct{}, error) {
	recipients := make(map[uuid.UUID]struct{})
	if ticket.Assignee != nil {
		recipients[ticket.Assignee.ID] = struct{}{}
	}
	if ticket.Category != nil {
		subs, err := s.subscriptions.GetSubscribersByEvent(ctx, ticket.ID, ticket.Category.ID, models.EventFieldName(event))
		if err != nil {
			return nil, fmt.Errorf("failed to get %s subscribers: %w", event, err)
		}
		for _, id := range subs {
			recipients[id] = struct{}{}
		}

		catSubs, err := s.repo.GetCategoryEventSubscribers(ctx, ticket.Category.ID, models.EventFieldName(event))
		if err != nil {
			return nil, fmt.Errorf("failed to get %s category subscribers: %w", event, err)
		}
		for _, id := range catSubs {
			recipients[id] = struct{}{}
		}
	}
	if ticket.Group != nil {
		grpSubs, err := s.repo.GetGroupEventSubscribers(ctx, ticket.Group.ID, models.EventFieldName(event))
		if err != nil {
			return nil, fmt.Errorf("failed to get %s group subscribers: %w", event, err)
		}
		for _, id := range grpSubs {
			recipients[id] = struct{}{}
		}
	}
	return recipients, nil
}

// NotifyPriorityReminder — напоминание по приоритету одного тикета (обёртка над батчем).
func (s *NotificationService) NotifyPriorityReminder(ctx context.Context, ticket *models.Ticket, rule *models.PriorityReminderRule) error {
	if ticket == nil {
		return nil
	}
	return s.NotifyPriorityReminderBatch(ctx, []*models.Ticket{ticket}, rule)
}

// GetOverdueTicketIDsByPriority возвращает ID активных просроченных тикетов
// заданного приоритета в реалме.
func (s *NotificationService) GetOverdueTicketIDsByPriority(ctx context.Context, realmID uuid.UUID, priority models.Priority, now time.Time) ([]uuid.UUID, error) {
	return s.repo.GetOverdueTicketIDsByPriority(ctx, realmID, priority, now)
}

// GetActiveByPriority возвращает ID активных непросроченных тикетов заданного
// приоритета в реалме; before > 0 ограничивает по сроку только заявки с due_date,
// заявки без срока попадают в выборку всегда.
func (s *NotificationService) GetActiveByPriority(ctx context.Context, realmID uuid.UUID, priority models.Priority, before time.Duration) ([]uuid.UUID, error) {
	return s.repo.GetActiveByPriority(ctx, realmID, priority, before)
}
