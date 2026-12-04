package models

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/goccy/go-json"
	"github.com/google/uuid"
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

// EquipmentType — тип оборудования (справочник реалма): ноутбук, RAM, монитор и т.д.
type EquipmentType struct {
	ID      uuid.UUID         `json:"id" db:"id"`
	RealmID uuid.UUID         `json:"realmId" db:"realm_id"`
	Name    string            `json:"name" db:"name"`
	Kind    EquipmentTypeKind `json:"kind" db:"kind"`
	// Icon — ключ иконки из закрытого набора фронтового реестра; пустая
	// строка = «Авто» (фронт подбирает иконку по названию типа).
	Icon string `json:"icon" db:"icon"`
	// QuantityTracked — тип ведётся в количественном учёте: одинаковые позиции
	// сливаются, выдача и дефекты недоступны.
	QuantityTracked bool          `json:"quantityTracked" db:"quantity_tracked"`
	Unit            EquipmentUnit `json:"unit" db:"unit"`
	SortOrder       int           `json:"sortOrder" db:"sort_order"`
	CreatedAt       time.Time     `json:"createdAt" db:"created_at"`
	UpdatedAt       time.Time     `json:"updatedAt" db:"updated_at"`
}

type GetEquipmentTypesDTO struct {
	RealmID uuid.UUID `json:"realmId" db:"realm_id"`
}

type GetEquipmentTypeByIdDTO struct {
	ID      uuid.UUID `json:"id" db:"id"`
	RealmID uuid.UUID `json:"realmId" db:"realm_id"`
}

type EquipmentTypeDTO struct {
	ID      *uuid.UUID        `json:"id" db:"id"`
	RealmID uuid.UUID         `json:"realmId" db:"realm_id"`
	Name    string            `json:"name" validate:"required" db:"name"`
	Kind    EquipmentTypeKind `json:"kind" db:"kind" binding:"required,enum"`
	// Icon пустой допустим (= «Авто»): набор ключей живёт во фронтовом
	// реестре, бэкенд его не валидирует.
	Icon            string        `json:"icon" db:"icon"`
	QuantityTracked bool          `json:"quantityTracked" db:"quantity_tracked"`
	Unit            EquipmentUnit `json:"unit" db:"unit" binding:"omitempty,enum"`
	SortOrder       int           `json:"sortOrder" db:"sort_order"`
}

type DelEquipmentTypeDTO struct {
	ID      uuid.UUID `json:"id" db:"id"`
	RealmID uuid.UUID `json:"realmId" db:"realm_id"`
}

// EquipmentShop — магазин из справочника реалма. Источник подсказок для поля
// «Магазин»: единица хранит название текстом (equipment.shop), справочник лишь
// даёт варианты, чтобы одно и то же не вводили заново.
type EquipmentShop struct {
	ID        uuid.UUID `json:"id" db:"id"`
	RealmID   uuid.UUID `json:"realmId" db:"realm_id"`
	Name      string    `json:"name" db:"name"`
	CreatedAt time.Time `json:"createdAt" db:"created_at"`
}

type GetEquipmentShopsDTO struct {
	RealmID uuid.UUID `json:"realmId" db:"realm_id"`
}

// Equipment — единица оборудования (или компонент комплекта).
type Equipment struct {
	ID       uuid.UUID         `json:"id" db:"id"`
	RealmID  uuid.UUID         `json:"realmId" db:"realm_id"`
	TypeID   *uuid.UUID        `json:"typeId" db:"type_id"`
	TypeName string            `json:"typeName" db:"type_name"`
	TypeKind EquipmentTypeKind `json:"typeKind" db:"type_kind"`
	TypeIcon string            `json:"typeIcon" db:"type_icon"`
	// QuantityTracked/QuantityMilli — количественный учёт. QuantityMilli хранит
	// тысячные, Quantity — его человекочитаемая форма для JSON (выставляется
	// репозиторием после сканирования).
	QuantityTracked bool            `json:"quantityTracked" db:"quantity_tracked"`
	QuantityMilli   int64           `json:"-" db:"quantity_milli"`
	Quantity        string          `json:"quantity" db:"-"`
	Unit            EquipmentUnit   `json:"unit" db:"unit"`
	Name            string          `json:"name" db:"name"`
	Vendor          string          `json:"vendor" db:"vendor"`
	Model           string          `json:"model" db:"model"`
	SerialNumber    *string         `json:"serialNumber" db:"serial_number"`
	InventoryNumber *string         `json:"inventoryNumber" db:"inventory_number"`
	Specs           json.RawMessage `json:"specs" db:"specs"`
	// Shop/OrderNumber — где и по какому заказу куплена единица. Реквизиты
	// закупки, отдельные колонки (см. миграцию equipment_shop_order).
	Shop           *string         `json:"shop" db:"shop"`
	OrderNumber    *string         `json:"orderNumber" db:"order_number"`
	Status         EquipmentStatus `json:"status" db:"status"`
	ParentID       *uuid.UUID      `json:"parentId" db:"parent_id"`
	SiteID         *uuid.UUID      `json:"siteId" db:"site_id"`
	SiteName       string          `json:"siteName" db:"site_name"`
	HolderUserID   *uuid.UUID      `json:"holderUserId" db:"holder_user_id"`
	HolderName     *string         `json:"holderName" db:"holder_name"`
	HolderFullName string          `json:"holderFullName" db:"holder_user_full_name"`
	// ReturnDueAt — срок возврата текущей (открытой) выдачи. nil — держателя нет
	// или срок не задавали. Нужен карточке, чтобы показать «просрочен возврат».
	ReturnDueAt *time.Time `json:"returnDueAt" db:"return_due_at"`
	// LocationID — ссылка на расположение площадки; LocationName — подпись,
	// резолвится SQL (как siteName), чтобы UI не тянул справочник.
	LocationID               *uuid.UUID `json:"locationId" db:"location_id"`
	LocationName             string     `json:"locationName" db:"location_name"`
	PurchaseDate             *string    `json:"purchaseDate" db:"purchase_date"`
	CommissionedAt           *string    `json:"commissionedAt" db:"commissioned_at"`
	WarrantyDurationValue    int        `json:"warrantyDurationValue" db:"warranty_duration_value"`
	WarrantyDurationUnit     string     `json:"warrantyDurationUnit" db:"warranty_duration_unit"`
	WarrantyUntil            *string    `json:"warrantyUntil" db:"warranty_until"`
	ServiceLifeDurationValue int        `json:"serviceLifeDurationValue" db:"service_life_duration_value"`
	ServiceLifeDurationUnit  string     `json:"serviceLifeDurationUnit" db:"service_life_duration_unit"`
	ServiceLifeUntil         *string    `json:"serviceLifeUntil" db:"service_life_until"`
	Notes                    string     `json:"notes" db:"notes"`
	// ContainerName — имя контейнера для подписи «внутри …» в плоском списке:
	// физический родитель (parent_id) или логический комплект (kit_id).
	ContainerName *string    `json:"containerName" db:"container_name"`
	CreatedBy     *uuid.UUID `json:"createdBy" db:"created_by"`
	IsKit         bool       `json:"isKit" db:"is_kit"`
	KitID         *uuid.UUID `json:"kitId" db:"kit_id"`
	CreatedAt     time.Time  `json:"createdAt" db:"created_at"`
	UpdatedAt     time.Time  `json:"updatedAt" db:"updated_at"`
}

