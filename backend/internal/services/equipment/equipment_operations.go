package equipment

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/google/uuid"
)

// createCommissioningPlacementIfNeeded создаёт начальное размещение для
// оборудования, введённого в эксплуатацию без личного держателя: дата ввода и
// место уже заданы, значит единица размещена на площадке. Запись выдачи
// фиксирует факт ввода в эксплуатацию и даёт историю/возврат через обычный flow.
// Если открытая выдача уже есть или условий нет — ничего не делает.
//
// Возвращает (размещено, дата размещения). Дата — commissionedAt как
// date-only в UTC (полночь): тот же момент пишется в assigned_at строки
// размещения, и от него же считается первый запуск install-цепочки.
// Будущая дата размещения не создаёт (как и раньше: форма не обязана
// отсекать, но молчаливое размещение в будущем было бы неверно).
// recommission=true (единица до правки не была размещена: снята с площадки
// и введена снова) разрешает переразмещение поверх открытой строки без
// держателя: прежняя строка закрывается, создаётся новая — повторная
// установка, в том числе от той же даты ввода.
// Открытую строку С держателем recommission не трогает.
func (s *EquipmentService) createCommissioningPlacementIfNeeded(ctx context.Context, tx repository.Tx, eq *models.Equipment, actor *models.Actor, recommission bool) (bool, time.Time, error) {
	zero := time.Time{}
	if eq == nil || eq.QuantityTracked || eq.CommissionedAt == nil || *eq.CommissionedAt == "" {
		return false, zero, nil
	}
	if eq.HolderUserID != nil || (eq.HolderName != nil && *eq.HolderName != "") {
		return false, zero, nil
	}
	if placeAbsent(eq.SiteID, eq.LocationID) {
		return false, zero, nil
	}
	if eq.Status == models.EquipmentStatusWrittenOff || eq.Status == models.EquipmentStatusRepair ||
		eq.Status == models.EquipmentStatusDefective || eq.Status == models.EquipmentStatusReserved {
		return false, zero, nil
	}

	assignedAt, err := time.Parse("2006-01-02", *eq.CommissionedAt)
	if err != nil {
		return false, zero, nil
	}
	if assignedAt.After(time.Now()) {
		return false, zero, nil
	}

	open, err := s.repo.GetOpenAssignment(ctx, eq.ID)
	if err != nil && !errors.Is(err, models.ErrNotFound) {
		return false, zero, fmt.Errorf("failed to get open assignment. error: %w", err)
	}
	if err == nil && open != nil {
		hasHolder := open.UserID != nil || (open.HolderName != nil && *open.HolderName != "")
		if !recommission || hasHolder {
			return false, zero, nil
		}
		if err := s.repo.CloseAssignment(ctx, tx, open.ID, time.Now(), ""); err != nil {
			return false, zero, fmt.Errorf("failed to close previous placement. error: %w", err)
		}
	}

	locationName, err := s.resolveLocation(ctx, eq.SiteID, eq.LocationID)
	if err != nil {
		return false, zero, err
	}
	_, siteName, err := s.resolveAssignmentLabels(ctx, nil, eq.SiteID)
	if err != nil {
		return false, zero, err
	}

	assignment := &models.EquipmentAssignment{
		ID:          uuid.New(),
		EquipmentID: eq.ID,
		SiteID:      eq.SiteID,
		LocationID:  eq.LocationID,
		AssignedAt:  assignedAt,
		AssignedBy:  models.ActorID(actor),
		Comment:     "Ввод в эксплуатацию",
	}
	if err := s.repo.CreateAssignment(ctx, tx, assignment); err != nil {
		return false, zero, fmt.Errorf("failed to create commissioning assignment. error: %w", err)
	}
	if err := s.repo.SetHolderAndStatus(ctx, tx, &models.EquipmentHolderDTO{
		ID: eq.ID, SiteID: eq.SiteID, LocationID: eq.LocationID, Status: models.EquipmentStatusInUse,
	}); err != nil {
		return false, zero, fmt.Errorf("failed to set commissioning holder. error: %w", err)
	}
	if err := s.repo.CreateEvent(ctx, tx, &models.EquipmentEvent{
		EquipmentID:  eq.ID,
		EventType:    models.EquipmentEventAssigned,
		OperationID:  uuid.New(),
		NewValue:     assignmentJSON(&models.AssignEquipmentDTO{SiteID: eq.SiteID, LocationID: eq.LocationID}, "", siteName, locationName),
		UserID:       models.ActorID(actor),
		Comment:      "Ввод в эксплуатацию",
		AssignmentID: &assignment.ID,
	}); err != nil {
		return false, zero, fmt.Errorf("failed to create commissioning event. error: %w", err)
	}
	return true, assignedAt, nil
}

