package models

import (
	"time"

	"github.com/goccy/go-json"
	"github.com/google/uuid"
)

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
	QuantityTracked bool `json:"quantityTracked" db:"quantity_tracked"`
	// ShowInLicenseList — единицы этого типа выводятся в выборе оборудования
	// при выдаче/переносе лицензии. Дефолт false: лицензии ставятся на
	// единицы лишь немногих типов, остальные в лицензионные списки не
	// попадают, пока тип явно не включат. На реестр оборудования не влияет:
	// только лицензионные селекты фильтруются по этому флагу.
	ShowInLicenseList bool          `json:"showInLicenseList" db:"show_in_license_list"`
	Unit              EquipmentUnit `json:"unit" db:"unit"`
	SortOrder         int           `json:"sortOrder" db:"sort_order"`
	CreatedAt         time.Time     `json:"createdAt" db:"created_at"`
	UpdatedAt         time.Time     `json:"updatedAt" db:"updated_at"`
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
	Icon            string `json:"icon" db:"icon"`
	QuantityTracked bool   `json:"quantityTracked" db:"quantity_tracked"`
	// ShowInLicenseList — указатель, чтобы различать «не прислано» и false:
	// на создании не присланное = скрыто (дефолт колонки false), на правке =
	// не менять. Сервис нормализует nil перед записью.
	ShowInLicenseList *bool         `json:"showInLicenseList" db:"show_in_license_list"`
	Unit              EquipmentUnit `json:"unit" db:"unit" binding:"omitempty,enum"`
	SortOrder         int           `json:"sortOrder" db:"sort_order"`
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
	// HolderDepartmentName — отдел текущего системного держателя (резолвится SQL
	// по users.department_id). Для свободного ФИО пуст: отдел такого держателя
	// хранится снимком в открытой выдаче.
	HolderDepartmentName string `json:"holderDepartmentName" db:"holder_department_name"`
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
	// WarrantyWithinDays — «гарантия истекает в ближайшие N дней» (только будущие
	// даты): ведомость к ремонту по гарантии/закупке. С заданным фильтром
	// репозиторий сортирует по warranty_until по возрастанию.
	WarrantyWithinDays *int `form:"warrantyWithinDays" json:"warrantyWithinDays" binding:"omitempty,min=1,max=3650"`
	// ExcludeKits — исключить комплекты из выборки. Заявки заводятся на
	// конкретную единицу оборудования, а не на логический комплект, поэтому
	// при подборе оборудования для заявки комплекты не нужны.
	ExcludeKits bool `form:"excludeKits" json:"excludeKits"`
	// LicenseList — только единицы для лицензионных селектов (выдача/перенос):
	// типы с show_in_license_list=true плюс единицы без типа (комплекты).
	// Раньше этот срез делал клиент по первым 200 единицам общего списка.
	LicenseList bool `form:"licenseList" json:"licenseList"`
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

// EquipmentShort — сокращённое представление оборудования.
type EquipmentShort struct {
	ID   uuid.UUID `json:"id" db:"id"`
	Name string    `json:"name" db:"name"`
}