// EquipmentTreeNode — узел дерева оборудования для страницы-дерева: единица со
// своими детьми — текущими членами логического комплекта и/или физического состава
// (parent_id). Поля самой единицы разворачиваются в JSON рядом с children.
//
// Дерево грузится уровнями (лениво), поэтому children заполняются только у того
// уровня, который запрошен, а HasChildren/ChildCount приходят с сервера заранее:
// по ним рисуется шеврон раскрытия и счётчик «(N)» без загрузки всего поддерева.
type EquipmentTreeNode struct {
	*Equipment
	Children    []*EquipmentTreeNode `json:"children"`
	HasChildren bool                 `json:"hasChildren"`
	ChildCount  int                  `json:"childCount"`
}

// EquipmentPlaceFilter — один выбранный «адрес» в мультиселекте места: площадка
// целиком (LocationID == nil) или локация внутри площадки (оба поля). В отличие
// от пары SiteID/LocationID, такие элементы складываются по OR: выбрать можно
// сразу несколько площадок и локаций, в том числе из разных площадок.
type EquipmentPlaceFilter struct {
	SiteID     uuid.UUID  `json:"siteId"`
	LocationID *uuid.UUID `json:"locationId"`
}

// EquipmentFilter — фильтры и пагинация списка единиц. Одиночные поля (TypeID,
// Status, SiteID/LocationID, HolderID) остаются для старых вызывающих сторон;
// UI пользуется плюральными: статус/тип/держатель/место — мультиселекты.
type EquipmentFilter struct {
	RealmID uuid.UUID        `json:"realmId" db:"realm_id"`
	TypeID  *uuid.UUID       `form:"typeId,parser=encoding.TextUnmarshaler" json:"typeId" db:"type_id"`
	Status  *EquipmentStatus `form:"status" json:"status" db:"status" binding:"omitempty,enum"`
	IsKit   *bool            `form:"isKit" json:"isKit" db:"is_kit"`
	SiteID  *uuid.UUID       `form:"siteId,parser=encoding.TextUnmarshaler" json:"siteId" db:"site_id"`
	// LocationID — фильтр по конкретной локации площадки. SiteID при этом может
	// прийти вместе с ним (селектор «Место» пишет оба поля): это сужение того же
	// места, а не независимое условие.
	LocationID *uuid.UUID `form:"locationId,parser=encoding.TextUnmarshaler" json:"locationId" db:"location_id"`
	HolderID   *uuid.UUID `form:"holderId,parser=encoding.TextUnmarshaler" json:"holderId" db:"holder_user_id"`
	Serial     *string    `form:"serial" json:"serial"`
	Inventory  *string    `form:"inventory" json:"inventory"`
	Search     *string    `form:"search" json:"search"`

	// Плюральные аналоги полей выше. Приходят повторёнными query-параметрами
	// (typeIds=…&typeIds=…); Places — JSON-массив пар, его хендлер разбирает
	// отдельно (вложенные структуры Gin из query не связывает).
	TypeIDs   []uuid.UUID            `form:"typeIds,parser=encoding.TextUnmarshaler" collection_format:"csv" json:"typeIds"`
	Statuses  []EquipmentStatus      `form:"statuses" collection_format:"csv" json:"statuses" binding:"omitempty,dive,enum"`
	HolderIDs []uuid.UUID            `form:"holderIds,parser=encoding.TextUnmarshaler" collection_format:"csv" json:"holderIds"`
	Places    []EquipmentPlaceFilter `form:"-" json:"places"`

	// IncludeWrittenOff: списанное по умолчанию не показывается в общем списке
	// (это «архив»), а отдельный фильтр статуса возвращает его. Флаг, а не
	// хардкод в репозитории: список должен уметь показать всё, если попросят.
	IncludeWrittenOff bool `form:"includeWrittenOff" json:"includeWrittenOff"`
	// ExcludeKits — исключить комплекты из выборки. Заявки заводятся на
	// конкретную единицу оборудования, а не на логический комплект, поэтому
	// при подборе оборудования для заявки комплекты не нужны.
	ExcludeKits bool `form:"excludeKits" json:"excludeKits"`
	Limit       int  `form:"limit" json:"limit"`
	Offset      int  `form:"offset" json:"offset"`
}

// GetEquipmentTreeDTO — параметры ленивого дерева: ParentID == nil — корни реалма,
// иначе — непосредственные дети узла (физсостав + члены комплекта). Limit/Offset
// пагинируют уровни, чтобы даже сотни корней не приезжали одним ответом. Status и
// IsKit сужают только корни: дети раскрытого узла показываются целиком (как раньше
// на клиенте — фильтр по статусу применялся к верхнему уровню).
type GetEquipmentTreeDTO struct {
	RealmID  uuid.UUID        `json:"realmId" db:"realm_id" form:"-"`
	ParentID *uuid.UUID       `form:"parentId,parser=encoding.TextUnmarshaler" json:"parentId" db:"parent_id"`
	Status   *EquipmentStatus `form:"status" json:"status" binding:"omitempty,enum"`
	// Statuses — мультивыбор статусов корней. Дерево понимает его наравне с
	// одиночным Status; остальные мультифильтры уводят список в плоский режим.
	Statuses []EquipmentStatus `form:"statuses" collection_format:"csv" json:"statuses" binding:"omitempty,dive,enum"`
	// IsKit: nil — все корни, true — комплекты, false — единицы.
	IsKit *bool `form:"isKit" json:"isKit" db:"is_kit"`
	// IncludeWrittenOff — как в EquipmentFilter: списанное скрыто, пока флаг не
	// выставлен (или пока явно не выбран статус written_off).
	IncludeWrittenOff bool `form:"includeWrittenOff" json:"includeWrittenOff"`
	// Search — подстрочный поиск по реквизитам единицы (имя, производитель, модель,
	// серийный/инвентарный номер, магазин, номер заказа). В дереве сужает набор
	// узлов уровня: на корнях ищет среди корней, у детей — среди детей узла.
	Search *string `form:"search" json:"search"`
	Limit  int     `form:"limit" json:"limit"`
	Offset int     `form:"offset" json:"offset"`
}

// EquipmentStats — счётчики единиц реалма для подписи в шапке страницы.
type EquipmentStats struct {
	// Units — число неустановленных единиц (не комплектов): устройства, периферия,
	// комплектующие и расходники вместе.
	Units int `json:"units"`
	// Kits — число логических комплектов (is_kit).
	Kits int `json:"kits"`
	// StockParts — запас на складе: обычные карточки комплектующих/расходников
	// по одной, количественные расходники и периферия — по остатку в целых единицах.
	StockParts int `json:"stockParts"`
}

type GetEquipmentByIdDTO struct {
	ID      uuid.UUID `json:"id" db:"id"`
	RealmID uuid.UUID `json:"realmId" db:"realm_id"`
}

