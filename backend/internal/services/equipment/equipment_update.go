package equipment

import (
	"context"
	"errors"
	"fmt"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/google/uuid"
)

// Update обновляет единицу оборудования. Смена родителя проверяется на цикл:
// новый родитель не может быть потомком (или самим) обновляемой единицы.
// Изменение площадки или локации отдельной записью попадает в журнал как
// «перемещено» — иначе перемещение было бы видно только в выдаче/возврате.
func (s *EquipmentService) Update(ctx context.Context, dto *models.EquipmentDTO) (*models.Equipment, error) {
	eq, previous, err := s.prepareUpdate(ctx, dto)
	if err != nil {
		return nil, err
	}

	var data *models.Equipment
	err = s.tm.WithinTransaction(ctx, func(tx repository.Tx) error {
		updated, err := s.updateInTx(ctx, tx, eq, previous)
		if err != nil {
			return err
		}
		data = updated
		return nil
	})
	if err != nil {
		return nil, err
	}
	return data, nil
}

// prepareUpdate готовит единицу к правке и возвращает её состояние до правки:
// оно нужно и для статуса, и чтобы отличить перемещение от обычного сохранения
// формы (она присылает все поля целиком).
//
// Работает с копией DTO — по тем же причинам, что и prepareCreate.
func (s *EquipmentService) prepareUpdate(ctx context.Context, dto *models.EquipmentDTO) (*models.EquipmentDTO, *models.Equipment, error) {
	if dto.ID == nil {
		return nil, nil, models.ErrInvalidInput
	}

	eq := *dto
	normalizeEquipmentDTO(&eq)
	applyEquipmentDateCalculation(&eq)

	// Новое расположение проверяем относительно новой площадки из формы — старая
	// площадка здесь не авторитетна.
	if _, err := s.resolveLocation(ctx, eq.SiteID, eq.LocationID); err != nil {
		return nil, nil, err
	}

	// Состояние до правки читаем раньше держателя-статуса: сохранённый ручной
	// статус важнее присланного из тела.
	previous, err := s.repo.GetByID(ctx, &models.GetEquipmentByIdDTO{ID: *eq.ID, RealmID: eq.RealmID})
	if err != nil {
		return nil, nil, fmt.Errorf("failed to get equipment. error: %w", err)
	}

	// is_kit репозиторий правкой не меняет: флаг ставится только при создании.
	// Поэтому и тип берём от сохранённого состояния, а не из тела — иначе комплект
	// без isKit в запросе получил бы чужой type_id, а обычная единица с
	// isKit=true, наоборот, осталась бы без типа.
	eq.IsKit = previous.IsKit

	// Количественная позиция — не физическая единица: тип менять нельзя (иначе
	// денормализованный quantity_tracked разойдётся со справочником), дер-
	// жателя и номеров у неё нет, а статус управляется остатком. Ключевые поля
	// (название, вендор, модель, место) менять можно, но только если результат
	// не совпадёт с другой позицией — автослитие двух существующих карточек не
	// делается.
	if previous.QuantityTracked {
		if eq.TypeID == nil || *eq.TypeID != *previous.TypeID {
			return nil, nil, models.ErrEquipmentQuantityMode
		}
		normalizeQuantityDTO(&eq)
		eq.HolderUserID, eq.HolderName = nil, nil
		eq.SerialNumber, eq.InventoryNumber = nil, nil
		eq.Status = previous.Status
		conflict, err := s.repo.FindByMergeKey(ctx, nil, eq.RealmID, *eq.ID, mergeKey(&eq))
		if err != nil {
			return nil, nil, err
		}
		if conflict != nil {
			return nil, nil, models.ErrEquipmentQuantityDuplicate
		}
		if err := s.ensureParentCanBePart(ctx, &eq); err != nil {
			return nil, nil, err
		}
		if err := s.ensureParentCanHost(ctx, &eq); err != nil {
			return nil, nil, err
		}
		return &eq, previous, nil
	}

	// Выдачу/возврат статус выводится из держателя (in_stock/in_use), а ручные
	// значения (дефект, списание, ремонт, резерв) правкой не меняются: форма их
	// не присылает, а API не должен позволять переписать статус в обход UI. Так
	// что если сохранённый статус — ручной, берём его, а не присланный.
	eq.Status = previous.Status
	deriveHolderStatus(&eq)
	// Ввод в эксплуатацию на месте без личного держателя: если открытой выдачи
	// ещё нет, дата ввода + место означают размещение. При наличии открытой выдачи
	// (в т.ч. складской после возврата) статус не продвигаем — это защита от
	// повторной комиссии при обычном редактировании.
	if eq.Status == models.EquipmentStatusInStock && eq.HolderUserID == nil && (eq.HolderName == nil || *eq.HolderName == "") &&
		eq.CommissionedAt != nil && *eq.CommissionedAt != "" && (eq.SiteID != nil || eq.LocationID != nil) {
		if _, err := s.repo.GetOpenAssignment(ctx, *eq.ID); errors.Is(err, models.ErrNotFound) {
			eq.Status = models.EquipmentStatusInUse
		} else if err != nil {
			return nil, nil, fmt.Errorf("failed to get open assignment. error: %w", err)
		}
	}

	// У комплекта типа нет — правка формы не должна его ему навязывать.
	if eq.IsKit {
		eq.TypeID = nil
	} else if eq.TypeID == nil {
		return nil, nil, models.ErrInvalidInput
	}

	if err := s.ensureParentCanBePart(ctx, &eq); err != nil {
		return nil, nil, err
	}
	if err := s.ensureParentCanHost(ctx, &eq); err != nil {
		return nil, nil, err
	}

	if eq.ParentID != nil {
		if *eq.ParentID == *eq.ID {
			return nil, nil, models.ErrEquipmentCycle
		}
		ancestors, err := s.repo.GetAncestors(ctx, eq.RealmID, *eq.ParentID)
		if err != nil {
			return nil, nil, fmt.Errorf("failed to get equipment ancestors. error: %w", err)
		}
		for _, ancestor := range ancestors {
			if ancestor == *eq.ID {
				return nil, nil, models.ErrEquipmentCycle
			}
		}
	}

	return &eq, previous, nil
}

