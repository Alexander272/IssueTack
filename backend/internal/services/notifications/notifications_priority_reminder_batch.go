package notifications

import (
	"context"
	"fmt"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/pkg/logger"
	json "github.com/goccy/go-json"
	"github.com/google/uuid"
)

// NotifyPriorityReminderBatch — напоминания по приоритету пачки тикетов одного
// тика джоба, тем же механизмом, что у просрочки: дедуп по каждому тикету
// (CanSendReminder от интервала правила), получатели собираются по тикетам,
// затем отправляются по пользователям — больше порога дайджеста за тик:
// один DM списком, иначе индивидуальные DM. Журнал пишется по каждому тикету
// в обоих режимах.
func (s *NotificationService) NotifyPriorityReminderBatch(ctx context.Context, tickets []*models.Ticket, rule *models.PriorityReminderRule) error {
	if len(tickets) == 0 || rule == nil {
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
		sent, err := s.repo.CanSendReminder(ctx, ticket.ID, event, reminderDedupInterval(rule.Interval))
		if err != nil {
			rememberErr(fmt.Errorf("failed to check %s reminder: %w", event, err))
			continue
		}
		if !sent {
			continue
		}
		recipients, err := s.collectPriorityRecipients(ctx, ticket, event)
		if err != nil {
			rememberErr(err)
			continue
		}
		for userID := range recipients {
			if _, seen := perUser[userID]; !seen {
				userOrder = append(userOrder, userID)
			}
			perUser[userID] = append(perUser[userID], ticket)
		}
	}

	for _, userID := range userOrder {
		list := perUser[userID]
		if len(list) > reminderDigestThreshold {
			if err := s.sendTicketDigest(ctx, userID, list, notifType, title); err != nil {
				rememberErr(err)
			}
			continue
		}
		for _, ticket := range list {
			if err := s.sendPriorityIndividual(ctx, userID, ticket, event, notifType, title); err != nil {
				rememberErr(err)
			}
		}
	}
	return firstErr
}

// sendPriorityIndividual шлёт персональный DM напоминания по приоритету
// одному получателю и фиксирует строку журнала при доставке.
func (s *NotificationService) sendPriorityIndividual(ctx context.Context, userID uuid.UUID, ticket *models.Ticket, event, notifType, title string) error {
	data, err := json.Marshal(map[string]any{
		"ticket_id": ticket.ID.String(),
		"title":     ticket.Title,
	})
	if err != nil {
		return fmt.Errorf("failed to marshal %s notification data: %w", event, err)
	}
	dto := &models.CreateNotificationDTO{
		Type:  notifType,
		Title: title,
		Body:  ticket.Title,
		Data:  data,
	}
	delivered := s.deliver(ctx, ticket, []uuid.UUID{userID}, dto)
	s.persistForUsers(ctx, delivered, dto)

	logger.Info("priority reminder processed",
		logger.StringAttr("event", event),
		logger.StringAttr("ticket_id", ticket.ID.String()),
		logger.IntAttr("recipients", len(delivered)),
	)
	return nil
}