// EquipmentDTO — создание/обновление единицы. Даты — строки «2006-01-02»,
// в БД кладутся через ::date и читаются ::text.
type EquipmentDTO struct {
	ID                       *uuid.UUID      `json:"id" db:"id"`
	RealmID                  uuid.UUID       `json:"realmId" db:"realm_id"`
	TypeID                   *uuid.UUID      `json:"typeId" db:"type_id"`
	Name                     string          `json:"name" db:"name" binding:"required"`
	Vendor                   string          `json:"vendor" db:"vendor"`
	Model                    string          `json:"model" db:"model"`
	SerialNumber             *string         `json:"serialNumber" db:"serial_number"`
	InventoryNumber          *string         `json:"inventoryNumber" db:"inventory_number"`
	Specs                    json.RawMessage `json:"specs" db:"specs"`
	Shop                     *string         `json:"shop" db:"shop"`
	OrderNumber              *string         `json:"orderNumber" db:"order_number"`
	Status                   EquipmentStatus `json:"status" db:"status" binding:"required,enum"`
	ParentID                 *uuid.UUID      `json:"parentId" db:"parent_id"`
	SiteID                   *uuid.UUID      `json:"siteId" db:"site_id"`
	HolderUserID             *uuid.UUID      `json:"holderUserId" db:"holder_user_id"`
	HolderName               *string         `json:"holderName" db:"holder_name"`
	LocationID               *uuid.UUID      `json:"locationId" db:"location_id"`
	PurchaseDate             *string         `json:"purchaseDate" db:"purchase_date"`
	CommissionedAt           *string         `json:"commissionedAt" db:"commissioned_at"`
	WarrantyDurationValue    int             `json:"warrantyDurationValue" db:"warranty_duration_value"`
	WarrantyDurationUnit     string          `json:"warrantyDurationUnit" db:"warranty_duration_unit"`
	WarrantyUntil            *string         `json:"warrantyUntil" db:"warranty_until"`
	ServiceLifeDurationValue int             `json:"serviceLifeDurationValue" db:"service_life_duration_value"`
	ServiceLifeDurationUnit  string          `json:"serviceLifeDurationUnit" db:"service_life_duration_unit"`
	ServiceLifeUntil         *string         `json:"serviceLifeUntil" db:"service_life_until"`
	Notes                    string          `json:"notes" db:"notes"`
	IsKit                    bool            `json:"isKit" db:"is_kit"`
	KitID                    *uuid.UUID      `json:"kitId" db:"kit_id"`
	CreatedBy                *uuid.UUID      `json:"-" db:"created_by"`
	// Actor — пользователь, выполняющий операцию. Нужен журналу: автор события
	// «создано»/«перемещено». Из запроса не приходит — его проставляет обработчик.
	Actor *Actor `json:"-"`
}

type DelEquipmentDTO struct {
	ID      uuid.UUID `json:"id" db:"id"`
	RealmID uuid.UUID `json:"realmId" db:"realm_id"`
}

// CreateEquipmentDTO — тело POST /equipment: единица/комплект и, для комплекта,
// необязательный стартовый состав. Поля единицы разворачиваются в JSON рядом с
// components (встроенная структура), поэтому существующий контракт не меняется.
// Состав принимается только при создании: в EquipmentDTO его нет, чтобы PUT не
// мог молча переопределить состав комплекта.
type CreateEquipmentDTO struct {
	EquipmentDTO
	Components []ComponentOpItem `json:"components"`
}

// OpenComponentsDTO — параметры добавления состава в рамках транзакции. Один
// набор правил на два входа: Create (стартовый состав) и AddComponents.
type OpenComponentsDTO struct {
	RealmID    uuid.UUID
	KitID      uuid.UUID
	Components []ComponentOpItem
	Reason     string
	Actor      *Actor
}

// KitComposition — членство компонента в логическом комплекте (интервальная история).
type KitComposition struct {
	ID          uuid.UUID  `json:"id" db:"id"`
	KitID       uuid.UUID  `json:"kitId" db:"kit_id"`
	ComponentID uuid.UUID  `json:"componentId" db:"component_id"`
	StartedAt   time.Time  `json:"startedAt" db:"started_at"`
	EndedAt     *time.Time `json:"endedAt" db:"ended_at"`
	StartedBy   *uuid.UUID `json:"startedBy" db:"started_by"`
	EndedBy     *uuid.UUID `json:"endedBy" db:"ended_by"`
	Reason      string     `json:"reason" db:"reason"`
	ActID       *uuid.UUID `json:"actId" db:"act_id"`

	// Подписи ссылок резолвит SQL (см. compositionSelectBase), чтобы клиенту не
	// приходилось тянуть справочники реалма ради одной строки истории.
	ComponentName string `json:"componentName" db:"component_name"`
	StartedByName string `json:"startedByName" db:"started_by_name"`
	EndedByName   string `json:"endedByName" db:"ended_by_name"`
}

// EquipmentKitTemplate — шаблон комплекта: именованный набор типов оборудования,
// из которого собирают логический комплект (например, «Стандартное рабочее место»).
type EquipmentKitTemplate struct {
	ID          uuid.UUID                   `json:"id" db:"id"`
	RealmID     uuid.UUID                   `json:"realmId" db:"realm_id"`
	Name        string                      `json:"name" db:"name"`
	Description string                      `json:"description" db:"description"`
	SortOrder   int                         `json:"sortOrder" db:"sort_order"`
	Items       []*EquipmentKitTemplateItem `json:"items" db:"-"`
	CreatedAt   time.Time                   `json:"createdAt" db:"created_at"`
	UpdatedAt   time.Time                   `json:"updatedAt" db:"updated_at"`
}

// EquipmentKitTemplateItem — позиция шаблона: требуемый тип оборудования.
// TypeName/TypeKind резолвит SQL-джойн, чтобы клиенту не тянуть справочник типов.
type EquipmentKitTemplateItem struct {
	ID         uuid.UUID         `json:"id" db:"id"`
	TemplateID uuid.UUID         `json:"templateId" db:"template_id"`
	TypeID     uuid.UUID         `json:"typeId" db:"type_id"`
	TypeName   string            `json:"typeName" db:"type_name"`
	TypeKind   EquipmentTypeKind `json:"typeKind" db:"type_kind"`
	SortOrder  int               `json:"sortOrder" db:"sort_order"`
}

type GetEquipmentKitTemplatesDTO struct {
	RealmID uuid.UUID `json:"realmId" db:"realm_id"`
}

type GetEquipmentKitTemplateByIdDTO struct {
	ID      uuid.UUID `json:"id" db:"id"`
	RealmID uuid.UUID `json:"realmId" db:"realm_id"`
}

