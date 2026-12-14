package tickets

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/access"
	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/google/uuid"
)

// Take — «взять заявку в работу»: пользователь назначает себя исполнителем
// (assignee) и переводит заявку в статус in_progress. Разрешено, если заявка
// активна (не resolved/closed/cancelled), пользователь имеет read-доступ и заявка
// «забираема» — не имеет исполнителя вовсе, либо исполнитель — другой пользователь,
// а заявка ещё в статусе open. Начальник области (в т.ч. root в реалме тикета)
// может забрать и уже ведущуюся другим заявку: он и так вправе переназначить её
// через Update (adminOnlyEdit). Если исполнитель уже является текущим
// пользователем — отказ (нет смысла брать собственную заявку).
//
// Все отказы по правам возвращают один ErrPermissionDenied (AU002), поэтому
// причина отказа пишется в Warn-лог (denied): без неё разбор «почему root
// получил 403» упирался в одинаковые строки логов.
func (s *TicketService) Take(ctx context.Context, dto *models.TakeTicketDTO) error {
	ticket, err := s.repo.GetByID(ctx, &models.GetTicketByIdDTO{ID: dto.ID})
	if err != nil {
		return fmt.Errorf("failed to get ticket by id. error: %w", err)
	}

	if ticket.Status.IsInactive() {
		return models.ErrTicketFrozen
	}

	denied := func(reason string) error {
		return denyTicketAccess("take", reason, dto.Actor.ID, dto.ID)
	}

	if err := s.access.CheckAccessOnTicket(ctx, ticket, dto.Actor.ID, string(access.Read)); err != nil {
		if errors.Is(err, models.ErrPermissionDenied) {
			return denied("read_access")
		}
		return err
	}

	// Заказчик (owner) и наблюдатель («Уведомлять») с доступом только по чтению
	// не могут «взять заявку»: их роль — просмотр/комментарий/решения владельца.
	// Автор без групп (IsCustomer) — тоже заказчик, а не рабочий, поэтому «взять» ему нельзя.
	ownerReadOnly, err := s.access.OwnerReadOnly(ctx, ticket, dto.Actor.ID)
	if err != nil {
		return err
	}
	if ownerReadOnly {
		return denied("owner_readonly")
	}
	notifierReadOnly, err := s.access.NotifierReadOnly(ctx, ticket, dto.Actor.ID)
	if err != nil {
		return err
	}
	if notifierReadOnly {
		return denied("notifier_readonly")
	}
	if ticket.Creator.ID == dto.Actor.ID {
		customer, err := s.access.IsCustomer(ctx, ticket, dto.Actor.ID)
		if err != nil {
			return err
		}
		if customer {
			return denied("customer_creator")
		}
	}

	if ticket.Assignee != nil {
		if ticket.Assignee.ID == dto.Actor.ID {
			return denied("already_assignee")
		}
		if ticket.Status != models.StatusOpen {
			supervisor, err := s.access.IsRealmSupervisor(ctx, dto.Actor.ID, ticketRealm(ticket))
			if err != nil {
				return err
			}
			if !supervisor {
				return denied("assigned_to_other")
			}
		}
	}

	var realmID *uuid.UUID
	if dto.RealmID != "" {
		if rid, parseErr := uuid.Parse(dto.RealmID); parseErr == nil {
			realmID = &rid
		}
	}
	dtoUpdate := &models.TicketDTO{
		ID:         &dto.ID,
		Actor:      dto.Actor,
		RealmID:    realmID,
		Status:     models.StatusInProgress,
		AssigneeID: &dto.Actor.ID,
	}
	dtoUpdate.MarkProvided("status")
	dtoUpdate.MarkProvided("assigneeId")

	var changes []*models.FieldChange
	err = s.tx.WithinTransaction(ctx, func(newTx repository.Tx) error {
		oldTicket, loadErr := s.repo.GetByID(ctx, &models.GetTicketByIdDTO{ID: dto.ID})
		if loadErr != nil {
			return loadErr
		}

		changes = dtoUpdate.GetChanges(oldTicket)

		if err := s.repo.Update(ctx, newTx, dtoUpdate); err != nil {
			return fmt.Errorf("failed to update ticket. error: %w", err)
		}

		if len(changes) > 0 {
			oldMap, newMap := s.logValues(ctx, oldTicket, changes)

			log := &models.ActivityLogDTO{
				Action:        "updated",
				ChangedBy:     dto.Actor.ID,
				ChangedByName: dto.Actor.Name,
				EntityType:    string(access.ResourceTicket),
				EntityID:      dto.ID,
				Entity:        oldTicket.Title,
			}
			if err := log.SetOldValues(oldMap); err != nil {
				return fmt.Errorf("set old values: %w", err)
			}
			if err := log.SetNewValues(newMap); err != nil {
				return fmt.Errorf("set new values: %w", err)
			}
			if err := s.logs.Create(ctx, newTx, []*models.ActivityLogDTO{log}); err != nil {
				return fmt.Errorf("store logs: %w", err)
			}
		}

		return nil
	})
	if err != nil {
		return err
	}

	if len(changes) > 0 {
		updated, err := s.repo.GetByID(ctx, &models.GetTicketByIdDTO{ID: dto.ID})
		if err != nil {
			s.notifyBestEffort("update", dto.ID, ticket.Title, err)
		} else if err := s.notifications.TicketUpdated(ctx, updated, dto.Actor.ID, changes); err != nil {
			s.notifyBestEffort("update", dto.ID, ticket.Title, err)
		}
	}
	return nil
}

