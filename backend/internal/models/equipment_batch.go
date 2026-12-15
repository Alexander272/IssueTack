package models

// EquipmentBatchCreateDTO — пакетное создание одинаковых единиц: общие поля
// формы плюс серийные номера (по одному на единицу; сканер штрихкода добавляет
// каждый своим Enter). Если серийники не указаны, Count задаёт, сколько
// единиц без серийников создать. Серийники игнорируются: каждый задаётся
// списком (поле SerialNumber основной формы в пакетном режиме не используется).
type EquipmentBatchCreateDTO struct {
	CreateEquipmentDTO
	// Serials — серийные номера, по одному на создаваемую единицу.
	Serials []string `json:"serials"`
	// Count — сколько единиц создать без серийных номеров (когда Serials пуст).
	Count int `json:"count"`
}

// EquipmentBatchFailure — отказ одной единицы пакетного создания.
type EquipmentBatchFailure struct {
	// Index — позиция в списке серийников (или порядковый номер в Count-режиме), с 0.
	Index int `json:"index"`
	// Serial — серийный номер, который не удалось создать (пусто в Count-режиме).
	Serial string `json:"serial"`
	// Error — человекочитаемая причина отказа.
	Error string `json:"error"`
}

// EquipmentBatchCreateResult — итог пакетного создания: созданные единицы
// (с присвоенными инвентарными номерами) и отказы по серийникам. Оба списка
// всегда массивы.
type EquipmentBatchCreateResult struct {
	Created []*Equipment             `json:"created"`
	Failed  []*EquipmentBatchFailure `json:"failed"`
}