// EquipmentKitTemplateDTO — создание/правка шаблона. Items передаются целиком:
// правка заменяет состав шаблона, а не патчит отдельные позиции.
type EquipmentKitTemplateDTO struct {
	ID          *uuid.UUID                    `json:"id" db:"id"`
	RealmID     uuid.UUID                     `json:"realmId" db:"realm_id"`
	Name        string                        `json:"name" db:"name" binding:"required"`
	Description string                        `json:"description" db:"description"`
	SortOrder   int                           `json:"sortOrder" db:"sort_order"`
	Items       []EquipmentKitTemplateItemDTO `json:"items"`
}

type EquipmentKitTemplateItemDTO struct {
	TypeID    uuid.UUID `json:"typeId" binding:"required,uuid"`
	SortOrder int       `json:"sortOrder"`
}

type DelEquipmentKitTemplateDTO struct {
	ID      uuid.UUID `json:"id" db:"id"`
	RealmID uuid.UUID `json:"realmId" db:"realm_id"`
}

// EquipmentAssignment — текущая/историческая выдача единицы.
type EquipmentAssignment struct {
	ID           uuid.UUID  `json:"id" db:"id"`
	EquipmentID  uuid.UUID  `json:"equipmentId" db:"equipment_id"`
	UserID       *uuid.UUID `json:"userId" db:"user_id"`
	HolderName   *string    `json:"holderName" db:"holder_name"`
	SiteID       *uuid.UUID `json:"siteId" db:"site_id"`
	LocationID   *uuid.UUID `json:"locationId" db:"location_id"`
	LocationName string     `json:"locationName" db:"location_name"`
	AssignedAt   time.Time  `json:"assignedAt" db:"assigned_at"`
	UnassignedAt *time.Time `json:"unassignedAt" db:"unassigned_at"`
	// ReturnDueAt — ожидаемый срок возврата (nil = срок не задавали). Реквизит
	// конкретной выдачи: у следующей он свой, а закрытая строка хранит свой срок.
	ReturnDueAt *time.Time `json:"returnDueAt" db:"return_due_at"`
	AssignedBy  *uuid.UUID `json:"assignedBy" db:"assigned_by"`
	Comment     string     `json:"comment" db:"comment"`

	// Подписи ссылок резолвит SQL (см. assignmentSelectBase): ФИО держателя и того,
	// кто выдал (fallback — свободный текст holder_name), название площадки.
	HolderFullName string `json:"holderFullName" db:"holder_full_name"`
	SiteName       string `json:"siteName" db:"site_name"`
	AssignedByName string `json:"assignedByName" db:"assigned_by_name"`
}

// EquipmentHolderDTO — новое состояние держателя/места/статуса единицы. Один
// набор полей проходит через выдачу и возврат: раньше в репозиторий ехало семь
// позиционных аргументов, и любая новая колонка легко подменяла соседнюю.
type EquipmentHolderDTO struct {
	ID         uuid.UUID
	UserID     *uuid.UUID
	HolderName *string
	SiteID     *uuid.UUID
	LocationID *uuid.UUID
	Status     EquipmentStatus
}

// EquipmentDueReturn — открытая выдача со сроком возврата. Используется и
// напоминанием (кому шлём, о чём и на какой срок ссылаться), и автоматической
// задачей: ей дополнительно нужны площадка заявки (SiteID) и автор единицы
// (CreatedBy) — на случай, если автора выдачи в данных нет.
type EquipmentDueReturn struct {
	AssignmentID uuid.UUID `json:"assignmentId" db:"assignment_id"`
	EquipmentID  uuid.UUID `json:"equipmentId" db:"equipment_id"`
	// RealmID — реалм единицы: по нему выбирается Mattermost-интеграция для
	// отправки напоминания и правило автоматической задачи.
	RealmID uuid.UUID `json:"realmId" db:"realm_id"`
	// IssuedBy — тот, кто выдал: напоминание уходит ему. Пусто быть не может:
	// выдачи без автора (старые/миграции) в выборку не попадают.
	IssuedBy        uuid.UUID  `json:"issuedBy" db:"issued_by"`
	HolderName      string     `json:"holderName" db:"holder_name"`
	SiteID          *uuid.UUID `json:"siteId" db:"site_id"`
	SiteName        string     `json:"siteName" db:"site_name"`
	Name            string     `json:"name" db:"name"`
	TypeName        string     `json:"typeName" db:"type_name"`
	InventoryNumber *string    `json:"inventoryNumber" db:"inventory_number"`
	ReturnDueAt     time.Time  `json:"returnDueAt" db:"return_due_at"`
	CreatedBy       *uuid.UUID `json:"createdBy" db:"created_by"`
}

// EquipmentServiceLifeExpiry — единица, у которой приближается окончание срока
// эксплуатации. Используется планировщиком для уведомлений и автозадач.
type EquipmentServiceLifeExpiry struct {
	EquipmentID      uuid.UUID  `json:"equipmentId" db:"equipment_id"`
	RealmID          uuid.UUID  `json:"realmId" db:"realm_id"`
	Name             string     `json:"name" db:"name"`
	TypeName         string     `json:"typeName" db:"type_name"`
	InventoryNumber  *string    `json:"inventoryNumber" db:"inventory_number"`
	ServiceLifeUntil time.Time  `json:"serviceLifeUntil" db:"service_life_until"`
	HolderUserID     *uuid.UUID `json:"holderUserId" db:"holder_user_id"`
	HolderName       *string    `json:"holderName" db:"holder_name"`
	SiteID           *uuid.UUID `json:"siteId" db:"site_id"`
	SiteName         string     `json:"siteName" db:"site_name"`
	CreatedBy        *uuid.UUID `json:"createdBy" db:"created_by"`
}

// EquipmentEvent — событие жизненного цикла оборудования.
type EquipmentEvent struct {
	ID          uuid.UUID          `json:"id" db:"id"`
	EquipmentID uuid.UUID          `json:"equipmentId" db:"equipment_id"`
	EventType   EquipmentEventType `json:"eventType" db:"event_type"`
	OperationID uuid.UUID          `json:"operationId" db:"operation_id"`
	ComponentID *uuid.UUID         `json:"componentId" db:"component_id"`
	OldValue    json.RawMessage    `json:"oldValue" db:"old_value"`
	NewValue    json.RawMessage    `json:"newValue" db:"new_value"`
	UserID      *uuid.UUID         `json:"userId" db:"user_id"`
	// UserName — ФИО актора, резолвит SQL по user_id (см. GetEvents). Журнал
	// иммутабелен, но актор — это ссылка на живого пользователя: подпись читается
	// на момент чтения, а не пишется снимком.
	UserName string `json:"userName" db:"user_name"`
	Comment  string `json:"comment" db:"comment"`
	// CreatedAt — момент записи события в журнал (аудит). Момент самой операции
	// у выдачи и возврата лежит в строке выдачи (assigned_at) и в снимке
	// события: журнал иммутабелен и не переписывается задним числом.
	CreatedAt time.Time `json:"createdAt" db:"created_at"`
	// AssignmentID — строка выдачи, которую операция открыла (выдача создаёт
	// строку с получателем, возврат — строку «на складе»). ClosedAssignmentID —
	// строка, которую операция закрыла (прежняя выдача при переоформлении или
	// возврат). Обе ссылки явные: лента истории соединяет строку и событие по
	// ним, а не по близости моментов — момент выдачи из формы и момент записи
	// в журнал разные факты (см. миграцию equipment_events_assignment_link).
	AssignmentID       *uuid.UUID `json:"assignmentId" db:"assignment_id"`
	ClosedAssignmentID *uuid.UUID `json:"closedAssignmentId" db:"closed_assignment_id"`
}