// ChangeStatus меняет статус единицы. Списанную единицу менять нельзя.
// Пара in_stock/in_use не выставляется вручную: она следует из выдачи/возврата/
// размещения. Для списания есть WriteOff, для дефекта — AddDefect.
func (s *EquipmentService) ChangeStatus(ctx context.Context, dto *models.ChangeStatusDTO) (*models.Equipment, error) {
	root, err := s.repo.GetByID(ctx, &models.GetEquipmentByIdDTO{ID: dto.ID, RealmID: dto.RealmID})
	if err != nil {
		return nil, fmt.Errorf("failed to get equipment. error: %w", err)
	}
	if err := ensureNotQuantity(root); err != nil {
		return nil, err
	}
	if root.Status == models.EquipmentStatusWrittenOff {
		return nil, models.ErrEquipmentWrittenOff
	}
	if dto.Status == models.EquipmentStatusInStock || dto.Status == models.EquipmentStatusInUse {
		return nil, models.ErrInvalidInput
	}

	err = s.tm.WithinTransaction(ctx, func(tx repository.Tx) error {
		if err := s.repo.SetStatus(ctx, tx, dto.RealmID, dto.ID, dto.Status); err != nil {
			return fmt.Errorf("failed to set status. error: %w", err)
		}
		eventType := models.EquipmentEventStatusChanged
		if dto.Status == models.EquipmentStatusWrittenOff {
			eventType = models.EquipmentEventWrittenOff
		}
		if dto.Status == models.EquipmentStatusRepair {
			eventType = models.EquipmentEventRepaired
		}
		return s.repo.CreateEvent(ctx, tx, &models.EquipmentEvent{
			EquipmentID: dto.ID, EventType: eventType, OperationID: uuid.New(),
			OldValue: statusJSON(root.Status), NewValue: statusJSON(dto.Status),
			UserID: models.ActorID(dto.Actor), Comment: dto.Comment,
		})
	})
	if err != nil {
		return nil, err
	}
	if dto.Status == models.EquipmentStatusWrittenOff {
		// Списание — смерть единицы: install-цепочки не должны доживать до
		// reconcile (предикат после коммита вернёт false по статусу).
		s.cancelPeriodicOnRemoval(ctx, dto.ID, dto.RealmID, false)
	}
	return s.repo.GetByID(ctx, &models.GetEquipmentByIdDTO{ID: dto.ID, RealmID: dto.RealmID})
}

