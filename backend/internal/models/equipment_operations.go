package models

import (
	"time"

	"github.com/google/uuid"
)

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
	DaysBefore int `json:"daysBefore" db:"days_before"`
	// DueDays — срок выполнения создаваемой заявки в днях от даты её создания;
	// 0 — без срока.
	DueDays   int       `json:"dueDays" db:"due_days"`
	Enabled   bool      `json:"enabled" db:"enabled"`
	CreatedAt time.Time `json:"createdAt" db:"created_at"`
	UpdatedAt time.Time `json:"updatedAt" db:"updated_at"`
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
	DueDays     int                      `json:"dueDays" db:"due_days"`
	Enabled     bool                     `json:"enabled" db:"enabled"`
}

// DelEquipmentOperationTaskDTO — удаление правила.
type DelEquipmentOperationTaskDTO struct {
	ID      uuid.UUID `json:"id" db:"id"`
	RealmID uuid.UUID `json:"realmId" db:"realm_id"`
}