// EquipmentActStatus — состояние акта. Акт рождается «сформированным» (docx
// собран и отдан пользователю) и становится «подписанным», когда подгружен скан
// или фото подписанного документа.
type EquipmentActStatus string

const (
	ActStatusFormed EquipmentActStatus = "formed"
	ActStatusSigned EquipmentActStatus = "signed"
)

// EquipmentAct — акт выдачи/приёма.
type EquipmentAct struct {
	ID              uuid.UUID          `json:"id" db:"id"`
	RealmID         uuid.UUID          `json:"realmId" db:"realm_id"`
	Number          string             `json:"number" db:"number"`
	Status          EquipmentActStatus `json:"status" db:"status"`
	KitEquipmentID  *uuid.UUID         `json:"kitEquipmentId" db:"kit_equipment_id"`
	RecipientUserID *uuid.UUID         `json:"recipientUserId" db:"recipient_user_id"`
	RecipientName   *string            `json:"recipientName" db:"recipient_name"`
	SiteID          *uuid.UUID         `json:"siteId" db:"site_id"`
	LocationID      *uuid.UUID         `json:"locationId" db:"location_id"`
	LocationName    string             `json:"locationName" db:"location_name"`
	IssuedBy        *uuid.UUID         `json:"issuedBy" db:"issued_by"`
	IssuedAt        time.Time          `json:"issuedAt" db:"issued_at"`
	Content         json.RawMessage    `json:"content" db:"content"`
	Comment         string             `json:"comment" db:"comment"`
	SignedFileName  *string            `json:"signedFileName" db:"signed_file_name"`
	SignedMimeType  *string            `json:"signedMimeType" db:"signed_mime_type"`
	SignedFileSize  *int64             `json:"signedFileSize" db:"signed_file_size"`
	SignedAt        *time.Time         `json:"signedAt" db:"signed_at"`
	SignedBy        *uuid.UUID         `json:"signedBy" db:"signed_by"`
	// SignedFilePath — путь файла на диске. Наружу не уходит: клиенту нужны имя,
	// тип и размер, а раскладку хранилища не показываем.
	SignedFilePath *string   `json:"-" db:"signed_file_path"`
	CreatedAt      time.Time `json:"createdAt" db:"created_at"`
}

// AssignEquipmentDTO — выдача оборудования.
type AssignEquipmentDTO struct {
	ID         uuid.UUID  `json:"id"`
	RealmID    uuid.UUID  `json:"realmId"`
	UserID     *uuid.UUID `json:"userId"`
	HolderName *string    `json:"holderName"`
	// RecipientName — снимок ФИО получателя для акта: выбранный из справочника
	// сотрудник или свободное ФИО внешнего. Приходит из формы (у клиента ФИО
	// получателя уже есть), чтобы акт не резолвил имя отдельным запросом.
	RecipientName *string `json:"recipientName"`
	// SiteID и LocationID — место единицы. Пусто в обоих полях = «единица не
	// переезжает»: место берётся у самой единицы. Указанное место важнее и
	// записывается как есть (выдача сразу на другой объект). LocationName
	// резолвится сервисом для снимка события, из запроса не приходит.
	SiteID       *uuid.UUID `json:"siteId"`
	LocationID   *uuid.UUID `json:"locationId"`
	LocationName string     `json:"-"`
	Comment      string     `json:"comment"`
	Force        bool       `json:"force"`
	SkipAct      bool       `json:"skipAct"`
	// SkipOperationTasks — не запускать правила автоматических задач после
	// выдачи. Импорт выставляет его: единица заводится как «в эксплуатации»
	// без реальной операции выдачи, и заявка «провести передачу в 1C:ERP» при
	// импорте не создаётся. Из HTTP-запроса поле не принимается (json:"-").
	SkipOperationTasks bool `json:"-"`
	// AssignedAt — момент выдачи из формы (RFC3339). nil = сейчас. Будущее
	// время отклоняется (EQ017): оформлять выдачу заранее нельзя, а задним
	// числом — можно, акт подписывают позже факта.
	AssignedAt *time.Time `json:"assignedAt"`
	// ReturnDueAt — ожидаемый срок возврата (RFC3339). nil = не задан (выдают и
	// бессрочно). Раньше момента выдачи быть не может (EQ019).
	ReturnDueAt *time.Time `json:"returnDueAt"`
	Actor       *Actor     `json:"-"`
}

// UnassignEquipmentDTO — возврат оборудования на склад/вместо хранения.
type UnassignEquipmentDTO struct {
	ID      uuid.UUID `json:"id"`
	RealmID uuid.UUID `json:"realmId"`
	// SiteID и LocationID — куда вернуть. Пусто в обоих полях = «дом»: место
	// последнего складского периода, а если его не было — текущее место единицы.
	SiteID     *uuid.UUID `json:"siteId"`
	LocationID *uuid.UUID `json:"locationId"`
	Comment    string     `json:"comment"`
	Actor      *Actor     `json:"-"`
}

// ChangeStatusDTO — смена статуса единицы.
type ChangeStatusDTO struct {
	ID      uuid.UUID       `json:"id"`
	RealmID uuid.UUID       `json:"realmId"`
	Status  EquipmentStatus `json:"status" binding:"required,enum"`
	Comment string          `json:"comment"`
	Actor   *Actor          `json:"-"`
}

// AddDefectDTO — фиксация дефекта единицы: описание неисправности и дата
// обнаружения. Статус переводится в «дефектное», списание — отдельное действие
// (WriteOff) и доступно только начальнику области.
type AddDefectDTO struct {
	ID      uuid.UUID `json:"id"`
	RealmID uuid.UUID `json:"realmId"`
	// Description — что именно сломалось. Обязательна: ради неё дефект и заводят.
	Description string `json:"description" binding:"required"`
	// FoundAt — когда дефект обнаружен (RFC3339). nil = сейчас. Хранится только
	// дата: время обнаружения никто не фиксирует, а момент записи даёт createdAt
	// самого события. Будущая дата отклоняется (EQ023).
	FoundAt *time.Time `json:"foundAt"`
	Actor   *Actor     `json:"-"`
}

// WriteOffEquipmentDTO — списание дефектной единицы. Доступно только начальнику
// области (realm supervisor).
type WriteOffEquipmentDTO struct {
	ID      uuid.UUID `json:"id"`
	RealmID uuid.UUID `json:"realmId"`
	Comment string    `json:"comment"`
	Actor   *Actor    `json:"-"`
}

