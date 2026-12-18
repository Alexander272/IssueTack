package models

import (
	"io"
	"time"

	"github.com/goccy/go-json"
	"github.com/google/uuid"
)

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
	// InstalledAt — бизнес-дата добавления в состав (бэкдейт разрешён, будущее
	// — нет; раньше closed ended_at предыдущего членства — нет). nil =
	// момент операции. Пишется в kit_compositions.started_at и является якорем
	// первого запуска install-цепочки периодических задач. Только AddComponents.
	InstalledAt *time.Time `json:"installedAt,omitempty"`
	Actor       *Actor     `json:"-"`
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
	// InstalledAt — бизнес-дата установки из формы (бэкдейт разрешён, будущее
	// — нет). nil = момент операции. Используется только AttachComponents:
	// от неё считается первый запуск install-цепочки периодических задач.
	InstalledAt *time.Time `json:"installedAt,omitempty"`
	Actor       *Actor     `json:"-"`
}

// EquipmentActDTO — создание акта вручную.
type EquipmentActDTO struct {
	ID                      uuid.UUID  `json:"id"`
	RealmID                 uuid.UUID  `json:"realmId"`
	KitEquipmentID          *uuid.UUID `json:"kitEquipmentId"`
	RecipientUserID         *uuid.UUID `json:"recipientUserId"`
	RecipientName           *string    `json:"recipientName"`
	RecipientDepartmentName *string    `json:"recipientDepartmentName"`
	SiteID                  *uuid.UUID `json:"siteId"`
	LocationID              *uuid.UUID `json:"locationId"`
	LocationName            string     `json:"-"`
	Comment                 string     `json:"comment"`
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