// Transfer передаёт заявку от текущего исполнителя другому участнику той же
// группы. Только текущий исполнитель (assignee) может передать заявку; статус
// при передаче не меняется. Замороженные (resolved/closed/cancelled) заявки
// передавать нельзя.
func (s *TicketService) Transfer(ctx context.Context, dto *models.TransferTicketDTO) error {
	ticket, err := s.repo.GetByID(ctx, &models.GetTicketByIdDTO{ID: *dto.ID})
	if err != nil {
		return fmt.Errorf("failed to get ticket by id. error: %w", err)
	}

	if ticket.Status.IsInactive() {
		return models.ErrTicketFrozen
	}

	// Передавать может только текущий исполнитель.
	if ticket.Assignee == nil || ticket.Assignee.ID != dto.Actor.ID {
		return models.ErrPermissionDenied
	}

	// Новый исполнитель обязан быть участником той же группы, что и тикет.
	if err := s.validateAssigneeForAssign(ctx, ticket, dto.AssigneeID); err != nil {
		return err
	}

	var realmID *uuid.UUID
	if dto.RealmID != "" {
		if rid, parseErr := uuid.Parse(dto.RealmID); parseErr == nil {
			realmID = &rid
		}
	}

	dtoUpdate := &models.TicketDTO{
		ID:         dto.ID,
		Actor:      dto.Actor,
		RealmID:    realmID,
		AssigneeID: dto.AssigneeID,
	}
	dtoUpdate.MarkProvided("assigneeId")

	var changes []*models.FieldChange
	err = s.tx.WithinTransaction(ctx, func(newTx repository.Tx) error {
		oldTicket, loadErr := s.repo.GetByID(ctx, &models.GetTicketByIdDTO{ID: *dto.ID})
		if loadErr != nil {
			return loadErr
		}

		changes = dtoUpdate.GetChanges(oldTicket)

		if err := s.repo.Update(ctx, newTx, dtoUpdate); err != nil {
			return fmt.Errorf("failed to update ticket. error: %w", err)
		}

		if len(changes) > 0 {
			oldMap, newMap := s.logValues(ctx, oldTicket, changes)

			log := &models.ActivityLogDTO{
				Action:        "updated",
				ChangedBy:     dto.Actor.ID,
				ChangedByName: dto.Actor.Name,
				EntityType:    string(access.ResourceTicket),
				EntityID:      *dto.ID,
				Entity:        oldTicket.Title,
			}
			if err := log.SetOldValues(oldMap); err != nil {
				return fmt.Errorf("set old values: %w", err)
			}
			if err := log.SetNewValues(newMap); err != nil {
				return fmt.Errorf("set new values: %w", err)
			}
			if err := s.logs.Create(ctx, newTx, []*models.ActivityLogDTO{log}); err != nil {
				return fmt.Errorf("store logs: %w", err)
			}
		}

		return nil
	})
	if err != nil {
		return err
	}

	if len(changes) > 0 {
		updated, err := s.repo.GetByID(ctx, &models.GetTicketByIdDTO{ID: *dto.ID})
		if err != nil {
			s.notifyBestEffort("transfer", *dto.ID, ticket.Title, err)
		} else if err := s.notifications.TicketUpdated(ctx, updated, dto.Actor.ID, changes); err != nil {
			s.notifyBestEffort("transfer", *dto.ID, ticket.Title, err)
		}
	}
	return nil
}

