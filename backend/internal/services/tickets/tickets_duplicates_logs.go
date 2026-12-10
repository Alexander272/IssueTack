package tickets

import (
	"context"
	"fmt"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/google/uuid"
)

func uniqueUUIDs(ids []uuid.UUID) []uuid.UUID {
	seen := make(map[uuid.UUID]struct{}, len(ids))
	out := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if id == uuid.Nil {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

func chainIDs(nodes []repository.DuplicateNode) []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(nodes))
	for _, n := range nodes {
		ids = append(ids, n.ID)
	}
	return ids
}

// writeDuplicateLogs пишет журнал операции по всем затронутым заявкам одной
// записью на заявку — в той же транзакции, что и изменение связей.
func (s *TicketService) writeDuplicateLogs(
	ctx context.Context, tx repository.Tx, actor *models.Actor,
	action models.ActivityType, ids []uuid.UUID, oldVal, newVal string,
) error {
	// В журнал пишем человекочитаемые ссылки: activityMeta.ts рендерит эти
	// значения как plain, и сырой uuid выглядел бы в «Истории» как мусор.
	// В Data уведомлений остаются исходные id — там их парсит нотификатор.
	oldDisplay := s.resolveTicketRefLabel(ctx, oldVal)
	newDisplay := s.resolveTicketRefLabel(ctx, newVal)
	logs := make([]*models.ActivityLogDTO, 0, len(ids))
	for _, id := range ids {
		if id == uuid.Nil {
			continue
		}
		log := &models.ActivityLogDTO{
			Action:        string(action),
			ChangedBy:     actor.ID,
			ChangedByName: actor.Name,
			EntityType:    models.EntityTypeTicket,
			EntityID:      id,
			Entity:        models.TicketRef(&models.Ticket{ID: id}),
		}
		if err := log.SetOldValues(map[string]string{string(action): oldDisplay}); err != nil {
			return err
		}
		if err := log.SetNewValues(map[string]string{string(action): newDisplay}); err != nil {
			return err
		}
		logs = append(logs, log)
	}
	if len(logs) == 0 {
		return nil
	}
	if err := s.logs.Create(ctx, tx, logs); err != nil {
		return fmt.Errorf("store duplicate logs: %w", err)
	}
	return nil
}

// writeStatusLog фиксирует закрытие/восстановление статуса отдельной строкой:
// вкладка «История» показывает и саму связь дубля, и смену статуса.
func (s *TicketService) writeStatusLog(
	ctx context.Context, tx repository.Tx, actor *models.Actor,
	ticket *models.Ticket, from, to models.TicketStatus,
) error {
	log := &models.ActivityLogDTO{
		Action:        string(models.ActionStatusChanged),
		ChangedBy:     actor.ID,
		ChangedByName: actor.Name,
		EntityType:    models.EntityTypeTicket,
		EntityID:      ticket.ID,
		Entity:        ticket.Title,
	}
	if err := log.SetOldValues(map[string]string{string(models.ActionStatusChanged): string(from)}); err != nil {
		return err
	}
	if err := log.SetNewValues(map[string]string{string(models.ActionStatusChanged): string(to)}); err != nil {
		return err
	}
	return s.logs.Create(ctx, tx, []*models.ActivityLogDTO{log})
}

// notifyDuplicateBestEffort — уведомление после коммита: недоступность
// Mattermost не превращает уже зафиксированную операцию в ошибку клиенту.
func (s *TicketService) notifyDuplicateBestEffort(ctx context.Context, duplicateID, primaryID, actorID uuid.UUID, linked bool) {
	duplicate, err := s.repo.GetByID(ctx, &models.GetTicketByIdDTO{ID: duplicateID})
	if err != nil {
		s.notifyBestEffort("duplicate", duplicateID, "", err)
		return
	}
	primary, err := s.repo.GetByID(ctx, &models.GetTicketByIdDTO{ID: primaryID})
	if err != nil {
		s.notifyBestEffort("duplicate", duplicateID, duplicate.Title, err)
		return
	}
	if err := s.notifications.NotifyDuplicate(ctx, duplicate, primary, actorID, linked); err != nil {
		s.notifyBestEffort("duplicate", duplicateID, duplicate.Title, err)
	}
}

// duplicateObserverIDs — все, кто должен следить за основной после связывания:
// автор и заказчик дубля плюс его явный список «Уведомлять». Источник явного
// списка (ticket_notifiers дубля) не трогается: при отвязке DeleteDuplicateNotifiers
// убирает только эти производные строки, а наблюдатели остаются на дубле.
// Это не список получателей события: актор исключается только при рассылке
// уведомления (NotifyDuplicate), но не здесь.
func duplicateObserverIDs(t *models.Ticket) []uuid.UUID {
	ids := []uuid.UUID{}
	seen := make(map[uuid.UUID]struct{})
	add := func(id uuid.UUID) {
		if id == uuid.Nil {
			return
		}
		if _, ok := seen[id]; ok {
			return
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}

	add(t.Creator.ID)
	if t.Owner != nil {
		add(t.Owner.ID)
	}
	for i := range t.Notifiers {
		add(t.Notifiers[i].ID)
	}
	return ids
}
