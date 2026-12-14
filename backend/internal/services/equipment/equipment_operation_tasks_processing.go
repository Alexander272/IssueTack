package equipment

import (
	"context"
	"fmt"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/pkg/error_bot"
	"github.com/google/uuid"
)

// Фоновая обработка сроков возврата: создание заявок по правилам
// return_due_expiring для открытых выдач с приближающимся return_due_at
// (вызывается планировщиком, см. EquipmentOperationTasks).

// ProcessReturnDueExpiring создаёт заявки по правилам return_due_expiring для
// открытых выдач, у которых приближается срок возврата. notifyBefore — общий
// горизонт поиска; правило срабатывает, когда до return_due_at остаётся не
// больше DaysBefore дней. Дедупликация — по equipment_reminder_last_sent, ключ
// включает id выдачи: возврат и повторная выдача с новым сроком снова создадут
// заявку, а повторный прогон cron по той же выдаче — нет.
func (s *EquipmentOperationTaskService) ProcessReturnDueExpiring(ctx context.Context, now time.Time, notifyBefore time.Duration) error {
	if s.repo == nil || s.tickets == nil {
		return nil
	}
	if notifyBefore <= 0 {
		notifyBefore = 30 * 24 * time.Hour
	}

	items, err := s.repo.GetReturnDueExpiring(ctx, now.Add(notifyBefore))
	if err != nil {
		return fmt.Errorf("failed to get expiring equipment returns: %w", err)
	}

	rulesByRealm := map[uuid.UUID][]*models.EquipmentOperationTask{}
	for _, item := range items {
		if _, ok := rulesByRealm[item.RealmID]; ok {
			continue
		}
		op := models.EquipmentOperationReturnDueExpiring
		rules, err := s.repo.GetOperationTasks(ctx, item.RealmID, &op)
		if err != nil {
			error_bot.BestEffort("failed to load return due operation tasks", err, map[string]string{"realm_id": item.RealmID.String()})
			rulesByRealm[item.RealmID] = nil
			continue
		}
		enabled := make([]*models.EquipmentOperationTask, 0, len(rules))
		for _, r := range rules {
			if r.Enabled && r.Action == models.EquipmentActionCreateTicket {
				enabled = append(enabled, r)
			}
		}
		rulesByRealm[item.RealmID] = enabled
	}

	for _, item := range items {
		rules := rulesByRealm[item.RealmID]
		for _, rule := range rules {
			days := rule.DaysBefore
			if days < 0 {
				days = 0
			}
			deadline := now.AddDate(0, 0, days)
			if item.ReturnDueAt.After(deadline) {
				continue
			}
			event := fmt.Sprintf("rd_task:%s:%s", rule.ID.String(), item.AssignmentID.String())
			ok, err := s.repo.CanSendEquipmentReminder(ctx, item.EquipmentID, event, 365*24*time.Hour)
			if err != nil {
				error_bot.BestEffort("failed to check return due task dedup", err, map[string]string{"equipment_id": item.EquipmentID.String()})
				continue
			}
			if !ok {
				continue
			}
			if err := s.createReturnDueTicket(ctx, item, rule); err != nil {
				error_bot.BestEffort("failed to create return due expiry ticket", err, map[string]string{
					"equipment_id": item.EquipmentID.String(),
					"rule_id":      rule.ID.String(),
				})
			}
		}
	}
	return nil
}

func (s *EquipmentOperationTaskService) createReturnDueTicket(ctx context.Context, item *models.EquipmentDueReturn, rule *models.EquipmentOperationTask) error {
	// Автор заявки — тот, кто оформил выдачу. Если его в данных нет (например,
	// старая строка), берём автора единицы: без актора TicketService.Create
	// откажет, а задача должна отработать.
	actorID := item.IssuedBy
	if actorID == uuid.Nil && item.CreatedBy != nil {
		actorID = *item.CreatedBy
	}
	if actorID == uuid.Nil {
		return fmt.Errorf("equipment %s has no actor for return due task", item.EquipmentID)
	}

	title := rule.Title
	description := rule.Description
	if title == "" {
		title = fmt.Sprintf("Срок возврата оборудования: %s", item.Name)
	}
	if description == "" {
		inv := ""
		if item.InventoryNumber != nil && *item.InventoryNumber != "" {
			inv = fmt.Sprintf(" (инв. № %s)", *item.InventoryNumber)
		}
		holder := item.HolderName
		if holder == "" {
			holder = "не указан"
		}
		if item.SiteName != "" {
			holder = fmt.Sprintf("%s, %s", holder, item.SiteName)
		}
		description = fmt.Sprintf("У оборудования «%s»%s %s истекает срок возврата. Закреплено за: %s.",
			item.Name, inv, item.ReturnDueAt.Format("02.01.2006"), holder)
	}

	priority := models.Priority(rule.Priority)
	if !priority.IsValid() {
		priority = ""
	}

	var siteID uuid.UUID
	if item.SiteID != nil {
		siteID = *item.SiteID
	}

	dto := &models.TicketDTO{
		Title:       title,
		Description: description,
		Status:      models.StatusOpen,
		Priority:    priority,
		RealmID:     &item.RealmID,
		SiteID:      siteID,
		CategoryID:  rule.CategoryID,
		CreatorID:   actorID,
		OwnerID:     &actorID,
		AssigneeID:  &actorID,
		EquipmentID: &item.EquipmentID,
		Actor:       &models.Actor{ID: actorID},
		DueDate:     operationDueDate(rule.DueDays),
	}
	return s.createTicket(ctx, dto)
}