// updateInTx сохраняет единицу и пишет событие журнала «перемещено», если
// изменилось место (площадка/локация). Перемещение отдельной записью — иначе оно
// было бы видно только в выдаче/возврате.
func (s *EquipmentService) updateInTx(ctx context.Context, tx repository.Tx, eq *models.EquipmentDTO, previous *models.Equipment) (*models.Equipment, error) {
	// Количественной позиции не нужен инвентарный номер: она не физическая
	// единица и не выдаётся: правка полей не должна генерировать номер заново.
	if eq.InventoryNumber == nil && !previous.QuantityTracked {
		// Серию берём из состояния до правки: `is_kit` репозиторий не
		// перезаписывает, то есть комплект комплектом и остаётся, а форма
		// могла не прислать флаг.
		number, err := s.nextInventoryNumber(ctx, tx, eq.RealmID, inventorySeries(previous.IsKit))
		if err != nil {
			return nil, err
		}
		eq.InventoryNumber = &number
	}

	updated, err := s.repo.Update(ctx, tx, eq)
	if err != nil {
		return nil, fmt.Errorf("failed to update equipment. error: %w", err)
	}

	if !previous.QuantityTracked {
		if err := s.createCommissioningPlacementIfNeeded(ctx, tx, updated, eq.Actor); err != nil {
			return nil, err
		}
	}

	if !equipmentRelocated(previous, updated) {
		return updated, nil
	}
	if err := s.repo.CreateEvent(ctx, tx, &models.EquipmentEvent{
		EquipmentID: updated.ID, EventType: models.EquipmentEventMoved, OperationID: uuid.New(),
		OldValue: relocationJSON(previous),
		NewValue: relocationJSON(updated),
		UserID:   models.ActorID(eq.Actor),
	}); err != nil {
		return nil, err
	}
	return updated, nil
}