// CreateQuantityEquipmentDTO — тело POST /equipment/quantity. Одинаковая
// позиция не создаёт новую карточку: количество добавляется к существующей.
// Остальные реквизиты при слитии игнорируются.
type CreateQuantityEquipmentDTO struct {
	RealmID        uuid.UUID       `json:"realmId"`
	TypeID         *uuid.UUID      `json:"typeId" binding:"required"`
	Name           string          `json:"name" binding:"required"`
	Vendor         string          `json:"vendor"`
	Model          string          `json:"model"`
	Specs          json.RawMessage `json:"specs"`
	Shop           *string         `json:"shop"`
	OrderNumber    *string         `json:"orderNumber"`
	SiteID         *uuid.UUID      `json:"siteId"`
	LocationID     *uuid.UUID      `json:"locationId"`
	PurchaseDate   *string         `json:"purchaseDate"`
	CommissionedAt *string         `json:"commissionedAt"`
	WarrantyUntil  *string         `json:"warrantyUntil"`
	Notes          string          `json:"notes"`
	Quantity       string          `json:"quantity" binding:"required"`
	Actor          *Actor          `json:"-"`
}

func (d *CreateQuantityEquipmentDTO) ToEquipmentDTO() *EquipmentDTO {
	return &EquipmentDTO{
		RealmID: d.RealmID, TypeID: d.TypeID, Name: d.Name, Vendor: d.Vendor, Model: d.Model,
		Specs: d.Specs, Shop: d.Shop, OrderNumber: d.OrderNumber, SiteID: d.SiteID,
		LocationID: d.LocationID, PurchaseDate: d.PurchaseDate, CommissionedAt: d.CommissionedAt,
		WarrantyUntil: d.WarrantyUntil, Notes: d.Notes, Status: EquipmentStatusInStock, Actor: d.Actor,
	}
}

// QuantityCreateResult — ответ создания количественной позиции. Merged=true
// означает, что новая карточка не создана, количество прибавлено к найденной.
type QuantityCreateResult struct {
	Equipment *Equipment `json:"equipment"`
	Merged    bool       `json:"merged"`
	// QuantityBefore — остаток до операции в режиме «установить остаток»;
	// наружу не уходит, нужен отчёту импорта (было → стало).
	QuantityBefore string `json:"-"`
}

// AddQuantityDTO — приход на существующую количественную карточку.
type AddQuantityDTO struct {
	ID       uuid.UUID `json:"id"`
	RealmID  uuid.UUID `json:"realmId"`
	Quantity string    `json:"quantity" binding:"required"`
	Reason   string    `json:"reason"`
	Actor    *Actor    `json:"-"`
}

// WriteOffQuantityDTO — списание количества. Причина обязательна: именно она
// заменяет проверку начальника области, которая есть у физического списания.
type WriteOffQuantityDTO struct {
	ID       uuid.UUID `json:"id"`
	RealmID  uuid.UUID `json:"realmId"`
	Quantity string    `json:"quantity" binding:"required"`
	Reason   string    `json:"reason" binding:"required"`
	Actor    *Actor    `json:"-"`
}

// EquipmentStockMovement — строка журнала прихода/списания количества.
// QuantityAfter — остаток сразу после операции (для сверки с карточкой).
type EquipmentStockMovement struct {
	ID            uuid.UUID                  `json:"id" db:"id"`
	RealmID       uuid.UUID                  `json:"-" db:"realm_id"`
	EquipmentID   uuid.UUID                  `json:"equipmentId" db:"equipment_id"`
	MovementType  EquipmentStockMovementType `json:"movementType" db:"movement_type"`
	Quantity      string                     `json:"quantity" db:"-"`
	QuantityMilli int64                      `json:"-" db:"quantity_milli"`
	QuantityAfter string                     `json:"quantityAfter" db:"-"`
	AfterMilli    int64                      `json:"-" db:"quantity_after_milli"`
	Reason        string                     `json:"reason" db:"reason"`
	CreatedBy     *uuid.UUID                 `json:"createdBy" db:"created_by"`
	UserName      string                     `json:"userName" db:"user_name"`
	CreatedAt     time.Time                  `json:"createdAt" db:"created_at"`
}

// EquipmentStockMovementType — направление движения количества.
type EquipmentStockMovementType string

const (
	EquipmentMovementIncome     EquipmentStockMovementType = "income"
	EquipmentMovementWriteOff   EquipmentStockMovementType = "write_off"
	EquipmentMovementAdjustment EquipmentStockMovementType = "adjustment"
)

func (m EquipmentStockMovementType) IsValid() bool {
	return m == EquipmentMovementIncome || m == EquipmentMovementWriteOff || m == EquipmentMovementAdjustment
}

// EquipmentStock — ответ GET /equipment/:id/stock. Отдельный DTO: партии и
// движения нельзя положить в models.Equipment (его читает RowToStructByName).
type EquipmentStock struct {
	EquipmentID uuid.UUID                 `json:"equipmentId"`
	Quantity    string                    `json:"quantity"`
	Unit        EquipmentUnit             `json:"unit"`
	Movements   []*EquipmentStockMovement `json:"movements"`
}

// ComponentOpItem — элемент операции с составом комплекта.
type ComponentOpItem struct {
	ComponentID uuid.UUID `json:"componentId"`
}

// KitCompositionOpDTO — добавление/удаление/замена состава логического комплекта.
type KitCompositionOpDTO struct {
	ID         uuid.UUID         `json:"id"`
	RealmID    uuid.UUID         `json:"realmId"`
	Components []ComponentOpItem `json:"components"`
	Reason     string            `json:"reason"`
	Actor      *Actor            `json:"-"`
}

// PhysicalComponentOpDTO — операция физического состава: прикрепить/открепить
// единицы (компоненты) к/от физического хоста — устройства или периферии
// (axis parent_id). Хост передаётся как ID операции (route :id): для прикрепления
// компоненты получают parent_id = хост, для открепления parent_id обнуляется.
// Операция — отдельная от Update единицы: событие журнала оборудования пишет
// операция (component_added/component_removed), а не апдейт через PUT.
type PhysicalComponentOpDTO struct {
	ID         uuid.UUID         `json:"id"`
	RealmID    uuid.UUID         `json:"realmId"`
	Components []ComponentOpItem `json:"components"`
	Reason     string            `json:"reason"`
	Actor      *Actor            `json:"-"`
}

// EquipmentActDTO — создание акта вручную.
type EquipmentActDTO struct {
	ID              uuid.UUID  `json:"id"`
	RealmID         uuid.UUID  `json:"realmId"`
	KitEquipmentID  *uuid.UUID `json:"kitEquipmentId"`
	RecipientUserID *uuid.UUID `json:"recipientUserId"`
	RecipientName   *string    `json:"recipientName"`
	SiteID          *uuid.UUID `json:"siteId"`
	LocationID      *uuid.UUID `json:"locationId"`
	LocationName    string     `json:"-"`
	Comment         string     `json:"comment"`
	// IssuedAt — момент акта из формы выдачи (RFC3339), nil = сейчас.
	// Внутреннее поле: наружу через этот DTO не уходит, поэтому json "-".
	IssuedAt *time.Time `json:"-"`
	Actor    *Actor     `json:"-"`
}

// GetEquipmentActByIDDTO — запрос акта по ID.
type GetEquipmentActByIDDTO struct {
	ID      uuid.UUID `json:"id"`
	RealmID uuid.UUID `json:"realmId"`
}

