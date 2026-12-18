package models

import (
	"time"

	"github.com/goccy/go-json"
	"github.com/google/uuid"
)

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
	// RecipientDepartmentName — снимок названия отдела получателя на момент
	// выдачи (для печатного акта).
	RecipientDepartmentName *string         `json:"recipientDepartmentName" db:"recipient_department_name"`
	SiteID                  *uuid.UUID      `json:"siteId" db:"site_id"`
	LocationID              *uuid.UUID      `json:"locationId" db:"location_id"`
	LocationName            string          `json:"locationName" db:"location_name"`
	IssuedBy                *uuid.UUID      `json:"issuedBy" db:"issued_by"`
	IssuedAt                time.Time       `json:"issuedAt" db:"issued_at"`
	Content                 json.RawMessage `json:"content" db:"content"`
	Comment                 string          `json:"comment" db:"comment"`
	SignedFileName          *string         `json:"signedFileName" db:"signed_file_name"`
	SignedMimeType          *string         `json:"signedMimeType" db:"signed_mime_type"`
	SignedFileSize          *int64          `json:"signedFileSize" db:"signed_file_size"`
	SignedAt                *time.Time      `json:"signedAt" db:"signed_at"`
	SignedBy                *uuid.UUID      `json:"signedBy" db:"signed_by"`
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
	// DepartmentID — отдел держателя (снимок на выдаче); nil при системном
	// держателе = подставить отдел пользователя на бэкенде.
	DepartmentID *uuid.UUID `json:"departmentId"`
	// RecipientDepartmentName — снимок названия отдела получателя для акта.
	RecipientDepartmentName *string `json:"recipientDepartmentName"`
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
