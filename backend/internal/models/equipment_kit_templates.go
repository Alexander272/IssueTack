package models

import (
	"time"

	"github.com/google/uuid"
)

// OpenComponentsDTO — параметры добавления состава в рамках транзакции. Один
// набор правил на два входа: Create (стартовый состав) и AddComponents.
type OpenComponentsDTO struct {
	RealmID    uuid.UUID
	KitID      uuid.UUID
	Components []ComponentOpItem
	Reason     string
	// StartedAt — бизнес-дата открытия членства (kit_compositions.started_at).
	// Ноль — момент вызова openComponents.
	StartedAt time.Time
	Actor     *Actor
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
	// DepartmentID/DepartmentName — отдел держателя на момент выдачи (снимок):
	// для системного пользователя сервис подставляет его отдел, для свободного
	// ФИО отдел выбирается в форме. DepartmentName резолвит SQL.
	DepartmentID   *uuid.UUID `json:"departmentId" db:"department_id"`
	DepartmentName string     `json:"departmentName" db:"department_name"`
	SiteName       string     `json:"siteName" db:"site_name"`
	AssignedByName string     `json:"assignedByName" db:"assigned_by_name"`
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