// SignEquipmentActDTO — загрузка подписанного акта (скан/фото с телефона).
type SignEquipmentActDTO struct {
	ID       uuid.UUID
	RealmID  uuid.UUID
	FileName string
	FileSize int64
	MimeType string
	// FilePath заполняет сервис после сохранения файла на диск.
	FilePath string
	File     io.Reader
	Actor    *Actor
}

// EquipmentActDocument — сформированный docx акта: имя файла для
// Content-Disposition и готовое содержимое. Собирается по запросу из снимка
// состава, поэтому на диске не хранится.
type EquipmentActDocument struct {
	FileName string
	Content  []byte
}

// EquipmentActsFilter — фильтр списка актов.
type EquipmentActsFilter struct {
	RealmID uuid.UUID `json:"realmId"`
	// KitID — акты конкретного комплекта.
	KitID *uuid.UUID `form:"kitId,parser=encoding.TextUnmarshaler" json:"kitId"`
	// EquipmentID — акты единицы: и те, где она комплект, и те, где она позиция
	// состава. Фильтр серверный: тянуть весь список реалма ради одной карточки
	// нельзя — за пагинацией его не видно.
	EquipmentID *uuid.UUID `form:"equipmentId,parser=encoding.TextUnmarshaler" json:"equipmentId"`
	Limit       int        `form:"limit" json:"limit"`
	Offset      int        `form:"offset" json:"offset"`
}

// EquipmentEventsFilter — пагинация журнала событий единицы.
type EquipmentEventsFilter struct {
	Limit  int `form:"limit" json:"limit"`
	Offset int `form:"offset" json:"offset"`
}

// EquipmentShort — сокращённое представление оборудования.
type EquipmentShort struct {
	ID   uuid.UUID `json:"id" db:"id"`
	Name string    `json:"name" db:"name"`
}

// EquipmentPeriodicTaskBaseMode — от чего считать следующий запуск шаблона.
// plan — от планового расписания (прежнее поведение), completion — от даты
// выполнения созданной заявки.
type EquipmentPeriodicTaskBaseMode string

const (
	PeriodicBasePlan       EquipmentPeriodicTaskBaseMode = "plan"
	PeriodicBaseCompletion EquipmentPeriodicTaskBaseMode = "completion"
)

// IsValid сообщает, что режим расчёта известен (пустая строка трактуется как plan).
func (m EquipmentPeriodicTaskBaseMode) IsValid() bool {
	return m == "" || m == PeriodicBasePlan || m == PeriodicBaseCompletion
}

// EquipmentTypePeriodicTask — шаблон периодической задачи для типа оборудования.
// Определяет, какие заявки создавать автоматически для единиц этого типа.
// Период задаётся отдельно для каждого типа: годы/месяцы/дни (хотя бы один > 0).
// Старт задачи — дата выдачи единицы + период; у единиц без выдачи первый старт
// вручную (цепочка создаётся ручным запуском).
type EquipmentTypePeriodicTask struct {
	ID                     uuid.UUID                     `json:"id" db:"id"`
	RealmID                uuid.UUID                     `json:"realmId" db:"realm_id"`
	EquipmentTypeID        uuid.UUID                     `json:"equipmentTypeId" db:"equipment_type_id"`
	Title                  string                        `json:"title" db:"title"`
	Description            string                        `json:"description" db:"description"`
	PeriodYears            int                           `json:"periodYears" db:"period_years"`
	PeriodMonths           int                           `json:"periodMonths" db:"period_months"`
	PeriodDays             int                           `json:"periodDays" db:"period_days"`
	CategoryID             uuid.UUID                     `json:"categoryId" db:"category_id"`
	SiteID                 *uuid.UUID                    `json:"siteId,omitempty" db:"site_id"`
	Priority               string                        `json:"priority" db:"priority"`
	BaseMode               EquipmentPeriodicTaskBaseMode `json:"baseMode" db:"base_mode"`
	CreateAheadDays        int                           `json:"createAheadDays" db:"create_ahead_days"`
	AutoStartOnFirstAssign bool                          `json:"autoStartOnFirstAssign" db:"auto_start_on_first_assign"`
	Enabled                bool                          `json:"enabled" db:"enabled"`
	CreatedAt              time.Time                     `json:"createdAt" db:"created_at"`
	UpdatedAt              time.Time                     `json:"updatedAt" db:"updated_at"`
	// CreatedBy — автор шаблона (кто создал правило; заявки порождаются от него).
	// NULL — шаблон, созданный до появления колонки (старые записи): они не должны
	// стартовать автоматически, требуют ручного запуска.
	CreatedBy *uuid.UUID `json:"createdBy,omitempty" db:"created_by"`

	// Резолвленные подписи (заполняются при чтении)
	EquipmentTypeName string `json:"equipmentTypeName" db:"type_name"`
	CategoryName      string `json:"categoryName" db:"category_name"`
	SiteName          string `json:"siteName,omitempty" db:"site_name"`
}

// EquipmentTypePeriodicTaskDTO — создание/правка шаблона периодической задачи.
// CreatedBy не приходит от клиента (json:"-") и проставляется хендлером из
// авторизованного пользователя; при обновлении сохраняется прежний автор.
type EquipmentTypePeriodicTaskDTO struct {
	ID                     *uuid.UUID                    `json:"id" db:"id"`
	RealmID                uuid.UUID                     `json:"realmId" db:"realm_id"`
	EquipmentTypeID        uuid.UUID                     `json:"equipmentTypeId" validate:"required" db:"equipment_type_id"`
	Title                  string                        `json:"title" validate:"required" db:"title"`
	Description            string                        `json:"description" db:"description"`
	PeriodYears            int                           `json:"periodYears" db:"period_years"`
	PeriodMonths           int                           `json:"periodMonths" db:"period_months"`
	PeriodDays             int                           `json:"periodDays" db:"period_days"`
	CategoryID             uuid.UUID                     `json:"categoryId" validate:"required" db:"category_id"`
	SiteID                 *uuid.UUID                    `json:"siteId,omitempty" db:"site_id"`
	Priority               string                        `json:"priority" db:"priority"`
	BaseMode               EquipmentPeriodicTaskBaseMode `json:"baseMode" db:"base_mode"`
	CreateAheadDays        int                           `json:"createAheadDays" db:"create_ahead_days"`
	AutoStartOnFirstAssign bool                          `json:"autoStartOnFirstAssign" db:"auto_start_on_first_assign"`
	Enabled                bool                          `json:"enabled" db:"enabled"`
	CreatedBy              *uuid.UUID                    `json:"-"`
}

// DelEquipmentTypePeriodicTaskDTO — удаление шаблона.
type DelEquipmentTypePeriodicTaskDTO struct {
	ID      uuid.UUID `json:"id" db:"id"`
	RealmID uuid.UUID `json:"realmId" db:"realm_id"`
}

// EquipmentPeriodicTaskInstanceStatus — статус экземпляра периодической задачи.
type EquipmentPeriodicTaskInstanceStatus string

