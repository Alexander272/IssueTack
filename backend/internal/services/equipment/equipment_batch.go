package equipment

import (
	"context"
	"fmt"
	"strings"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
)

// Ограничение пакетного создания: серийники сканируют пачками с закупки, а не
// тысячами (для массовых загрузок есть импорт файлов).
const equipmentBatchMaxUnits = 200

// CreateBatch создаёт несколько одинаковых единиц одним проходом: общие поля
// формы плюс серийные номера (сканер добавляет каждый своим Enter) — так
// заводят закупленную пачку системников, отличающихся только серийником.
// Каждая единица создаётся обычным Create в своей транзакции: отказ одной
// (например, серийник уже занят) не отменяет остальные, а возвращается в
// Failed с причиной по серийнику.
func (s *EquipmentService) CreateBatch(ctx context.Context, dto *models.EquipmentBatchCreateDTO) (*models.EquipmentBatchCreateResult, error) {
	if dto.Actor == nil {
		return nil, models.ErrPermissionDenied
	}

	serials := make([]string, 0, len(dto.Serials))
	for _, serial := range dto.Serials {
		if trimmed := strings.TrimSpace(serial); trimmed != "" {
			serials = append(serials, trimmed)
		}
	}
	countMode := len(serials) == 0
	total := len(serials)
	if countMode {
		total = dto.Count
	}
	if total <= 0 {
		return nil, fmt.Errorf("%w: не указаны серийные номера и количество", models.ErrInvalidInput)
	}
	if total > equipmentBatchMaxUnits {
		return nil, fmt.Errorf("%w: за один раз можно создать не более %d единиц", models.ErrInvalidInput, equipmentBatchMaxUnits)
	}

	// Количественная позиция — не единица учёта: пачка одинаковых штук там
	// создаётся количеством (CreateQuantity), а не N карточками.
	if dto.TypeID != nil && *dto.TypeID != uuid.Nil && s.repo != nil {
		equipmentType, err := s.repo.GetTypeByID(ctx, &models.GetEquipmentTypeByIdDTO{ID: *dto.TypeID, RealmID: dto.RealmID})
		if err != nil {
			return nil, fmt.Errorf("failed to get equipment type. error: %w", err)
		}
		if equipmentType.QuantityTracked {
			return nil, fmt.Errorf("%w: пакетное создание недоступно для количественных позиций — укажите количество", models.ErrInvalidInput)
		}
	}

	result := &models.EquipmentBatchCreateResult{
		Created: []*models.Equipment{},
		Failed:  []*models.EquipmentBatchFailure{},
	}
	seen := map[string]bool{}
	for i := 0; i < total; i++ {
		serial := ""
		if !countMode {
			serial = serials[i]
			if seen[serial] {
				result.Failed = append(result.Failed, &models.EquipmentBatchFailure{
					Index: i, Serial: serial, Error: "дублирующийся серийный номер в списке",
				})
				continue
			}
			seen[serial] = true
		}

		sub := dto.CreateEquipmentDTO
		if countMode {
			sub.SerialNumber = nil
		} else {
			serialCopy := serial
			sub.SerialNumber = &serialCopy
		}
		// Инвентарные номера пакету присваивает сервер по порядку создания.
		sub.InventoryNumber = nil

		created, err := s.Create(ctx, &sub)
		if err != nil {
			result.Failed = append(result.Failed, &models.EquipmentBatchFailure{
				Index: i, Serial: serial, Error: importErrorMessage(err),
			})
			continue
		}
		result.Created = append(result.Created, created)
	}
	return result, nil
}
