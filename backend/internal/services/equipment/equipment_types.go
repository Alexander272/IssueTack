package equipment

import (
	"context"
	"fmt"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
)

// GetTypes возвращает список типов оборудования реалма.
func (s *EquipmentService) GetTypes(ctx context.Context, req *models.GetEquipmentTypesDTO) ([]*models.EquipmentType, error) {
	data, err := s.repo.GetTypes(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("failed to get equipment types. error: %w", err)
	}
	return data, nil
}

// GetTypeByID возвращает тип оборудования по идентификатору.
func (s *EquipmentService) GetTypeByID(ctx context.Context, req *models.GetEquipmentTypeByIdDTO) (*models.EquipmentType, error) {
	data, err := s.repo.GetTypeByID(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("failed to get equipment type by id. error: %w", err)
	}
	return data, nil
}

// CreateType создаёт тип оборудования.
func (s *EquipmentService) CreateType(ctx context.Context, dto *models.EquipmentTypeDTO) error {
	eqType := *dto
	if err := validateQuantityType(&eqType); err != nil {
		return err
	}
	if eqType.Unit == "" {
		eqType.Unit = models.EquipmentUnitPiece
	}
	// Не присланный флаг видимости в лицензионных списках = скрыто (дефолт —
	// в лицензионные списки попадают только явно включённые типы).
	if eqType.ShowInLicenseList == nil {
		hidden := false
		eqType.ShowInLicenseList = &hidden
	}
	if err := s.repo.CreateType(ctx, &eqType); err != nil {
		return fmt.Errorf("failed to create equipment type. error: %w", err)
	}
	return nil
}

// UpdateType обновляет тип оборудования. Режим количественного учёта можно
// включить только до появления единиц и выключить, пока нет ни одной позиции
// этого типа: иначе денормализованный equipment.quantity_tracked разойдётся
// со справочником.
func (s *EquipmentService) UpdateType(ctx context.Context, dto *models.EquipmentTypeDTO) error {
	if dto.ID == nil {
		return models.ErrInvalidInput
	}
	eqType := *dto
	if err := validateQuantityType(&eqType); err != nil {
		return err
	}
	previous, err := s.repo.GetTypeByID(ctx, &models.GetEquipmentTypeByIdDTO{ID: *dto.ID, RealmID: dto.RealmID})
	if err != nil {
		return fmt.Errorf("failed to get equipment type. error: %w", err)
	}
	// Пустое поле единицы измерения в форме правки означает «оставить как было»,
	// а не «сбросить на штуки».
	if eqType.Unit == "" {
		eqType.Unit = previous.Unit
		if eqType.Unit == "" {
			eqType.Unit = models.EquipmentUnitPiece
		}
	}
	// Не присланный флаг видимости в лицензионных списках = не менять.
	if eqType.ShowInLicenseList == nil {
		eqType.ShowInLicenseList = &previous.ShowInLicenseList
	}
	modeChanged := previous.QuantityTracked != eqType.QuantityTracked
	unitChanged := previous.Unit != eqType.Unit
	if modeChanged || unitChanged {
		count, err := s.repo.CountByType(ctx, dto.RealmID, *dto.ID)
		if err != nil {
			return fmt.Errorf("failed to count equipment by type. error: %w", err)
		}
		if count > 0 {
			// Смена единицы у существующих остатков молча изменила бы их смысл:
			// 1.500 м превратилось бы в 1.500 кг без пересчёта.
			if modeChanged {
				return models.ErrEquipmentQuantityModeChange
			}
			return models.ErrEquipmentUnitChange
		}
	}
	if err := s.repo.UpdateType(ctx, &eqType); err != nil {
		return fmt.Errorf("failed to update equipment type. error: %w", err)
	}
	return nil
}

func validateQuantityType(dto *models.EquipmentTypeDTO) error {
	if dto.Unit != "" && !dto.Unit.IsValid() {
		return models.ErrInvalidInput
	}
	if !dto.QuantityTracked {
		return nil
	}
	if dto.Kind != models.EquipmentTypeConsumable && dto.Kind != models.EquipmentTypePeriphery {
		return models.ErrInvalidInput
	}
	return nil
}

// DeleteType удаляет тип оборудования, если к нему не привязано ни одной единицы.
func (s *EquipmentService) DeleteType(ctx context.Context, dto *models.DelEquipmentTypeDTO) error {
	count, err := s.repo.CountByType(ctx, dto.RealmID, dto.ID)
	if err != nil {
		return fmt.Errorf("failed to count equipment by type. error: %w", err)
	}
	if count > 0 {
		return models.ErrEquipmentTypeInUse
	}

	if err := s.repo.DeleteType(ctx, dto); err != nil {
		return fmt.Errorf("failed to delete equipment type. error: %w", err)
	}
	return nil
}
