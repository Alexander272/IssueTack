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

// reminderDigestThreshold — порог дайджеста: получателю с числом готовых
// просроченных тикетов больше порога уходит одно сообщение списком вместо
// нескольких DM по одному тикету.
const reminderDigestThreshold = 3

// reminderDigestMaxItems — сколько тикетов показываем в дайджесте строками;
// остальные схлопываются в «…и ещё N».
const reminderDigestMaxItems = 10

// overdueRuleParams возвращает интервал и заголовок правила (пустое правило — дефолт).
func overdueRuleParams(rule *models.OverdueReminderRule) (time.Duration, string) {
	interval := time.Duration(0)
	title := models.OverdueReminderDefaultTitle
	if rule != nil {
		interval = rule.Interval
		if rule.Title != "" {
			title = rule.Title
		}
	}
	return interval, title
}

// collectOverdueRecipients собирает получателей фазы просрочки: исполнителя
// и явно подписавшихся на событие event по категории/группе тикета. Менеджер
// по роли не добавляется; авто-подписка согласием не считается (как у
// напоминаний по приоритету), поэтому subscribersByEvent не используется.
func (s *NotificationService) collectOverdueRecipients(ctx context.Context, ticket *models.Ticket, event string) (map[uuid.UUID]struct{}, error) {
	recipients := make(map[uuid.UUID]struct{})
	if ticket.Assignee != nil {
		recipients[ticket.Assignee.ID] = struct{}{}
	}
	if ticket.Category != nil {
		subs, err := s.subscriptions.GetSubscribersByEvent(ctx, ticket.ID, ticket.Category.ID, models.EventFieldName(event))
		if err != nil {
			return nil, fmt.Errorf("failed to get overdue subscribers: %w", err)
		}
		for _, id := range subs {
			recipients[id] = struct{}{}
		}

		catSubs, err := s.repo.GetCategoryEventSubscribers(ctx, ticket.Category.ID, models.EventFieldName(event))
		if err != nil {
			return nil, fmt.Errorf("failed to get overdue category subscribers: %w", err)
		}
		for _, id := range catSubs {
			recipients[id] = struct{}{}
		}
	}
	if ticket.Group != nil {
		grpSubs, err := s.repo.GetGroupEventSubscribers(ctx, ticket.Group.ID, models.EventFieldName(event))
		if err != nil {
			return nil, fmt.Errorf("failed to get overdue group subscribers: %w", err)
		}
		for _, id := range grpSubs {
			recipients[id] = struct{}{}
		}
	}
	return recipients, nil
}

// overdueRecipientsForTicket определяет фазу отправки по тикету и собирает
// получателей: первая отправка цикла просрочки — событие overdue (разово),
// последующие — overdueRepeat (периодические). Цикл считается новым, только
// если срок после последнего уведомления двигали в будущее (тикет успел
// перестать быть просроченным — видно по журналу смен срока): правка срока
// уже просроченного тикета (назад или вперёд на день) фазу не сбрасывает.
func (s *NotificationService) overdueRecipientsForTicket(ctx context.Context, ticket *models.Ticket) ([]uuid.UUID, error) {
	latest, err := s.repo.LatestNotificationAt(ctx, ticket.ID, string(models.NotificationTicketOverdue))
	if err != nil {
		return nil, fmt.Errorf("failed to check prior overdue notifications: %w", err)
	}
	event := models.EventOverdue
	if latest != nil {
		event = models.EventOverdueRepeat
		if ticket.DueDate != nil && latest.Before(*ticket.DueDate) {
			reset, err := s.repo.HasFutureDueDateChange(ctx, ticket.ID, *latest)
			if err != nil {
				return nil, fmt.Errorf("failed to check due date changes: %w", err)
			}
			if reset {
				event = models.EventOverdue
			}
		}
	}
	m := make(map[uuid.UUID]struct{})
	recipients, err := s.collectOverdueRecipients(ctx, ticket, event)
	if err != nil {
		return nil, err
	}
	for id := range recipients {
		m[id] = struct{}{}
	}
	pending := make([]uuid.UUID, 0, len(m))
	for id := range m {
		pending = append(pending, id)
	}
	return pending, nil
}

// NotifyOverdue — напоминание о просрочке одного тикета (обёртка над батчем).
func (s *NotificationService) NotifyOverdue(ctx context.Context, ticket *models.Ticket, rule *models.OverdueReminderRule) error {
	if ticket == nil {
		return nil
	}
	return s.NotifyOverdueBatch(ctx, []*models.Ticket{ticket}, rule)
}

