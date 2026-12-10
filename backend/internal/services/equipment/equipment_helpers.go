package equipment

import (
	"context"
	"fmt"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/google/uuid"
)

// normalizeEquipmentDTO подчищает опциональные строки: пустые -> NULL (иначе
// partial unique-индексы и CHECK работали бы с ”) и specs без значения -> {}.
func normalizeEquipmentDTO(dto *models.EquipmentDTO) {
	emptyToNil := func(v *string) *string {
		if v != nil && *v == "" {
			return nil
		}
		return v
	}
	dto.SerialNumber = emptyToNil(dto.SerialNumber)
	dto.InventoryNumber = emptyToNil(dto.InventoryNumber)
	dto.HolderName = emptyToNil(dto.HolderName)
}

// inventorySeries выбирает серию автоинвентарного номера: комплект нумеруется
// отдельно от единиц (с префиксом «KIT-»), чтобы значения двух серий не путались.
func inventorySeries(isKit bool) models.EquipmentInventorySeries {
	if isKit {
		return models.InventorySeriesKit
	}
	return models.InventorySeriesUnit
}

// nextInventoryNumber выдаёт свободный инвентарный номер серии в реалме. Счётчик
// монотонный, но ручной ввод (или перенос из старой системы) мог занять будущее
// значение, поэтому кандидат проверяется на занятость и счётчик листается дальше.
// Проверка — обычный SELECT, а не попытка вставки: упавший statement абортит
// транзакцию, и повторить в ней вставку уже нельзя. Лимит попыток — предохранитель
// от зацикливания, на практике не достигается.
func (s *EquipmentService) nextInventoryNumber(ctx context.Context, tx repository.Tx, realmID uuid.UUID, series models.EquipmentInventorySeries) (string, error) {
	const maxAttempts = 50

	for i := 0; i < maxAttempts; i++ {
		seq, err := s.repo.NextInventoryNumber(ctx, tx, realmID, series)
		if err != nil {
			return "", fmt.Errorf("failed to get inventory number counter. error: %w", err)
		}
		number := models.InventoryNumber(series, seq)
		taken, err := s.repo.InventoryNumberExists(ctx, tx, realmID, number)
		if err != nil {
			return "", fmt.Errorf("failed to check inventory number. error: %w", err)
		}
		if !taken {
			return number, nil
		}
	}
	return "", fmt.Errorf("failed to generate inventory number for realm %s: no free value in %d attempts", realmID, maxAttempts)
}

// applyEquipmentDateCalculation вычисляет warranty_until/service_life_until из
// длительности (значение + единица: years/months). Гарантия отсчитывается от даты
// покупки, срок эксплуатации — от ввода в эксплуатацию, а если его нет — от даты
// покупки. При нулевой длительности присланная дата сохраняется как есть
// (legacy/ручной ввод/очистка).
func applyEquipmentDateCalculation(dto *models.EquipmentDTO) {
	normalizeDuration := func(value int, unit string) (int, string) {
		if value < 0 {
			value = 0
		}
		if unit != "months" {
			unit = "years"
		}
		return value, unit
	}
	calc := func(value int, unit string, base *string) *string {
		if value <= 0 {
			return nil
		}
		if base == nil || *base == "" {
			return nil
		}
		t, err := time.Parse("2006-01-02", *base)
		if err != nil {
			return nil
		}
		years, months := 0, 0
		if unit == "months" {
			months = value
		} else {
			years = value
		}
		until := t.AddDate(years, months, 0).Format("2006-01-02")
		return &until
	}

	dto.WarrantyDurationValue, dto.WarrantyDurationUnit = normalizeDuration(dto.WarrantyDurationValue, dto.WarrantyDurationUnit)
	if dto.WarrantyDurationValue > 0 {
		dto.WarrantyUntil = calc(dto.WarrantyDurationValue, dto.WarrantyDurationUnit, dto.PurchaseDate)
	} else if dto.WarrantyUntil != nil && *dto.WarrantyUntil == "" {
		dto.WarrantyUntil = nil
	}

	dto.ServiceLifeDurationValue, dto.ServiceLifeDurationUnit = normalizeDuration(dto.ServiceLifeDurationValue, dto.ServiceLifeDurationUnit)
	serviceBase := dto.CommissionedAt
	if serviceBase == nil || *serviceBase == "" {
		serviceBase = dto.PurchaseDate
	}
	if dto.ServiceLifeDurationValue > 0 {
		dto.ServiceLifeUntil = calc(dto.ServiceLifeDurationValue, dto.ServiceLifeDurationUnit, serviceBase)
	} else if dto.ServiceLifeUntil != nil && *dto.ServiceLifeUntil == "" {
		dto.ServiceLifeUntil = nil
	}
}

// deriveHolderStatus выводит пару «на складе»/«в эксплуатации» из держателя и
// вызывается после normalizeEquipmentDTO (пустой holderName должен стать nil).
//
// Эти два статуса — следствие выдачи/размещения: Assign/Unassign проставляют их
// вместе с держателем (SetHolderAndStatus). Форма присылает статус и держателя
// независимо, и без вывода получалась единица «в эксплуатации» без держателя/места.
//
// in_use без персонального держателя, но с площадкой/локацией — допустимое
// состояние «размещено/введено в эксплуатацию на месте» (сервер, коммутатор и т.п.).
// in_stock с площадкой/локацией остаётся складом на площадке.
//
// Остальные статусы (ремонт, дефект, резерв, списание) задаются отдельными
// операциями и от держателя не зависят.
func deriveHolderStatus(dto *models.EquipmentDTO) {
	if dto.Status != models.EquipmentStatusInStock && dto.Status != models.EquipmentStatusInUse {
		return
	}
	if dto.HolderUserID != nil || (dto.HolderName != nil && *dto.HolderName != "") {
		dto.Status = models.EquipmentStatusInUse
		return
	}
	if dto.Status == models.EquipmentStatusInUse && (dto.SiteID != nil || dto.LocationID != nil) {
		return
	}
	dto.Status = models.EquipmentStatusInStock
}

// collectSubtree собирает единицу и весь её состав: физических потомков
// (parent_id) и, для комплектов, текущих логических участников (kit_compositions).
func (s *EquipmentService) collectSubtree(ctx context.Context, realmID, rootID uuid.UUID) ([]*models.Equipment, error) {
	seen := map[uuid.UUID]bool{}
	result := []*models.Equipment{}
	queue := []uuid.UUID{rootID}

	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		if seen[id] {
			continue
		}
		seen[id] = true

		item, err := s.repo.GetByID(ctx, &models.GetEquipmentByIdDTO{ID: id, RealmID: realmID})
		if err != nil {
			return nil, err
		}
		result = append(result, item)

		children, err := s.repo.GetChildren(ctx, realmID, id)
		if err != nil {
			return nil, err
		}
		for _, c := range children {
			queue = append(queue, c.ID)
		}
		if item.IsKit {
			members, err := s.repo.GetOpenComposition(ctx, id)
			if err != nil {
				return nil, err
			}
			for _, m := range members {
				queue = append(queue, m.ID)
			}
		}
	}
	return result, nil
}
