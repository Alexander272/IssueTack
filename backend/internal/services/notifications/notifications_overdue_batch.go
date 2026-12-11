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

// overdueDigestThreshold — порог дайджеста: получателю с числом готовых
// просроченных тикетов больше порога уходит одно сообщение списком вместо
// нескольких DM по одному тикету.
const overdueDigestThreshold = 3

// overdueDigestMaxItems — сколько тикетов показываем в дайджесте строками;
// остальные схлопываются в «…и ещё N».
const overdueDigestMaxItems = 10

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
// получателей: первая отправка (журнал пуст) — событие overdue (разово),
// последующие — overdueRepeat (периодические).
func (s *NotificationService) overdueRecipientsForTicket(ctx context.Context, ticket *models.Ticket) ([]uuid.UUID, error) {
	alreadyNotified, err := s.repo.HasNotificationForTicket(ctx, ticket.ID, string(models.NotificationTicketOverdue))
	if err != nil {
		return nil, fmt.Errorf("failed to check prior overdue notifications: %w", err)
	}
	event := models.EventOverdue
	if alreadyNotified {
		event = models.EventOverdueRepeat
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
		if err := s.escalateOverdueToManager(ctx, ticket, rule, title, recipients); err != nil {
			rememberErr(err)
		}
	}

	for _, userID := range userOrder {
		list := perUser[userID]
		if len(list) > overdueDigestThreshold {
			if err := s.sendOverdueDigest(ctx, userID, list, title); err != nil {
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

// escalateOverdueToManager — эскалация менеджеру: после порога просрочки
// (rule.EscalationAfterDays) каждые rule.EscalationDays дней. Получает только
// менеджер, сам включивший событие overdue (opt-in по категории/группе
// тикета); менеджер-исполнитель пропускается — он адресат обычных повторов,
// а уже получающий тикет обычным флоу в этом тике (alreadyRecipients) — тоже:
// эскалация не дублирует DM. Дедуп — отдельный ключ overdue_escalation,
// слот занимается только после проверки opt-in.
func (s *NotificationService) escalateOverdueToManager(ctx context.Context, ticket *models.Ticket, rule *models.OverdueReminderRule, title string, alreadyRecipients []uuid.UUID) error {
	if rule == nil || rule.EscalationDays <= 0 || ticket.Manager == nil {
		return nil
	}
	if ticket.Assignee != nil && ticket.Assignee.ID == ticket.Manager.ID {
		return nil
	}
	for _, userID := range alreadyRecipients {
		if userID == ticket.Manager.ID {
			return nil
		}
	}
	if overdueAgeDays(ticket) <= rule.EscalationAfterDays {
		return nil
	}
	recipients, err := s.collectOverdueRecipients(ctx, ticket, models.EventOverdue)
	if err != nil {
		return err
	}
	if _, ok := recipients[ticket.Manager.ID]; !ok {
		return nil
	}
	ok, err := s.repo.CanSendReminder(ctx, ticket.ID, models.EventOverdueEscalation,
		reminderDedupInterval(time.Duration(rule.EscalationDays)*24*time.Hour))
	if err != nil {
		return fmt.Errorf("failed to check overdue escalation: %w", err)
	}
	if !ok {
		return nil
	}
	return s.sendOverdueIndividual(ctx, ticket.Manager.ID, ticket, title)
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

// sendOverdueDigest шлёт один DM списком просроченных тикетов получателю.
// Доставка определяется каналом по первому тикету (все тикеты батча одного
// реалма и приоритета); журнал пишется по каждому тикету при доставке.
func (s *NotificationService) sendOverdueDigest(ctx context.Context, userID uuid.UUID, tickets []*models.Ticket, title string) error {
	shown := tickets
	if len(shown) > overdueDigestMaxItems {
		shown = shown[:overdueDigestMaxItems]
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
		Type:  string(models.NotificationTicketOverdue),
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
			Type:  string(models.NotificationTicketOverdue),
			Title: title,
			Body:  ticket.Title,
			Data:  rowData,
		}
		s.persistForUsers(ctx, delivered, row)
	}
	logger.Info("overdue digest sent",
		logger.StringAttr("user_id", userID.String()),
		logger.IntAttr("tickets", len(tickets)),
	)
	return nil
}