// NotifyOverdueBatch — напоминания о просрочке пачки тикетов одного тика джоба.
// Дедуп по каждому тикету (CanSendReminder от интервала правила) — слот
// занимается до доставки, как у активных напоминаний. Получатели собираются
// по тикетам, затем отправляются по пользователям: если у получателя готовых
// тикетов больше порога — один дайджест-DM списком, иначе индивидуальные DM;
// для дайджеста строки журнала пишутся по каждому тикету (фаза следующей
// отправки определяется журналом).
func (s *NotificationService) NotifyOverdueBatch(ctx context.Context, tickets []*models.Ticket, rule *models.OverdueReminderRule) error {
	if len(tickets) == 0 {
		return nil
	}
	interval, title := overdueRuleParams(rule)

	perUser := make(map[uuid.UUID][]*models.Ticket)
	var userOrder []uuid.UUID
	// Эскалации собираются по менеджерам и отправляются после основного флоу
	// тем же порогом дайджеста: у менеджера с пачкой эскалированных тикетов —
	// одно DM списком, а не поток по одному на тикет.
	perManager := make(map[uuid.UUID][]*models.Ticket)
	var managerOrder []uuid.UUID
	var firstErr error
	rememberErr := func(err error) {
		if firstErr == nil {
			firstErr = err
		}
	}

	for _, ticket := range tickets {
		if ticket == nil {
			continue
		}
		var recipients []uuid.UUID
		ok, err := s.repo.CanSendReminder(ctx, ticket.ID, models.EventOverdue, reminderDedupInterval(interval))
		if err != nil {
			rememberErr(fmt.Errorf("failed to check overdue reminder: %w", err))
		} else if ok {
			recipients, err = s.overdueRecipientsForTicket(ctx, ticket)
			if err != nil {
				rememberErr(err)
				recipients = nil
			}
		}
		for _, userID := range recipients {
			if _, seen := perUser[userID]; !seen {
				userOrder = append(userOrder, userID)
			}
			perUser[userID] = append(perUser[userID], ticket)
		}
		// Эскалация менеджеру — аддитивная ветка: повторы исполнителю при этом
		// не останавливаются. Если менеджер уже получает этот тикет обычным
		// флоу в этом тике — эскалация не дублирует DM.
		eligible, err := s.overdueEscalationEligible(ctx, ticket, rule, recipients)
		if err != nil {
			rememberErr(err)
		} else if eligible {
			managerID := ticket.Manager.ID
			if _, seen := perManager[managerID]; !seen {
				managerOrder = append(managerOrder, managerID)
			}
			perManager[managerID] = append(perManager[managerID], ticket)
		}
	}

	for _, userID := range userOrder {
		list := perUser[userID]
		if len(list) > reminderDigestThreshold {
			if err := s.sendTicketDigest(ctx, userID, list, string(models.NotificationTicketOverdue), title); err != nil {
				rememberErr(err)
			}
			continue
		}
		for _, ticket := range list {
			if err := s.sendOverdueIndividual(ctx, userID, ticket, title); err != nil {
				rememberErr(err)
			}
		}
	}

	for _, managerID := range managerOrder {
		list := perManager[managerID]
		if len(list) > reminderDigestThreshold {
			if err := s.sendTicketDigest(ctx, managerID, list, string(models.NotificationTicketOverdue), title); err != nil {
				rememberErr(err)
			}
			continue
		}
		for _, ticket := range list {
			if err := s.sendOverdueIndividual(ctx, managerID, ticket, title); err != nil {
				rememberErr(err)
			}
		}
	}
	return firstErr
}

// overdueAgeDays — полных дней просрочки тикета (0 без срока или в будущем).
func overdueAgeDays(ticket *models.Ticket) int {
	if ticket == nil || ticket.DueDate == nil {
		return 0
	}
	d := time.Since(*ticket.DueDate)
	if d < 0 {
		return 0
	}
	return int(d / (24 * time.Hour))
}