// AddDefect фиксирует дефект единицы: переводит её в «дефектное» и пишет в журнал
// событие с описанием неисправности и датой обнаружения. Доступно только для
// активных единиц (на складе или в эксплуатации) и не для комплектов: у
// комплекта нет собственного состояния — дефект заводят на конкретной единице.
// Списание — отдельное действие (WriteOff), поэтому повторный дефект невозможен.
func (s *EquipmentService) AddDefect(ctx context.Context, dto *models.AddDefectDTO) (*models.Equipment, error) {
	root, err := s.repo.GetByID(ctx, &models.GetEquipmentByIdDTO{ID: dto.ID, RealmID: dto.RealmID})
	if err != nil {
		return nil, fmt.Errorf("failed to get equipment. error: %w", err)
	}
	if err := ensureNotQuantity(root); err != nil {
		return nil, err
	}

	if root.IsKit {
		return nil, models.ErrEquipmentDefectNotAllowed
	}
	if root.Status != models.EquipmentStatusInStock && root.Status != models.EquipmentStatusInUse {
		// Уже дефектная, списанная, в ремонте или в резерве — дефект не заводят
		// повторно: сначала должна быть смена статуса (её пока нет, это будущий
		// функционал). Так гарантированно одна запись «что сломалось и когда».
		return nil, models.ErrEquipmentDefectNotAllowed
	}

	// Дефект хранит только дату обнаружения: время никто не фиксирует с точностью
	// до минуты, и «когда обнаружили» — это день, а не момент. Приводим к началу
	// суток UTC, чтобы снимок не нёс случайные часы с клиента. Сравнение «в
	// будущем» — тоже по дню: сегодняшняя дата с любым временем допустима.
	today := time.Now().UTC().Truncate(24 * time.Hour)
	foundAt := today
	if dto.FoundAt != nil {
		foundAt = dto.FoundAt.UTC().Truncate(24 * time.Hour)
		if foundAt.After(today) {
			return nil, models.ErrEquipmentDefectDateInFuture
		}
	}

	err = s.tm.WithinTransaction(ctx, func(tx repository.Tx) error {
		if err := s.repo.SetStatus(ctx, tx, dto.RealmID, dto.ID, models.EquipmentStatusDefective); err != nil {
			return fmt.Errorf("failed to set status. error: %w", err)
		}
		return s.repo.CreateEvent(ctx, tx, &models.EquipmentEvent{
			EquipmentID: dto.ID, EventType: models.EquipmentEventDefective, OperationID: uuid.New(),
			OldValue: statusJSON(root.Status), NewValue: defectJSON(dto.Description, foundAt),
			UserID: models.ActorID(dto.Actor),
		})
	})
	if err != nil {
		return nil, err
	}
	return s.repo.GetByID(ctx, &models.GetEquipmentByIdDTO{ID: dto.ID, RealmID: dto.RealmID})
}

// WriteOff списывает единицу. Списывать можно только дефектную единицу, и только
// начальнику области (realm supervisor): списание необратимо, поэтому это не
// рядовая операция. Статус становится «списано» — единица уходит из общего списка
// в архив (см. EquipmentFilter.IncludeWrittenOff).
func (s *EquipmentService) WriteOff(ctx context.Context, dto *models.WriteOffEquipmentDTO) (*models.Equipment, error) {
	root, err := s.repo.GetByID(ctx, &models.GetEquipmentByIdDTO{ID: dto.ID, RealmID: dto.RealmID})
	if err != nil {
		return nil, fmt.Errorf("failed to get equipment. error: %w", err)
	}
	if err := ensureNotQuantity(root); err != nil {
		return nil, err
	}
	if root.Status != models.EquipmentStatusDefective {
		return nil, models.ErrEquipmentWriteOffNotDefective
	}

	if err := s.ensureWriteOffAllowed(ctx, dto); err != nil {
		return nil, err
	}

	err = s.tm.WithinTransaction(ctx, func(tx repository.Tx) error {
		if err := s.repo.SetStatus(ctx, tx, dto.RealmID, dto.ID, models.EquipmentStatusWrittenOff); err != nil {
			return fmt.Errorf("failed to set status. error: %w", err)
		}
		return s.repo.CreateEvent(ctx, tx, &models.EquipmentEvent{
			EquipmentID: dto.ID, EventType: models.EquipmentEventWrittenOff, OperationID: uuid.New(),
			OldValue: statusJSON(root.Status), NewValue: statusJSON(models.EquipmentStatusWrittenOff),
			UserID: models.ActorID(dto.Actor), Comment: dto.Comment,
		})
	})
	if err != nil {
		return nil, err
	}
	s.cancelPeriodicOnRemoval(ctx, dto.ID, dto.RealmID, false)
	return s.repo.GetByID(ctx, &models.GetEquipmentByIdDTO{ID: dto.ID, RealmID: dto.RealmID})
}

// ensureWriteOffAllowed проверяет, что списывает начальник области. Проверка идёт
// до транзакции: это отказ по правам, а не по состоянию данных. Актор без записан
// на проверку не идёт — без него списать нельзя (анонимных операций нет).
func (s *EquipmentService) ensureWriteOffAllowed(ctx context.Context, dto *models.WriteOffEquipmentDTO) error {
	if dto.Actor == nil || dto.Actor.ID == uuid.Nil || s.access == nil {
		return models.ErrEquipmentWriteOffForbidden
	}
	supervisor, err := s.access.IsRealmSupervisor(ctx, dto.Actor.ID, dto.RealmID.String())
	if err != nil {
		return fmt.Errorf("policy check failed: %w", err)
	}
	if !supervisor {
		return models.ErrEquipmentWriteOffForbidden
	}
	return nil
}
