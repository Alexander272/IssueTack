package services

import (
	"github.com/Alexander272/IssueTrack/backend/internal/config"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/Alexander272/IssueTrack/backend/internal/services/calendar"
	"github.com/Alexander272/IssueTrack/backend/internal/services/equipment"
	"github.com/Alexander272/IssueTrack/backend/internal/services/users"
	"github.com/Alexander272/IssueTrack/backend/internal/services/txmanager"
)

// Алиасы домена оборудования. Реализация вынесена в services/equipment,
// корневой пакет хранит совместимые имена для scheduler/services wiring.
// Убираются после переноса оставшихся потребителей.
type (
	Equipment                    = equipment.Equipment
	EquipmentService             = equipment.EquipmentService
	EquipmentDeps                = equipment.EquipmentDeps
	EquipmentAccessChecker       = equipment.EquipmentAccessChecker
	TicketCreator                = equipment.TicketCreator
	EquipmentImportService       = equipment.EquipmentImportService
	EquipmentImportDeps          = equipment.EquipmentImportDeps
	EquipmentPeriodicTaskService = equipment.EquipmentPeriodicTaskService
	EquipmentPeriodicTaskDeps    = equipment.EquipmentPeriodicTaskDeps
	PeriodicTaskStarter          = equipment.PeriodicTaskStarter
	EquipmentOperationTaskService = equipment.EquipmentOperationTaskService
	OperationTaskRunner          = equipment.OperationTaskRunner
	EquipmentDueReturns          = equipment.EquipmentDueReturns
	EquipmentServiceLifeRepo     = equipment.EquipmentServiceLifeRepo
	EquipmentReturnReminder      = equipment.ReturnReminder
	EquipmentReturnReminderDeps  = equipment.ReturnReminderDeps
	EquipmentServiceLifeReminder = equipment.ServiceLifeReminder
	EquipmentServiceLifeReminderDeps = equipment.ServiceLifeReminderDeps
)

func NewEquipmentService(deps *EquipmentDeps) *EquipmentService {
	return equipment.NewEquipmentService(deps)
}

func NewEquipmentImportService(deps *EquipmentImportDeps) *EquipmentImportService {
	return equipment.NewEquipmentImportService(deps)
}

func NewEquipmentPeriodicTaskService(deps *EquipmentPeriodicTaskDeps) *EquipmentPeriodicTaskService {
	return equipment.NewEquipmentPeriodicTaskService(deps)
}

func NewEquipmentOperationTaskService(repo repository.Equipment, tm txmanager.Manager, tickets TicketCreator) *EquipmentOperationTaskService {
	return equipment.NewEquipmentOperationTaskService(repo, tm, tickets)
}

func NewEquipmentReturnReminder(deps *EquipmentReturnReminderDeps) *EquipmentReturnReminder {
	return equipment.NewReturnReminder(deps)
}

func NewEquipmentServiceLifeReminder(deps *EquipmentServiceLifeReminderDeps) *EquipmentServiceLifeReminder {
	return equipment.NewServiceLifeReminder(deps)
}

// Убедимся, что локальный интерфейс отправителя оборудования совместим с MM-отправителем.
var _ equipment.MattermostSender = (MattermostSender)(nil)

// Для использования в существующих тестах/сигнатурах корня.
var _ = users.Users(nil)
var _ = calendar.WorkCalendar(nil)
var _ = config.EquipmentConfig{}