// overdueEscalationEligible решает, положена ли тикету эскалация менеджеру
// в этом тике, и занимает дедуп-слот при положительном решении (отправка
// группой по менеджерам — в вызывающем батче, с тем же порогом дайджеста).
// Условия: возраст просрочки старше порога (rule.EscalationAfterDays),
// менеджер есть, не исполнитель и не получает тикет обычным флоу сейчас,
// включён одним из opt-in события overdue. Слот дедупа (ключ
// overdue_escalation) берётся первым — атомарность между репликами даёт сама
// CanSendReminder; если opt-in после этого не подтвердился, слот откатывается
// ReleaseReminderSlot, чтобы окно гонки не давало дублей.
func (s *NotificationService) overdueEscalationEligible(ctx context.Context, ticket *models.Ticket, rule *models.OverdueReminderRule, alreadyRecipients []uuid.UUID) (bool, error) {
	if rule == nil || rule.EscalationDays <= 0 || ticket.Manager == nil {
		return false, nil
	}
	if ticket.Assignee != nil && ticket.Assignee.ID == ticket.Manager.ID {
		return false, nil
	}
	for _, userID := range alreadyRecipients {
		if userID == ticket.Manager.ID {
			return false, nil
		}
	}
	if overdueAgeDays(ticket) <= rule.EscalationAfterDays {
		return false, nil
	}
	ok, err := s.repo.CanSendReminder(ctx, ticket.ID, models.EventOverdueEscalation,
		reminderDedupInterval(time.Duration(rule.EscalationDays)*24*time.Hour))
	if err != nil {
		return false, fmt.Errorf("failed to check overdue escalation: %w", err)
	}
	if !ok {
		return false, nil
	}
	recipients, err := s.collectOverdueRecipients(ctx, ticket, models.EventOverdue)
	if err != nil {
		return false, err
	}
	if _, ok := recipients[ticket.Manager.ID]; !ok {
		if err := s.repo.ReleaseReminderSlot(ctx, ticket.ID, models.EventOverdueEscalation); err != nil {
			return false, fmt.Errorf("failed to release overdue escalation slot: %w", err)
		}
		return false, nil
	}
	return true, nil
}

// sendOverdueIndividual шлёт персональный DM о просрочке одному получателю
// и фиксирует строку журнала при доставке.
func (s *NotificationService) sendOverdueIndividual(ctx context.Context, userID uuid.UUID, ticket *models.Ticket, title string) error {
	data, err := json.Marshal(map[string]any{
		"ticket_id": ticket.ID.String(),
		"title":     ticket.Title,
	})
	if err != nil {
		return fmt.Errorf("failed to marshal overdue notification data: %w", err)
	}
	dto := &models.CreateNotificationDTO{
		Type:  string(models.NotificationTicketOverdue),
		Title: title,
		Body:  ticket.Title,
		Data:  data,
	}
	delivered := s.deliver(ctx, ticket, []uuid.UUID{userID}, dto)
	s.persistForUsers(ctx, delivered, dto)
	logger.Info("overdue notification processed",
		logger.StringAttr("ticket_id", ticket.ID.String()),
		logger.StringAttr("title", ticket.Title),
		logger.StringAttr("priority", string(ticket.Priority)),
		logger.IntAttr("recipients", len(delivered)),
	)
	return nil
}

// overdueDigestItem — строка дайджеста в data.diges: форматтер собирает из неё ссылку и возраст просрочки.
type overdueDigestItem struct {
	TicketID string     `json:"ticket_id"`
	Number   *int       `json:"number,omitempty"`
	Title    string     `json:"title"`
	DueDate  *time.Time `json:"due_date,omitempty"`
}

// sendTicketDigest шлёт один DM списком тикетов получателю (общий для активных напоминаний и просрочки).
// Доставка определяется каналом по первому тикету (все тикеты батча одного
// реалма и приоритета); журнал пишется по каждому тикету при доставке.
func (s *NotificationService) sendTicketDigest(ctx context.Context, userID uuid.UUID, tickets []*models.Ticket, notifType, title string) error {
	shown := tickets
	if len(shown) > reminderDigestMaxItems {
		shown = shown[:reminderDigestMaxItems]
	}
	items := make([]overdueDigestItem, 0, len(shown))
	for _, ticket := range shown {
		items = append(items, overdueDigestItem{
			TicketID: ticket.ID.String(),
			Number:   ticket.TicketNumber,
			Title:    ticket.Title,
			DueDate:  ticket.DueDate,
		})
	}
	data, err := json.Marshal(map[string]any{
		"digest": items,
		"count":  len(tickets),
	})
	if err != nil {
		return fmt.Errorf("failed to marshal overdue digest data: %w", err)
	}
	dto := &models.CreateNotificationDTO{
		Type:  notifType,
		Title: title,
		Data:  data,
	}
	delivered := s.deliver(ctx, tickets[0], []uuid.UUID{userID}, dto)
	if len(delivered) == 0 {
		return nil
	}
	for _, ticket := range tickets {
		rowData, err := json.Marshal(map[string]any{
			"ticket_id": ticket.ID.String(),
			"title":     ticket.Title,
		})
		if err != nil {
			return fmt.Errorf("failed to marshal overdue notification data: %w", err)
		}
		row := &models.CreateNotificationDTO{
			Type:  notifType,
			Title: title,
			Body:  ticket.Title,
			Data:  rowData,
		}
		s.persistForUsers(ctx, delivered, row)
	}
	logger.Info("reminder digest sent",
		logger.StringAttr("user_id", userID.String()),
		logger.StringAttr("type", notifType),
		logger.IntAttr("tickets", len(tickets)),
	)
	return nil
}
