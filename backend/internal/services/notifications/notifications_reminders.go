package notifications

import (
	"context"
	"fmt"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/pkg/logger"
	json "github.com/goccy/go-json"
	"github.com/google/uuid"
)

// NotifyOverdue оповещает о просроченном тикете: исполнителя, менеджера, админов реалма и
// подписчиков категории/группы на событие «Просрочка». Дедупликация — по уже существующему
// уведомлению ticket.overdue для тикета (чтобы cron не спамил на каждом прогоне).
func (s *NotificationService) NotifyOverdue(ctx context.Context, ticket *models.Ticket) error {

	recipients := make(map[uuid.UUID]struct{})

	if ticket.Assignee != nil {
		recipients[ticket.Assignee.ID] = struct{}{}
	}
	if ticket.Manager != nil {
		recipients[ticket.Manager.ID] = struct{}{}
	}
	// Подписанные на заявку, у которых включено событие «Просрочка» для категории тикета.
	overdueSubs, err := s.subscribersByEvent(ctx, ticket, models.EventOverdue)
	if err != nil {
		return err
	}
	for _, id := range overdueSubs {
		recipients[id] = struct{}{}
	}
	if ticket.Category != nil {
		catSubs, err := s.repo.GetCategoryEventSubscribers(ctx, ticket.Category.ID, models.EventFieldName(models.EventOverdue))
		if err != nil {
			return fmt.Errorf("failed to get overdue category subscribers: %w", err)
		}
		for _, id := range catSubs {
			recipients[id] = struct{}{}
		}
	}
	if ticket.Group != nil {
		grpSubs, err := s.repo.GetGroupEventSubscribers(ctx, ticket.Group.ID, models.EventFieldName(models.EventOverdue))
		if err != nil {
			return fmt.Errorf("failed to get overdue group subscribers: %w", err)
		}
		for _, id := range grpSubs {
			recipients[id] = struct{}{}
		}
	}

	data, err := json.Marshal(map[string]any{
		"ticket_id": ticket.ID.String(),
		"title":     ticket.Title,
	})
	if err != nil {
		return fmt.Errorf("failed to marshal overdue notification data: %w", err)
	}

	var pending []uuid.UUID
	for userID := range recipients {
		exists, err := s.repo.HasNotification(ctx, userID, ticket.ID, string(models.NotificationTicketOverdue))
		if err != nil {
			return fmt.Errorf("failed to check overdue notification: %w", err)
		}
		if !exists {
			pending = append(pending, userID)
		}
	}

	if len(pending) == 0 {
		return nil
	}

	dto := &models.CreateNotificationDTO{
		Type:  string(models.NotificationTicketOverdue),
		Title: "Задача просрочена",
		Body:  ticket.Title,
		Data:  data,
	}
	delivered := s.deliver(ctx, ticket, pending, dto)
	s.persistForUsers(ctx, delivered, dto)

	logger.Info("overdue notification processed",
		logger.StringAttr("ticket_id", ticket.ID.String()),
		logger.StringAttr("title", ticket.Title),
		logger.IntAttr("recipients", len(pending)),
		logger.IntAttr("delivered", len(delivered)),
	)

	return nil
}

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