// Delete удаляет тикет: проверяет право на удаление, сохраняет снимок данных
// в журнале и отправляет уведомление об удалении.
func (s *TicketService) Delete(ctx context.Context, dto *models.DeleteTicketDTO) error {
	if err := s.access.CheckAccess(ctx, &models.AccessCheckDTO{TicketID: dto.ID, UserID: dto.Actor.ID, Action: string(access.Delete)}); err != nil {
		return err
	}

	var ticket *models.Ticket
	// Директории вложений удаляются после коммита, поэтому id подзадач нужно
	// сохранить из транзакции наружу.
	var deletedSubIDs []uuid.UUID
	err := s.tx.WithinTransaction(ctx, func(newTx repository.Tx) error {
		// Основную заявку с дублями удалять нельзя: tickets.duplicate_of защищён
		// ON DELETE RESTRICT. Блокируем строку FOR UPDATE (конфликтует с KEY SHARE,
		// который берёт FK при связывании дубля) и проверяем ссылки в той же
		// транзакции — иначе между проверкой и DELETE успели бы linked'нуть дубль,
		// и пользователь получил бы сырую FK-ошибку вместо TK015.
		if err := s.repo.LockTickets(ctx, newTx, []uuid.UUID{dto.ID}); err != nil {
			return err
		}
		hasDuplicates, err := s.repo.HasDuplicateReferences(ctx, newTx, dto.ID)
		if err != nil {
			return fmt.Errorf("failed to check duplicate references: %w", err)
		}
		if hasDuplicates {
			return models.ErrDuplicatePrimaryHasDuplicates
		}

		var loadErr error
		ticket, loadErr = s.repo.GetByID(ctx, &models.GetTicketByIdDTO{ID: dto.ID})
		if loadErr != nil {
			return fmt.Errorf("failed to load ticket: %w", loadErr)
		}

		snapshot := map[string]any{
			"title":    ticket.Title,
			"status":   ticket.Status,
			"priority": ticket.Priority,
		}
		if ticket.Assignee != nil {
			snapshot["assignee"] = s.logUserLabel(ctx, ticket.Assignee.ID)
		}
		log := &models.ActivityLogDTO{
			Action:        "deleted",
			ChangedBy:     dto.Actor.ID,
			ChangedByName: dto.Actor.Name,
			EntityType:    string(access.ResourceTicket),
			EntityID:      dto.ID,
			Entity:        ticket.Title,
		}
		if err := log.SetOldValues(snapshot); err != nil {
			return fmt.Errorf("set old values: %w", err)
		}
		if err := s.logs.Create(ctx, newTx, []*models.ActivityLogDTO{log}); err != nil {
			return fmt.Errorf("store log: %w", err)
		}

		// Вложения не привязаны к тикету внешним ключом (полиморфный entity_id),
		// поэтому при удалении тикета их нужно вычищать явно: записи из БД
		// (ticket/{id} и subtask/{id}). Директории с файлами удаляются ПОСЛЕ
		// коммита транзакции — файловая система в неё не входит, и удаление до
		// коммита при откате (например, на s.repo.Delete ниже) потеряло бы файлы
		// безвозвратно. См. AttachmentService.DeleteByEntity / RemoveEntityDir.
		if err := s.attachments.DeleteByEntity(ctx, newTx, "ticket", dto.ID); err != nil {
			return fmt.Errorf("failed to cleanup ticket attachments: %w", err)
		}
		subs, subsErr := s.subtasks.GetByTicketID(ctx, dto.ID, dto.Actor.ID)
		if subsErr != nil {
			return fmt.Errorf("failed to load ticket subtasks: %w", subsErr)
		}
		subIDs := make([]uuid.UUID, 0, len(subs))
		for _, sub := range subs {
			if err := s.attachments.DeleteByEntity(ctx, newTx, "subtask", sub.ID); err != nil {
				return fmt.Errorf("failed to cleanup subtask attachments: %w", err)
			}
			subIDs = append(subIDs, sub.ID)
		}

		if err := s.repo.Delete(ctx, newTx, dto); err != nil {
			return fmt.Errorf("failed to delete ticket. error: %w", err)
		}
		deletedSubIDs = subIDs
		return nil
	})
	if err != nil {
		return err
	}

	// Транзакция закоммичена — теперь директории можно снимать с диска.
	s.attachments.RemoveEntityDir("ticket", dto.ID)
	for _, subID := range deletedSubIDs {
		s.attachments.RemoveEntityDir("subtask", subID)
	}

	if err := s.notifications.TicketDeleted(ctx, ticket); err != nil {
		s.notifyBestEffort("delete", ticket.ID, ticket.Title, err)
	}

	return nil
}

// AutoCloseResolved автоматически закрывает resolved-тикеты с истёкшей
// задержкой и возвращает количество закрытых. При неположительной задержке
// ничего не делает. Temporary-пины закрываемых заявок снимаются в той же
// транзакции — автозакрытие идёт мимо TicketService.Update.
func (s *TicketService) AutoCloseResolved(ctx context.Context, delay time.Duration) (int64, error) {
	if delay <= 0 {
		return 0, nil
	}

	cutoff := time.Now().Add(-delay)

	var closedIDs []uuid.UUID
	err := s.tx.WithinTransaction(ctx, func(newTx repository.Tx) error {
		ids, err := s.repo.CloseResolved(ctx, newTx, cutoff)
		if err != nil {
			return err
		}
		if len(ids) == 0 {
			return nil
		}
		if err := s.favorites.DeleteTemporaryByTickets(ctx, newTx, ids); err != nil {
			return fmt.Errorf("failed to cleanup favorites of auto-closed tickets: %w", err)
		}
		closedIDs = ids
		return nil
	})

	// Автозакрытие — техническое действие планировщика: как и остальные
	// cron-задачи, оно меняет статус молча, уведомления не шлём. Обычное
	// закрытие через TicketService.Update по-прежнему уведомляет наблюдателей.

	return int64(len(closedIDs)), err
}
