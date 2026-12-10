package equipment

import (
	"context"
	"fmt"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/google/uuid"
)

// Create создаёт единицу оборудования. Вставка и событие журнала «создано» идут
// одной транзакцией: журнал — часть операции, а не пост-обработка. Для комплекта
// можно сразу передать стартовый состав — он открывается в той же транзакции,
// поэтому «комплект без состава» при частичном сбое не остаётся.
func (s *EquipmentService) Create(ctx context.Context, dto *models.CreateEquipmentDTO) (*models.Equipment, error) {
	eq, err := s.prepareCreate(ctx, dto)
	if err != nil {
		return nil, err
	}

	var data *models.Equipment
	err = s.tm.WithinTransaction(ctx, func(tx repository.Tx) error {
		created, err := s.createInTx(ctx, tx, eq, dto.Components)
		if err != nil {
			return err
		}
		data = created
		return nil
	})
	if err != nil {
		return nil, err
	}
	return data, nil
}

// prepareCreate готовит единицу к вставке: подчищает опциональные поля, выводит
// статус из держателя, проверяет тип, состав и родителя.
//
// Работает с копией DTO: тело запроса принадлежит вызывающему, и сервисные
// правки (нормализованные строки, выведенный статус, сгенерированный номер)
// не должны в него попадать — иначе повторное использование того же DTO вело бы
// себя иначе, чем ожидает вызывающий.
func (s *EquipmentService) prepareCreate(ctx context.Context, dto *models.CreateEquipmentDTO) (*models.EquipmentDTO, error) {
	eq := dto.EquipmentDTO
	normalizeEquipmentDTO(&eq)
	applyEquipmentDateCalculation(&eq)
	deriveHolderStatus(&eq)
	// Ввод в эксплуатацию на месте без личного держателя: дата ввода + место
	// означают размещение, а не склад.
	if eq.Status == models.EquipmentStatusInStock && eq.HolderUserID == nil && (eq.HolderName == nil || *eq.HolderName == "") &&
		eq.CommissionedAt != nil && *eq.CommissionedAt != "" && (eq.SiteID != nil || eq.LocationID != nil) {
		eq.Status = models.EquipmentStatusInUse
	}

	// Расположение — ссылка на справочник площадки: existence и принадлежность
	// проверяет сервис, БД проверяет только существование FK.
	if _, err := s.resolveLocation(ctx, eq.SiteID, eq.LocationID); err != nil {
		return nil, err
	}

	// У комплекта типа нет: присланный игнорируем. Единице тип обязателен —
	// колонка nullable только потому, что одно поле обслуживает оба случая.
	if eq.IsKit {
		eq.TypeID = nil
	} else if eq.TypeID == nil {
		return nil, models.ErrInvalidInput
	}
	// Количественные типы создаются только через CreateQuantity: обычная
	// единица получила бы quantity_tracked=false и обошла бы ключ слития.
	if eq.TypeID != nil {
		typeItem, err := s.repo.GetTypeByID(ctx, &models.GetEquipmentTypeByIdDTO{ID: *eq.TypeID, RealmID: eq.RealmID})
		if err != nil {
			return nil, fmt.Errorf("failed to get equipment type. error: %w", err)
		}
		if typeItem.QuantityTracked {
			return nil, models.ErrEquipmentQuantityMode
		}
	}

	if len(dto.Components) > 0 && !eq.IsKit {
		return nil, models.ErrEquipmentNotKit
	}

	if err := s.ensureParentCanBePart(ctx, &eq); err != nil {
		return nil, err
	}
	if err := s.ensureParentCanHost(ctx, &eq); err != nil {
		return nil, err
	}
	return &eq, nil
}

// createInTx вставляет единицу и пишет событие журнала «создано» в одной
// транзакции. Стартовый состав комплекта открывается тут же — «комплект без
// состава» при частичном сбое не остаётся.
func (s *EquipmentService) createInTx(ctx context.Context, tx repository.Tx, eq *models.EquipmentDTO, components []models.ComponentOpItem) (*models.Equipment, error) {
	if eq.InventoryNumber == nil {
		number, err := s.nextInventoryNumber(ctx, tx, eq.RealmID, inventorySeries(eq.IsKit))
		if err != nil {
			return nil, err
		}
		eq.InventoryNumber = &number
	}

	created, err := s.repo.Create(ctx, tx, eq)
	if err != nil {
		return nil, fmt.Errorf("failed to create equipment. error: %w", err)
	}

	if err := s.repo.CreateEvent(ctx, tx, &models.EquipmentEvent{
		EquipmentID: created.ID, EventType: models.EquipmentEventCreated, OperationID: uuid.New(),
		NewValue: equipmentCreatedJSON(created), UserID: models.ActorID(eq.Actor),
	}); err != nil {
		return nil, err
	}

	if err := s.createCommissioningPlacementIfNeeded(ctx, tx, created, eq.Actor); err != nil {
		return nil, err
	}

	if len(components) == 0 {
		return created, nil
	}
	if err := s.openComponents(ctx, tx, &models.OpenComponentsDTO{
		RealmID: eq.RealmID, KitID: created.ID, Components: components,
		Reason: "Создание комплекта", Actor: eq.Actor,
	}); err != nil {
		return nil, err
	}
	return created, nil
}
