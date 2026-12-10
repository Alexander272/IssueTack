package models

import (
	"fmt"
	"strconv"
	"strings"
)

// EquipmentStatus — статус единицы оборудования.
type EquipmentStatus string

const (
	EquipmentStatusInStock    EquipmentStatus = "in_stock"
	EquipmentStatusInUse      EquipmentStatus = "in_use"
	EquipmentStatusRepair     EquipmentStatus = "repair"
	EquipmentStatusDefective  EquipmentStatus = "defective"
	EquipmentStatusReserved   EquipmentStatus = "reserved"
	EquipmentStatusWrittenOff EquipmentStatus = "written_off"
	// EquipmentStatusOutOfStock — количественная позиция закончилась (остаток
	// нулевой). Отличается от written_off: позицию можно пополнить приходом.
	EquipmentStatusOutOfStock EquipmentStatus = "out_of_stock"
)

// IsValid проверяет, что статус принадлежит перечислению (для enum-валидатора).
func (s EquipmentStatus) IsValid() bool {
	switch s {
	case EquipmentStatusInStock, EquipmentStatusInUse,
		EquipmentStatusRepair, EquipmentStatusDefective, EquipmentStatusReserved,
		EquipmentStatusWrittenOff, EquipmentStatusOutOfStock:
		return true
	}
	return false
}

// EquipmentUnit — единица измерения количественной позиции. Задаётся на типе
// оборудования, чтобы подпись «12,500 м» не зависела от каждой карточки.
type EquipmentUnit string

const (
	EquipmentUnitPiece EquipmentUnit = "piece"
	EquipmentUnitMeter EquipmentUnit = "meter"
	EquipmentUnitKg    EquipmentUnit = "kg"
	EquipmentUnitSet   EquipmentUnit = "set"
)

func (u EquipmentUnit) IsValid() bool {
	switch u {
	case EquipmentUnitPiece, EquipmentUnitMeter, EquipmentUnitKg, EquipmentUnitSet:
		return true
	}
	return false
}

// EquipmentTypeKind — категория типа оборудования: задаёт группу в справочнике
// и допустимость быть частью физического состава (parent_id).
type EquipmentTypeKind string

const (
	EquipmentTypeDevice     EquipmentTypeKind = "device"
	EquipmentTypeComponent  EquipmentTypeKind = "component"
	EquipmentTypePeriphery  EquipmentTypeKind = "periphery"
	EquipmentTypeConsumable EquipmentTypeKind = "consumable"
)

// IsValid проверяет, что категория принадлежит перечислению (для enum-валидатора).
func (k EquipmentTypeKind) IsValid() bool {
	switch k {
	case EquipmentTypeDevice, EquipmentTypeComponent, EquipmentTypePeriphery, EquipmentTypeConsumable:
		return true
	}
	return false
}

// CanBePart сообщает, может ли единица такого типа быть частью физического
// состава (parent_id): комплектующее или расходник.
func (k EquipmentTypeKind) CanBePart() bool {
	return k == EquipmentTypeComponent || k == EquipmentTypeConsumable
}

// EquipmentEventType — тип события журнала оборудования.
type EquipmentEventType string

const (
	EquipmentEventCreated           EquipmentEventType = "created"
	EquipmentEventUpdated           EquipmentEventType = "updated"
	EquipmentEventAssigned          EquipmentEventType = "assigned"
	EquipmentEventUnassigned        EquipmentEventType = "unassigned"
	EquipmentEventMoved             EquipmentEventType = "moved"
	EquipmentEventStatusChanged     EquipmentEventType = "status_changed"
	EquipmentEventComponentAdded    EquipmentEventType = "component_added"
	EquipmentEventComponentRemoved  EquipmentEventType = "component_removed"
	EquipmentEventComponentReplaced EquipmentEventType = "component_replaced"
	EquipmentEventRepaired          EquipmentEventType = "repaired"
	EquipmentEventWrittenOff        EquipmentEventType = "written_off"
	// EquipmentEventDefective — зафиксирован дефект единицы: описание и дата
	// обнаружения лежат в new_value события. Отдельный тип, а не status_changed,
	// потому что дефект — это факт с данными (что сломалось и когда), а не просто
	// смена состояния: лента истории печатает по нему описание дефекта.
	EquipmentEventDefective EquipmentEventType = "defective"

	//EquipmentEventStockReceived/WrittenOff/Adjusted — приход, расход и
	// установка остатка импортом (отдельное событие, чтобы не засорять списания).
	EquipmentEventStockReceived   EquipmentEventType = "stock_received"
	EquipmentEventStockWrittenOff EquipmentEventType = "stock_written_off"
	EquipmentEventStockAdjusted   EquipmentEventType = "stock_adjusted"
)

