package models

import (
	"github.com/google/uuid"
)

// GlobalSearchResults — результат глобального поиска (Ctrl+K): компактные
// карточки сущностей трёх реестров. Списки всегда инициализированы (не null).
type GlobalSearchResults struct {
	Tickets   []*SearchTicketResult    `json:"tickets"`
	Equipment []*SearchEquipmentResult `json:"equipment"`
	People    []*SearchPersonResult    `json:"people"`
}

// SearchTicketResult — заявка в глобальном поиске: переход по id на карточку.
type SearchTicketResult struct {
	ID     uuid.UUID    `json:"id"`
	Number *int         `json:"number"`
	Title  string       `json:"title"`
	Status TicketStatus `json:"status"`
}

// SearchEquipmentResult — единица в глобальном поиске: переход по id
// открывает карточку единицы (deep-link модалки).
type SearchEquipmentResult struct {
	ID              uuid.UUID       `json:"id"`
	Name            string          `json:"name"`
	InventoryNumber *string         `json:"inventoryNumber"`
	SerialNumber    *string         `json:"serialNumber"`
	Status          EquipmentStatus `json:"status"`
	Holder          string          `json:"holder"`
}

// SearchPersonResult — человек в глобальном поиске: переход ведёт к списку
// заявок, где он исполнитель.
type SearchPersonResult struct {
	ID       uuid.UUID `json:"id"`
	Label    string    `json:"label"`
	Username string    `json:"username"`
}
