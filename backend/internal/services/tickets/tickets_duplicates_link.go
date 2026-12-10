package tickets

import (
	"context"
	"fmt"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/google/uuid"
)

// LinkDuplicate связывает заявку с основной. Если основная сама является дублем,
// цепочка сплющивается: все ссылки переводятся на её корень. Операция целиком
// идёт в одной транзакции, с блокировкой всей затронутой ветки.
func (s *TicketService) LinkDuplicate(ctx context.Context, dto *models.LinkDuplicateDTO) (*models.DuplicateLinkResult, error) {
	if dto == nil || dto.Actor == nil {
		return nil, models.ErrInvalidInput
	}
	if dto.ID == dto.PrimaryID {
		return nil, models.ErrDuplicateOwnTicket
	}

	var result *models.DuplicateLinkResult
	err := s.tx.WithinTransaction(ctx, func(tx repository.Tx) error {
		duplicate, err := s.repo.GetByID(ctx, &models.GetTicketByIdDTO{ID: dto.ID})
		if err != nil {
			return err
		}
		primary, err := s.repo.GetByID(ctx, &models.GetTicketByIdDTO{ID: dto.PrimaryID})
		if err != nil {
			return models.ErrDuplicateNotFound
		}
		if err := s.duplicateAccess(ctx, duplicate, primary, dto.Actor.ID); err != nil {
			return err
		}
		if !duplicateSourceAllowed(duplicate) {
			return models.ErrDuplicateStatusNotAllowed
		}
		if !duplicatePrimaryAllowed(primary) {
			return models.ErrDuplicatePrimaryInactive
		}

		// Блокируем все затронутые вершины до пересчёта цепочки: параллельные
		// link/unlink не должны оставить петлю или «потерять» потомков.
		ids := []uuid.UUID{duplicate.ID, primary.ID}
		for _, start := range []uuid.UUID{duplicate.ID, primary.ID} {
			chain, err := s.repo.GetDuplicateChain(ctx, tx, start)
			if err != nil {
				return err
			}
			for _, node := range chain {
				ids = append(ids, node.ID)
			}
		}
		if err := s.lockDuplicateTree(ctx, tx, ids); err != nil {
			return err
		}

		// После блокировки состояние могло измениться — перечитываем и проверяем
		// заново, чтобы гонка не превратила цепочку в цикл.
		duplicate, err = s.repo.GetByID(ctx, &models.GetTicketByIdDTO{ID: dto.ID})
		if err != nil {
			return err
		}
		primary, err = s.repo.GetByID(ctx, &models.GetTicketByIdDTO{ID: dto.PrimaryID})
		if err != nil {
			return models.ErrDuplicateNotFound
		}
		if !duplicateSourceAllowed(duplicate) {
			return models.ErrDuplicateStatusNotAllowed
		}
		if !duplicatePrimaryAllowed(primary) {
			return models.ErrDuplicatePrimaryInactive
		}

		chain, err := s.repo.GetDuplicateChain(ctx, tx, primary.ID)
		if err != nil {
			return err
		}
		for _, node := range chain {
			if node.ID == duplicate.ID {
				return models.ErrDuplicateCycle
			}
		}
		root := chain[len(chain)-1].ID
		result = &models.DuplicateLinkResult{RootID: root, Chain: chainIDs(append([]repository.DuplicateNode{{ID: duplicate.ID}}, chain...))}

		// Основная сама дубль → переносим всех её дублей на корень, чтобы
		// цепочка не углублялась и её устойчивость не зависела от порядка операций.
		if root != primary.ID {
			children, err := s.repo.GetDuplicateDescendants(ctx, tx, []uuid.UUID{primary.ID})
			if err != nil {
				return err
			}
			if err := s.repo.RepointDuplicates(ctx, tx, primary.ID, root); err != nil {
				return err
			}
			if err := s.repo.MoveDuplicateNotifiers(ctx, tx, primary.ID, root); err != nil {
				return err
			}
			var repointed []uuid.UUID
			for _, id := range children {
				if id != primary.ID && id != duplicate.ID {
					repointed = append(repointed, id)
				}
			}
			if err := s.writeDuplicateLogs(ctx, tx, dto.Actor, models.ActionDuplicateRepointed, repointed, primary.Ref(), root.String()); err != nil {
				return err
			}
			primary, err = s.repo.GetByID(ctx, &models.GetTicketByIdDTO{ID: root})
			if err != nil {
				return err
			}
		}
		result.RootTicketNumber = primary.TicketNumber

		previousStatus := duplicate.Status
		oldPrimaryID := duplicate.DuplicateOf
		switch {
		case oldPrimaryID == nil:
			// Новая связь: закрываем дубль и запоминаем прежний статус.
			if err := s.repo.SetDuplicate(ctx, tx, duplicate.ID, root, previousStatus); err != nil {
				return err
			}
			if err := s.favorites.DeleteTemporaryByTickets(ctx, tx, []uuid.UUID{duplicate.ID}); err != nil {
				return fmt.Errorf("failed to cleanup favorites of linked duplicate: %w", err)
			}
			if err := s.writeDuplicateLogs(ctx, tx, dto.Actor, models.ActionDuplicateLinked,
				[]uuid.UUID{duplicate.ID}, "none", primary.Ref()); err != nil {
				return err
			}
			if err := s.writeStatusLog(ctx, tx, dto.Actor, duplicate, previousStatus, models.StatusClosed); err != nil {
				return err
			}
		case *oldPrimaryID != root:
			// Дубль уже привязан: меняем только основную, status и previous_status
			// остаются как есть (заявка уже закрыта).
			if err := s.repo.RepointOne(ctx, tx, duplicate.ID, root); err != nil {
				return err
			}
			if err := s.repo.MoveDuplicateNotifier(ctx, tx, *oldPrimaryID, root, duplicate.ID); err != nil {
				return err
			}
			if err := s.writeDuplicateLogs(ctx, tx, dto.Actor, models.ActionDuplicateRepointed,
				[]uuid.UUID{duplicate.ID}, oldPrimaryID.String(), primary.Ref()); err != nil {
				return err
			}
		default:
			// Выбрали основную, на которую дубль уже ссылается (например, после
			// flatten промежуточную основу). Переписывать и логировать нечего —
			// observers ниже всё равно остаются привязанными к корню.
		}

		// Автор, заказчик и явные наблюдатели дубля становятся неявными
		// наблюдателями основной — иначе ссылка из уведомления будет для них
		// неоткрываемой. Актора НЕ исключаем: если он сам автор дубля, ему всё
		// равно нужен доступ к основной. От уведомления о собственном действии
		// его отсекает NotifyDuplicate.
		for _, userID := range duplicateObserverIDs(duplicate) {
			if err := s.repo.AddDuplicateNotifier(ctx, tx, root, userID, duplicate.ID, dto.Actor.ID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	s.notifyDuplicateBestEffort(ctx, dto.ID, result.RootID, dto.Actor.ID, true)
	return result, nil
}

// UnlinkDuplicate снимает пометку дубля. Это осознанное исключение из
// ErrTicketFrozen: статус восстанавливается из previous_status, closed_at
// сбрасывается, resolved_at сохраняется.
func (s *TicketService) UnlinkDuplicate(ctx context.Context, dto *models.UnlinkDuplicateDTO) (*models.DuplicateLinkResult, error) {
	if dto == nil || dto.Actor == nil {
		return nil, models.ErrInvalidInput
	}

	var result *models.DuplicateLinkResult
	err := s.tx.WithinTransaction(ctx, func(tx repository.Tx) error {
		duplicate, err := s.repo.GetByID(ctx, &models.GetTicketByIdDTO{ID: dto.ID})
		if err != nil {
			return err
		}
		if duplicate.DuplicateOf == nil {
			return models.ErrDuplicateNotLinked
		}
		primary, err := s.repo.GetByID(ctx, &models.GetTicketByIdDTO{ID: *duplicate.DuplicateOf})
		if err != nil {
			return err
		}
		allowed, err := s.canUnlinkDuplicate(ctx, duplicate, primary, dto.Actor.ID)
		if err != nil {
			return err
		}
		if !allowed {
			return models.ErrPermissionDenied
		}

		ids := []uuid.UUID{duplicate.ID, primary.ID}
		chain, err := s.repo.GetDuplicateChain(ctx, tx, primary.ID)
		if err != nil {
			return err
		}
		for _, node := range chain {
			ids = append(ids, node.ID)
		}
		if err := s.lockDuplicateTree(ctx, tx, ids); err != nil {
			return err
		}

		duplicate, err = s.repo.GetByID(ctx, &models.GetTicketByIdDTO{ID: dto.ID})
		if err != nil {
			return err
		}
		if duplicate.DuplicateOf == nil {
			return models.ErrDuplicateNotLinked
		}
		oldPrimaryID := *duplicate.DuplicateOf
		status := duplicate.Status
		restored := models.StatusOpen
		if duplicate.PreviousStatus != nil {
			restored = *duplicate.PreviousStatus
		}

		if err := s.repo.ClearDuplicate(ctx, tx, duplicate.ID); err != nil {
			return err
		}
		if err := s.repo.DeleteDuplicateNotifiers(ctx, tx, duplicate.ID); err != nil {
			return err
		}
		if err := s.writeDuplicateLogs(ctx, tx, dto.Actor, models.ActionDuplicateUnlinked,
			[]uuid.UUID{duplicate.ID}, oldPrimaryID.String(), "none"); err != nil {
			return err
		}
		if err := s.writeStatusLog(ctx, tx, dto.Actor, duplicate, status, restored); err != nil {
			return err
		}
		result = &models.DuplicateLinkResult{
			RootID:           oldPrimaryID,
			RootTicketNumber: primary.TicketNumber,
			Chain:            []uuid.UUID{duplicate.ID, oldPrimaryID},
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	s.notifyDuplicateBestEffort(ctx, dto.ID, result.RootID, dto.Actor.ID, false)
	return result, nil
}

// lockDuplicateTree блокирует вершины подветки и пересобирает снимок уже под
// блокировкой. Параллельный link может добавить потомка между первым обходом
// и захватом локов; такой потомок тоже попадает под лок, иначе граф (а с ним
// repoint и журнал операций) считался бы по устаревшему снимку.
func (s *TicketService) lockDuplicateTree(ctx context.Context, tx repository.Tx, roots []uuid.UUID) error {
	locked := uniqueUUIDs(roots)
	if len(locked) == 0 {
		return nil
	}
	if err := s.repo.LockTickets(ctx, tx, locked); err != nil {
		return err
	}

	for {
		descendants, err := s.repo.GetDuplicateDescendants(ctx, tx, locked)
		if err != nil {
			return err
		}
		known := make(map[uuid.UUID]struct{}, len(locked))
		for _, id := range locked {
			known[id] = struct{}{}
		}
		fresh := make([]uuid.UUID, 0, len(descendants))
		for _, id := range descendants {
			if _, ok := known[id]; !ok {
				fresh = append(fresh, id)
			}
		}
		if len(fresh) == 0 {
			return nil
		}
		if err := s.repo.LockTickets(ctx, tx, fresh); err != nil {
			return err
		}
		locked = append(locked, fresh...)
	}
}