// IsValid проверяет, что тип события принадлежит перечислению (для enum-валидатора).
func (e EquipmentEventType) IsValid() bool {
	switch e {
	case EquipmentEventCreated, EquipmentEventUpdated, EquipmentEventAssigned, EquipmentEventUnassigned,
		EquipmentEventMoved, EquipmentEventStatusChanged, EquipmentEventComponentAdded,
		EquipmentEventComponentRemoved, EquipmentEventComponentReplaced, EquipmentEventRepaired,
		EquipmentEventWrittenOff, EquipmentEventDefective,
		EquipmentEventStockReceived, EquipmentEventStockWrittenOff, EquipmentEventStockAdjusted:
		return true
	}
	return false
}

// EquipmentInventorySeries — серия автоинвентарного номера: единицы и комплекты
// нумеруются независимо, у каждой серии свой счётчик в БД
// (equipment_inventory_counters). Единица получает только цифры, комплект —
// значение того же вида, но с префиксом «KIT-», чтобы номера двух серий не
// путались при вводе/сканировании.
type EquipmentInventorySeries string

const (
	InventorySeriesUnit EquipmentInventorySeries = "unit"
	InventorySeriesKit  EquipmentInventorySeries = "kit"
)

// InventoryNumber собирает инвентарный номер из серии и порядкового значения
// счётчика: «000123» для единицы и «KIT-000123» для комплекта. Паддинг в шесть
// цифр держит одинаковую длину номера (и этикетки со штрихкодом).
func InventoryNumber(series EquipmentInventorySeries, seq int) string {
	if series == InventorySeriesKit {
		return fmt.Sprintf("KIT-%06d", seq)
	}
	return fmt.Sprintf("%06d", seq)
}

// ParseQuantity принимает десятичную строку с тремя знаками и возвращает
// количество в тысячных. float64 здесь не участвует: сложение остатков не
// должно накапливать погрешность.
func ParseQuantity(value string) (int64, error) {
	s := strings.TrimSpace(value)
	if s == "" {
		return 0, fmt.Errorf("quantity is empty")
	}
	parts := strings.Split(s, ".")
	if len(parts) > 2 {
		return 0, fmt.Errorf("invalid quantity: %q", value)
	}
	integer := parts[0]
	if integer == "" {
		integer = "0"
	}
	for _, r := range integer {
		if r < '0' || r > '9' {
			return 0, fmt.Errorf("invalid quantity: %q", value)
		}
	}
	frac := ""
	if len(parts) == 2 {
		frac = parts[1]
		if len(frac) > 3 {
			return 0, fmt.Errorf("invalid quantity: %q", value)
		}
		for _, r := range frac {
			if r < '0' || r > '9' {
				return 0, fmt.Errorf("invalid quantity: %q", value)
			}
		}
	}
	for len(frac) < 3 {
		frac += "0"
	}
	result, err := strconv.ParseInt(integer, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid quantity: %q", value)
	}
	fraction, err := strconv.ParseInt(frac, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid quantity: %q", value)
	}
	return result*1000 + fraction, nil
}

// FormatQuantity — обратное преобразование для JSON-контракта.
func FormatQuantity(milli int64) string {
	sign := ""
	if milli < 0 {
		sign, milli = "-", -milli
	}
	return fmt.Sprintf("%s%d.%03d", sign, milli/1000, milli%1000)
}
