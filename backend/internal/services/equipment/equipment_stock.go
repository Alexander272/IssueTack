package equipment

import (
	"context"
	"fmt"
	"strings"
	"unicode"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/goccy/go-json"
	"github.com/google/uuid"
)

// QuantityMode — режим импорта количественных позиций. Приход складывает
// количество с текущим, «установить остаток» перезаписывает его (инвентаризация).
type QuantityMode string

const (
	QuantityModeIncome QuantityMode = "income"
	QuantityModeSet    QuantityMode = "set"
)

// mergeKeySeparator — CHR(31) из сгенерированной колонки БД. Обычный '|'
// в наименовании давал бы коллизию «a|b + c» против «a + b|c».
const mergeKeySeparator = "\x1f"

// stockImportReason — причина по умолчанию для установки остатка импортом.
// Движение пишется как adjustment, а не write_off, чтобы отчёты по списаниям
// не смешивались с инвентаризацией.
const stockImportReason = "Установлен остаток при импорте"

// CreateQuantity создаёт количественную позицию или добавляет количество к
// уже существующей. Реквизиты существующей карточки при слитии не меняются —
// это явно отражается в ответе merged=true.
func (s *EquipmentService) CreateQuantity(ctx context.Context, dto *models.CreateQuantityEquipmentDTO) (*models.QuantityCreateResult, error) {
	return s.ApplyQuantity(ctx, dto.ToEquipmentDTO(), dto.Quantity, QuantityModeIncome)
}