// NotifyPriorityReminder — напоминание по эффективному правилу реалма: событие и
// тип уведомления выводятся из приоритета, заголовок — из правила (пустой
// заголовок — дефолт по приоритету). Интервал дедупа выводится из интервала правила.
func (s *NotificationService) NotifyPriorityReminder(ctx context.Context, ticket *models.Ticket, rule *models.PriorityReminderRule) error {
	if rule == nil {
		return nil
	}
	event, notifType, ok := priorityReminderEvent(rule.Priority)
	if !ok {
		return fmt.Errorf("unsupported priority reminder priority: %s", rule.Priority)
	}
	title := rule.Title
	if title == "" {
		title = models.PriorityReminderTitle(rule.Priority)
	}
	return s.notifyPriorityReminder(ctx, &models.NotificationReminderDTO{
		Ticket:      ticket,
		Event:       event,
		NotifType:   notifType,
		Title:       title,
		MinInterval: reminderDedupInterval(rule.Interval),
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

// notifyPriorityReminder — общая логика периодических напоминаний по приоритету.
// Это напоминание исполнителю «не забудь о важной задаче»: менеджер тикета не добавляется
// по роли (у него другая задача — контроль выполнения), но может получить напоминание,
// если сам включил событие в настройках уведомлений. Автоподписка на тикет таким согласием
// не считается — учитываются только явные подписки по событиям категории.
// Все параметры события — в p (models.NotificationReminderDTO).
func (s *NotificationService) notifyPriorityReminder(ctx context.Context, p *models.NotificationReminderDTO) error {
	if p == nil || p.Ticket == nil {
		return nil
	}
	ticket := p.Ticket
	ok, err := s.repo.CanSendReminder(ctx, ticket.ID, p.Event, p.MinInterval)
	if err != nil {
		return fmt.Errorf("failed to check %s reminder: %w", p.Event, err)
	}
	if !ok {
		return nil
	}

	recipients := make(map[uuid.UUID]struct{})
	if ticket.Assignee != nil {
		recipients[ticket.Assignee.ID] = struct{}{}
	}

	// В отличие от других событий, здесь нельзя падать на subscribersByEvent: без категории
	// он вернул бы всех подписанных на тикет, т.е. напоминания получили бы и авто-подписанные
	// при создании менеджер/надзиратели. Нужен явный opt-in в матрице категории.
	if ticket.Category != nil {
		subs, err := s.subscriptions.GetSubscribersByEvent(ctx, ticket.ID, ticket.Category.ID, models.EventFieldName(p.Event))
		if err != nil {
			return fmt.Errorf("failed to get %s subscribers: %w", p.Event, err)
		}
		for _, id := range subs {
			recipients[id] = struct{}{}
		}

		catSubs, err := s.repo.GetCategoryEventSubscribers(ctx, ticket.Category.ID, models.EventFieldName(p.Event))
		if err != nil {
			return fmt.Errorf("failed to get %s category subscribers: %w", p.Event, err)
		}
		for _, id := range catSubs {
			recipients[id] = struct{}{}
		}
	}
	if ticket.Group != nil {
		grpSubs, err := s.repo.GetGroupEventSubscribers(ctx, ticket.Group.ID, models.EventFieldName(p.Event))
		if err != nil {
			return fmt.Errorf("failed to get %s group subscribers: %w", p.Event, err)
		}
		for _, id := range grpSubs {
			recipients[id] = struct{}{}
		}
	}

	pending := make([]uuid.UUID, 0, len(recipients))
	for userID := range recipients {
		pending = append(pending, userID)
	}
	if len(pending) == 0 {
		return nil
	}

	data, err := json.Marshal(map[string]any{
		"ticket_id": ticket.ID.String(),
		"title":     ticket.Title,
	})
	if err != nil {
		return fmt.Errorf("failed to marshal %s notification data: %w", p.Event, err)
	}

	dto := &models.CreateNotificationDTO{
		Type:  p.NotifType,
		Title: p.Title,
		Body:  ticket.Title,
		Data:  data,
	}
	delivered := s.deliver(ctx, ticket, pending, dto)
	s.persistForUsers(ctx, delivered, dto)

	logger.Info("priority reminder processed",
		logger.StringAttr("event", p.Event),
		logger.StringAttr("ticket_id", ticket.ID.String()),
		logger.IntAttr("recipients", len(pending)),
		logger.IntAttr("delivered", len(delivered)),
	)

	return nil
}

// GetOverdueTicketIDs возвращает ID активных тикетов с просроченным сроком.
func (s *NotificationService) GetOverdueTicketIDs(ctx context.Context, now time.Time) ([]uuid.UUID, error) {
	return s.repo.GetOverdueTicketIDs(ctx, now)
}

// GetActiveByPriority возвращает ID активных непросроченных тикетов заданного
// приоритета в реалме; before > 0 ограничивает по сроку только заявки с due_date,
// заявки без срока попадают в выборку всегда.
func (s *NotificationService) GetActiveByPriority(ctx context.Context, realmID uuid.UUID, priority models.Priority, before time.Duration) ([]uuid.UUID, error) {
	return s.repo.GetActiveByPriority(ctx, realmID, priority, before)
}