const (
	TaskInstancePending   EquipmentPeriodicTaskInstanceStatus = "pending"
	TaskInstanceCreated   EquipmentPeriodicTaskInstanceStatus = "created"
	TaskInstanceCancelled EquipmentPeriodicTaskInstanceStatus = "cancelled"
)

// EquipmentPeriodicTaskInstance — экземпляр периодической задачи.
// pending: scheduled_at — когда создать заявку (после предыдущего запуска);
// created: ticket_id — созданная заявка, next_scheduled_at — следующий старт.
type EquipmentPeriodicTaskInstance struct {
	ID               uuid.UUID                           `json:"id" db:"id"`
	RealmID          uuid.UUID                           `json:"realmId" db:"realm_id"`
	TemplateID       uuid.UUID                           `json:"templateId" db:"template_id"`
	EquipmentID      uuid.UUID                           `json:"equipmentId" db:"equipment_id"`
	TicketID         *uuid.UUID                          `json:"ticketId,omitempty" db:"ticket_id"`
	Status           EquipmentPeriodicTaskInstanceStatus `json:"status" db:"status"`
	ScheduledAt      time.Time                           `json:"scheduledAt" db:"scheduled_at"`
	CreatedAt        *time.Time                          `json:"createdAt,omitempty" db:"created_at"`
	NextScheduledAt  *time.Time                          `json:"nextScheduledAt,omitempty" db:"next_scheduled_at"`
	LastAssignmentID *uuid.UUID                          `json:"lastAssignmentId,omitempty" db:"last_assignment_id"`
	CreatedBy        *uuid.UUID                          `json:"createdBy,omitempty" db:"created_by"`

	// Резолвенные подписи
	EquipmentName string `json:"equipmentName" db:"equipment_name"`
	TicketTitle   string `json:"ticketTitle,omitempty" db:"ticket_title"`
	TicketNumber  int    `json:"ticketNumber,omitempty" db:"ticket_number"`
}

// GetEquipmentPeriodicTaskInstancesFilter — фильтр списка экземпляров.
type GetEquipmentPeriodicTaskInstancesFilter struct {
	RealmID     uuid.UUID  `json:"realmId" db:"realm_id"`
	TemplateID  *uuid.UUID `json:"templateId,omitempty" db:"template_id"`
	EquipmentID *uuid.UUID `json:"equipmentId,omitempty" db:"equipment_id"`
	Status      *string    `json:"status,omitempty" db:"status"`
	Limit       int        `json:"limit" form:"limit"`
	Offset      int        `json:"offset" form:"offset"`
}

// ManualPeriodicTaskRunDTO — ручной запуск периодической задачи.
type ManualPeriodicTaskRunDTO struct {
	RealmID     uuid.UUID `json:"realmId" validate:"required"`
	TemplateID  uuid.UUID `json:"templateId" validate:"required"`
	EquipmentID uuid.UUID `json:"equipmentId" validate:"required"`
	// ShiftNext — сдвинуть ли следующий старт на период от текущей даты.
	// Запуск всегда создаёт заявку сейчас; shift влияет только на цепочку
	// следующих запусков: true — pending перепланируется на now + период,
	// false — pending остаётся на исходном расписании (или создаётся на now+period,
	// если pending нет).
	ShiftNext bool `json:"shiftNext"`
}

// ===== Правила автоматических задач после операций с оборудованием =====

// EquipmentOperation — операция/событие с единицей, после которого могут
// запускаться автоматические задачи.
type EquipmentOperation string

const (
	EquipmentOperationAssign              EquipmentOperation = "assign"
	EquipmentOperationUnassign            EquipmentOperation = "unassign"
	EquipmentOperationServiceLifeExpiring EquipmentOperation = "service_life_expiring"
	EquipmentOperationReturnDueExpiring   EquipmentOperation = "return_due_expiring"
)

func (o EquipmentOperation) IsValid() bool {
	return o == EquipmentOperationAssign ||
		o == EquipmentOperationUnassign ||
		o == EquipmentOperationServiceLifeExpiring ||
		o == EquipmentOperationReturnDueExpiring
}

// EquipmentOperationAction — действие правила. Пока одно: создать заявку;
// CHECK в БД и этот enum оставляют место для будущих действий.
type EquipmentOperationAction string

const EquipmentActionCreateTicket EquipmentOperationAction = "create_ticket"

func (a EquipmentOperationAction) IsValid() bool {
	return a == EquipmentActionCreateTicket
}

// EquipmentOperationTask — правило автоматической задачи оборудования.
// Площадка заявки не настраивается: она всегда берётся у самой единицы, а
// группа — у категории (categories.group_id), как при обычном создании заявки.
type EquipmentOperationTask struct {
	ID          uuid.UUID                `json:"id" db:"id"`
	RealmID     uuid.UUID                `json:"realmId" db:"realm_id"`
	Name        string                   `json:"name" db:"name"`
	Operation   EquipmentOperation       `json:"operation" db:"operation"`
	Action      EquipmentOperationAction `json:"action" db:"action"`
	Title       string                   `json:"title" db:"title"`
	Description string                   `json:"description" db:"description"`
	CategoryID  uuid.UUID                `json:"categoryId" db:"category_id"`
	Priority    string                   `json:"priority" db:"priority"`
	// DaysBefore — за сколько дней до события срабатывать (для time-based операций,
	// например окончания срока эксплуатации). Для assign/unassign игнорируется.
	DaysBefore int       `json:"daysBefore" db:"days_before"`
	Enabled    bool      `json:"enabled" db:"enabled"`
	CreatedAt  time.Time `json:"createdAt" db:"created_at"`
	UpdatedAt  time.Time `json:"updatedAt" db:"updated_at"`
	// Резолвленные подписи для списка.
	CategoryName string `json:"categoryName" db:"category_name"`
	GroupName    string `json:"groupName" db:"group_name"`
}

// EquipmentOperationTaskDTO — создание/правка правила. RealmID проставляется
// хендлером из заголовка, а не принимается от клиента.
type EquipmentOperationTaskDTO struct {
	ID          *uuid.UUID               `json:"id" db:"id"`
	RealmID     uuid.UUID                `json:"realmId" db:"realm_id"`
	Name        string                   `json:"name" validate:"required" db:"name"`
	Operation   EquipmentOperation       `json:"operation" validate:"required" db:"operation"`
	Action      EquipmentOperationAction `json:"action" db:"action"`
	Title       string                   `json:"title" db:"title"`
	Description string                   `json:"description" db:"description"`
	CategoryID  uuid.UUID                `json:"categoryId" validate:"required" db:"category_id"`
	Priority    string                   `json:"priority" db:"priority"`
	DaysBefore  int                      `json:"daysBefore" db:"days_before"`
	Enabled     bool                     `json:"enabled" db:"enabled"`
}

// DelEquipmentOperationTaskDTO — удаление правила.
type DelEquipmentOperationTaskDTO struct {
	ID      uuid.UUID `json:"id" db:"id"`
	RealmID uuid.UUID `json:"realmId" db:"realm_id"`
}