// ApplyQuantity — общий путь создания/слития для формы и импорта.
func (s *EquipmentService) ApplyQuantity(ctx context.Context, dto *models.EquipmentDTO, rawQuantity string, mode QuantityMode) (*models.QuantityCreateResult, error) {
	if mode != QuantityModeIncome && mode != QuantityModeSet {
		return nil, models.ErrInvalidInput
	}
	quantity, err := parseQuantity(rawQuantity, mode == QuantityModeSet)
	if err != nil {
		return nil, err
	}

	eq := *dto
	normalizeQuantityDTO(&eq)
	applyEquipmentDateCalculation(&eq)
	// Количественная позиция — не физическая единица: у неё нет держателя,
	// серийного/инвентарного номера и физического родителя.
	eq.SerialNumber = nil
	eq.InventoryNumber = nil
	eq.HolderUserID = nil
	eq.HolderName = nil
	eq.ParentID = nil
	eq.IsKit = false
	eq.Status = models.EquipmentStatusInStock
	if quantity == 0 {
		eq.Status = models.EquipmentStatusOutOfStock
	}
	if eq.TypeID == nil {
		return nil, models.ErrInvalidInput
	}
	if _, err := s.resolveLocation(ctx, eq.SiteID, eq.LocationID); err != nil {
		return nil, err
	}

	typeItem, err := s.repo.GetTypeByID(ctx, &models.GetEquipmentTypeByIdDTO{ID: *eq.TypeID, RealmID: eq.RealmID})
	if err != nil {
		return nil, fmt.Errorf("failed to get equipment type. error: %w", err)
	}
	if !typeItem.QuantityTracked {
		return nil, models.ErrEquipmentQuantityMode
	}

	var result *models.QuantityCreateResult
	err = s.tm.WithinTransaction(ctx, func(tx repository.Tx) error {
		// Сериализуем операции с одной позицией по ключу, в том числе первое
		// создание: ON CONFLICT сам блокирует ROW, но не гарантирует, что вторая
		// транзакция увидит свежий остаток до начала своей вставки.
		if err := s.repo.LockQuantityKey(ctx, tx, mergeKey(&eq)); err != nil {
			return err
		}
		// В режиме «установить остаток» журнал отражает не «приход на сумму»,
		// а разницу между новым и прежним остатком: повтор инвентаризации с тем
		// же значением не должен дублировать движение.
		var previous *models.Equipment
		if mode == QuantityModeSet {
			found, err := s.repo.FindByMergeKey(ctx, tx, eq.RealmID, uuid.Nil, mergeKey(&eq))
			if err != nil {
				return err
			}
			if found != nil {
				previous, err = s.repo.LockQuantity(ctx, tx, eq.RealmID, *found)
				if err != nil {
					return err
				}
			}
		}

		item, inserted, err := s.repo.UpsertQuantity(ctx, tx, &eq, quantity, mode == QuantityModeSet)
		if err != nil {
			return err
		}
		actor := models.ActorID(eq.Actor)
		if inserted {
			if err := s.repo.CreateEvent(ctx, tx, &models.EquipmentEvent{
				EquipmentID: item.ID, EventType: models.EquipmentEventCreated, OperationID: uuid.New(),
				NewValue: equipmentCreatedJSON(item), UserID: actor,
			}); err != nil {
				return err
			}
		}

		movementQuantity := quantity
		quantityBefore := int64(0)
		if previous != nil {
			quantityBefore = previous.QuantityMilli
			delta := quantity - quantityBefore
			switch {
			case delta > 0:
				movementQuantity = delta
			case delta < 0:
				movementQuantity = -delta
			default:
				movementQuantity = 0
			}
		}
		movementType := models.EquipmentMovementIncome
		reason := strings.TrimSpace(importNote(&eq))
		if mode == QuantityModeSet {
			// Инвентаризация — не обычный приход/списание: у неё отдельный тип
			// движения, иначе отчёты по расходу будут засорены импортом.
			movementType = models.EquipmentMovementAdjustment
			if reason == "" {
				reason = stockImportReason
			}
		}
		if movementQuantity > 0 {
			if err := s.writeStockMovement(ctx, tx, item, movementType, movementQuantity, reason, actor); err != nil {
				return err
			}
		}
		result = &models.QuantityCreateResult{Equipment: item, Merged: !inserted}
		if mode == QuantityModeSet {
			result.QuantityBefore = models.FormatQuantity(quantityBefore)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// AddQuantity — приход на существующую позицию. Причина необязательна.
func (s *EquipmentService) AddQuantity(ctx context.Context, dto *models.AddQuantityDTO) (*models.Equipment, error) {
	quantity, err := parsePositiveQuantity(dto.Quantity)
	if err != nil {
		return nil, err
	}
	if _, err := s.getQuantityItem(ctx, dto.RealmID, dto.ID); err != nil {
		return nil, err
	}

	var result *models.Equipment
	err = s.tm.WithinTransaction(ctx, func(tx repository.Tx) error {
		locked, err := s.repo.LockQuantity(ctx, tx, dto.RealmID, dto.ID)
		if err != nil {
			return err
		}
		after, err := s.repo.ChangeQuantity(ctx, tx, dto.RealmID, dto.ID, quantity)
		if err != nil {
			return err
		}
		if locked.Status == models.EquipmentStatusOutOfStock || locked.Status == models.EquipmentStatusWrittenOff {
			if err := s.repo.SetStatus(ctx, tx, dto.RealmID, dto.ID, models.EquipmentStatusInStock); err != nil {
				return err
			}
			locked.Status = models.EquipmentStatusInStock
		}
		locked.QuantityMilli = after
		locked.Quantity = models.FormatQuantity(after)
		if err := s.writeStockMovement(ctx, tx, locked, models.EquipmentMovementIncome, quantity,
			strings.TrimSpace(dto.Reason), models.ActorID(dto.Actor)); err != nil {
			return err
		}
		result = locked
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// WriteOffQuantity списывает количество с обязательной причиной. Проверка
// начальника области намеренно не делается: право определяется роутом
// equipment:write, а подотчётность держится на авторе и причине.
func (s *EquipmentService) WriteOffQuantity(ctx context.Context, dto *models.WriteOffQuantityDTO) (*models.Equipment, error) {
	quantity, err := parsePositiveQuantity(dto.Quantity)
	if err != nil {
		return nil, err
	}
	reason := strings.TrimSpace(dto.Reason)
	if reason == "" {
		return nil, models.ErrEquipmentWriteOffReasonEmpty
	}
	item, err := s.getQuantityItem(ctx, dto.RealmID, dto.ID)
	if err != nil {
		return nil, err
	}
	if item.QuantityMilli < quantity {
		return nil, models.ErrEquipmentInsufficientQuantity
	}

	var result *models.Equipment
	err = s.tm.WithinTransaction(ctx, func(tx repository.Tx) error {
		locked, err := s.repo.LockQuantity(ctx, tx, dto.RealmID, dto.ID)
		if err != nil {
			return err
		}
		if locked.QuantityMilli < quantity {
			return models.ErrEquipmentInsufficientQuantity
		}
		after, err := s.repo.ChangeQuantity(ctx, tx, dto.RealmID, dto.ID, -quantity)
		if err != nil {
			return err
		}
		if after == 0 {
			if err := s.repo.SetStatus(ctx, tx, dto.RealmID, dto.ID, models.EquipmentStatusOutOfStock); err != nil {
				return err
			}
			locked.Status = models.EquipmentStatusOutOfStock
		}
		locked.QuantityMilli = after
		locked.Quantity = models.FormatQuantity(after)
		if err := s.writeStockMovement(ctx, tx, locked, models.EquipmentMovementWriteOff, quantity, reason, models.ActorID(dto.Actor)); err != nil {
			return err
		}
		result = locked
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// GetStock возвращает остаток и журнал движений позиции.
func (s *EquipmentService) GetStock(ctx context.Context, realmID, id uuid.UUID) (*models.EquipmentStock, error) {
	item, err := s.getQuantityItem(ctx, realmID, id)
	if err != nil {
		return nil, err
	}
	movements, err := s.repo.GetMovements(ctx, realmID, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get stock movements. error: %w", err)
	}
	if movements == nil {
		movements = []*models.EquipmentStockMovement{}
	}
	return &models.EquipmentStock{
		EquipmentID: item.ID,
		Quantity:    models.FormatQuantity(item.QuantityMilli),
		Unit:        item.Unit,
		Movements:   movements,
	}, nil
}

// ApplyStockImport — проход по строкам файла в режиме «приход»/«установить
// остаток». Одинаковые позиции внутри файла складываются до вызова: в приходе
// это даёт одно движение на загрузку, в режиме остатка — последнее значение.
func (s *EquipmentService) ApplyStockImport(ctx context.Context, items []*models.StockImportItem, mode QuantityMode) error {
	for _, item := range items {
		if _, err := s.ApplyQuantity(ctx, item.Equipment, item.Quantity, mode); err != nil {
			return err
		}
	}
	return nil
}

func (s *EquipmentService) writeStockMovement(
	ctx context.Context, tx repository.Tx, item *models.Equipment,
	kind models.EquipmentStockMovementType, quantity int64, reason string, actor *uuid.UUID,
) error {
	var eventType models.EquipmentEventType
	switch kind {
	case models.EquipmentMovementWriteOff:
		eventType = models.EquipmentEventStockWrittenOff
	case models.EquipmentMovementAdjustment:
		eventType = models.EquipmentEventStockAdjusted
	default:
		eventType = models.EquipmentEventStockReceived
	}
	quantityValue := models.FormatQuantity(quantity)
	afterValue := models.FormatQuantity(item.QuantityMilli)
	newValue, _ := json.Marshal(map[string]string{
		"quantity": quantityValue, "quantityAfter": afterValue, "unit": string(item.Unit),
	})

	if err := s.repo.CreateMovement(ctx, tx, &models.EquipmentStockMovement{
		RealmID: item.RealmID, EquipmentID: item.ID, MovementType: kind,
		QuantityMilli: quantity, AfterMilli: item.QuantityMilli,
		Reason: reason, CreatedBy: actor,
	}); err != nil {
		return err
	}
	return s.repo.CreateEvent(ctx, tx, &models.EquipmentEvent{
		EquipmentID: item.ID, EventType: eventType, OperationID: uuid.New(),
		NewValue: newValue, UserID: actor, Comment: reason,
	})
}

// ensureNotQuantity запрещает старые операции выдачи/дефекта/списания для
// количественных позиций: у них нет физической единицы, которую можно выдать
// или забраковать.
func ensureNotQuantity(item *models.Equipment) error {
	if item != nil && item.QuantityTracked {
		return models.ErrEquipmentQuantityMode
	}
	return nil
}

func (s *EquipmentService) getQuantityItem(ctx context.Context, realmID, id uuid.UUID) (*models.Equipment, error) {
	item, err := s.repo.GetByID(ctx, &models.GetEquipmentByIdDTO{ID: id, RealmID: realmID})
	if err != nil {
		return nil, fmt.Errorf("failed to get equipment. error: %w", err)
	}
	if !item.QuantityTracked {
		return nil, models.ErrEquipmentQuantityMode
	}
	return item, nil
}

// parseQuantity разрешает ноль только в режиме установки остатка: пустая
// позиция — нормальное состояние инвентаризации («Закончился»), а приход и
// списание обязаны быть положительными.
func parseQuantity(raw string, allowZero bool) (int64, error) {
	value, err := models.ParseQuantity(raw)
	if err != nil || value < 0 || (value == 0 && !allowZero) {
		return 0, models.ErrEquipmentInvalidQuantity
	}
	return value, nil
}

func parsePositiveQuantity(raw string) (int64, error) {
	return parseQuantity(raw, false)
}

// importNote — примечание импорта не должно затирать реквизиты существующей
// карточки; оно используется только как комментарий к движению.
func importNote(dto *models.EquipmentDTO) string {
	return dto.Notes
}

// normalizeEquipmentText чистит реквизиты количественной позиции до записи:
// неразрывные пробелы и табуляции из Excel превращаются в обычные, повторы
// схлопываются, управляющие символы (в т.ч. разделитель ключа) удаляются.
// В самой БД ключ по-прежнему считает lower(btrim(...)) — после такой
// нормализации это один и тот же результат.
func normalizeEquipmentText(value string) string {
	value = strings.Map(func(r rune) rune {
		if r < 0x20 || unicode.IsSpace(r) {
			return ' '
		}
		return r
	}, value)
	return strings.Join(strings.Fields(value), " ")
}

// normalizeQuantityDTO нормализует только поля, участвующие в ключе слития.
// Обычные единицы не трогаются: у них нет partial unique-индекса по merge_key.
func normalizeQuantityDTO(dto *models.EquipmentDTO) {
	normalizeEquipmentDTO(dto)
	dto.Name = normalizeEquipmentText(dto.Name)
	dto.Vendor = normalizeEquipmentText(dto.Vendor)
	dto.Model = normalizeEquipmentText(dto.Model)
	normalizeOptional := func(value *string) *string {
		if value == nil {
			return nil
		}
		normalized := normalizeEquipmentText(*value)
		if normalized == "" {
			return nil
		}
		return &normalized
	}
	dto.Shop = normalizeOptional(dto.Shop)
	dto.OrderNumber = normalizeOptional(dto.OrderNumber)
}

// mergeKey повторяет сгенерированную колонку БД. Нужна только для проверки
// Update на конфликт с другой карточкой (автослитие двух существующих строк
// намеренно не делается).
func mergeKey(dto *models.EquipmentDTO) string {
	key := []string{
		dto.RealmID.String(), uuidText(dto.TypeID),
		normKey(dto.Name), normKey(dto.Vendor), normKey(dto.Model),
		uuidText(dto.SiteID), uuidText(dto.LocationID),
	}
	return strings.Join(key, mergeKeySeparator)
}

// normKey повторяет lower(btrim(...)) сгенерированной колонки: btrim по
// умолчанию режет только пробелы, а не все unicode-пробелы как TrimSpace.
func normKey(value string) string {
	return strings.ToLower(strings.Trim(value, " "))
}

func uuidText(id *uuid.UUID) string {
	if id == nil || *id == uuid.Nil {
		return "00000000-0000-0000-0000-000000000000"
	}
	return id.String()
}
