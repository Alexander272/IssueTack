package equipment

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/goccy/go-json"
	"github.com/google/uuid"
)

// GetAssignmentHistory возвращает историю выдач единицы.
func (s *EquipmentService) GetAssignmentHistory(ctx context.Context, realmID, equipmentID uuid.UUID) ([]*models.EquipmentAssignment, error) {
	data, err := s.repo.GetAssignmentHistory(ctx, realmID, equipmentID)
	if err != nil {
		return nil, fmt.Errorf("failed to get assignment history. error: %w", err)
	}
	return data, nil
}

// GetEvents возвращает журнал событий единицы.
func (s *EquipmentService) GetEvents(ctx context.Context, realmID, equipmentID uuid.UUID, limit, offset int) ([]*models.EquipmentEvent, error) {
	data, err := s.repo.GetEvents(ctx, realmID, equipmentID, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("failed to get equipment events. error: %w", err)
	}
	return data, nil
}

// sameHolder сравнивает только держателя: место — реквизит единицы, поэтому его
// смена (место, например, исправляют вместе с выдачей) не делает выдачу «чужой».
// Строка-склад держателя не имеет, и её владельцем считается никто — конфликт
// считает conflictsWith, а не эта функция.
func sameHolder(open *models.EquipmentAssignment, dto *models.AssignEquipmentDTO) bool {
	if open == nil {
		return false
	}
	return models.SamePtr(open.UserID, dto.UserID) && models.SamePtr(open.HolderName, dto.HolderName)
}

// conflictsWith сообщает, что единица закреплена за другим держателем: только чужая
// выдача блокирует новую. Открытая строка без держателя (склад) конфликтом не
// является — после возврата такая строка остаётся, и без этой оговорки повторная
// выдача требовала бы force.
func conflictsWith(open *models.EquipmentAssignment, dto *models.AssignEquipmentDTO) bool {
	if open == nil || (open.UserID == nil && !hasText(open.HolderName)) {
		return false
	}
	return !sameHolder(open, dto)
}

// hasHolder сообщает, что в теле выдачи указан держатель — сотрудник или имя.
func hasHolder(dto *models.AssignEquipmentDTO) bool {
	return dto.UserID != nil || hasText(dto.HolderName)
}

// hasText отличает «поле не заполнено» от «поле пустое»: клиент шлёт nil, но
// свободный ввод может прийти пустой строкой или пробелами.
func hasText(s *string) bool {
	return s != nil && strings.TrimSpace(*s) != ""
}

// placeAbsent сообщает, что место не указано: и площадка, и локация пусты. Для
// выдачи это значит «единица не переезжает», для возврата — «ставь дом» (не
// «стереть место»): пустое поле означает отказ от изменения, а не сброс.
func placeAbsent(siteID, locationID *uuid.UUID) bool {
	return siteID == nil && locationID == nil
}

// assignmentJSON сериализует держателя/локацию для old/new_value события. Кроме
// идентификаторов хранятся подписи (ФИО держателя, название площадки): лента истории
// не тянет справочники реалма, а снимок переживает удаление пользователя/площадки
// (FK объявлены ON DELETE SET NULL) и переименование.
func assignmentJSON(dto *models.AssignEquipmentDTO, holderFullName, siteName, locationName string) []byte {
	data, err := json.Marshal(map[string]any{
		"userId":     dto.UserID,
		"userName":   holderFullName,
		"holderName": dto.HolderName,
		"siteId":     dto.SiteID,
		"siteName":   siteName,
		// Ключ прежний — лента истории читает его как подпись. Раньше тут был
		// свободный текст, теперь — название справочника.
		"location": locationName,
	})
	if err != nil {
		return nil
	}
	return data
}

// statusJSON сериализует статус для old/new_value события.
func statusJSON(status models.EquipmentStatus) []byte {
	data, err := json.Marshal(map[string]any{"status": status})
	if err != nil {
		return nil
	}
	return data
}

// defectJSON сериализует дефект для new_value события: описание неисправности и
// дату обнаружения. Лента истории читает их оттуда — дефект это факт с данными,
// а не только смена статуса, поэтому отдельное событие, а не status_changed.
// Дата — только день (YYYY-MM-DD), без времени: момент обнаружения никто не
// фиксирует, а «12 октября» читается и в UI, и в SQL-выборках по jsonb.
func defectJSON(description string, foundAt time.Time) []byte {
	data, err := json.Marshal(map[string]any{
		"description": description,
		"foundAt":     foundAt.UTC().Format("2006-01-02"),
	})
	if err != nil {
		return nil
	}
	return data
}

// relocationJSON сериализует место единицы для события «перемещено». В снимке и
// идентификатор, и название площадки: журнал иммутабелен, а площадку могут
// переименовать или удалить — подпись должна это пережить.
func relocationJSON(eq *models.Equipment) []byte {
	data, err := json.Marshal(map[string]any{
		"siteId":   eq.SiteID,
		"siteName": eq.SiteName,
		"location": eq.LocationName,
	})
	if err != nil {
		return nil
	}
	return data
}

// equipmentCreatedJSON сериализует снимок единицы для события «создано»: в
// истории достаточно опознавательных полей (карточка поступления на склад).
func equipmentCreatedJSON(eq *models.Equipment) []byte {
	data, err := json.Marshal(map[string]any{
		"name":            eq.Name,
		"serialNumber":    eq.SerialNumber,
		"inventoryNumber": eq.InventoryNumber,
	})
	if err != nil {
		return nil
	}
	return data
}

// equipmentRelocated сообщает, сменились ли площадка или локация единицы: только
// такие правки попадают в журнал как перемещение. Форма редактирования присылает
// все поля целиком, поэтому сравнивать нужно со состоянием до правки.
func equipmentRelocated(previous, updated *models.Equipment) bool {
	return !models.SamePtr(previous.SiteID, updated.SiteID) || !models.SamePtr(previous.LocationID, updated.LocationID)
}
