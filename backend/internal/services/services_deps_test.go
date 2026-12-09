package services

import (
	"context"
	"testing"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/config"
	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/services/calendar"
	"github.com/Alexander272/IssueTrack/backend/internal/services/mocks"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// fakePeriodicStarter и fakeOperationRunner — минимальные реализации узких
// интерфейсов оборудования для проверки конструкторной проводки.
type fakePeriodicStarter struct{ calls int }

func (f *fakePeriodicStarter) StartPeriodicTasksForAssignment(context.Context, uuid.UUID, uuid.UUID, time.Time) error {
	f.calls++
	return nil
}

type fakeOperationRunner struct{ calls int }

func (f *fakeOperationRunner) RunForOperation(context.Context, models.EquipmentOperation, uuid.UUID, uuid.UUID, *models.Actor) bool {
	f.calls++
	return false
}

// TestEquipmentConstructors_SetDependencies закрепляет переход оборудования на
// конструкторную инъекцию: все обязательные зависимости должны попадать в сервис
// из Deps, а не оставаться nil до позднего сеттера. Единственный оставшийся
// сеттер — tickets.SetPeriodicCompletionHook (разрыв цикла), он проверяется здесь же.
func TestEquipmentConstructors_SetDependencies(t *testing.T) {
	repo := &fakeAssignRepo{unit: &models.Equipment{}}
	tx := &mocks.MockTransactionManager{}
	conf := &config.FileServerConfig{}
	erp := erpTestConfig()
	tickets := &fakeTicketCreator{}
	access := &fakeRealmSupervisor{}
	starter := &fakePeriodicStarter{}
	operations := &fakeOperationRunner{}
	locations := newFakeSiteLocations()
	categories := &mocks.FakeCategoriesSvc{}
	users := new(mocks.MockUserService)
	workingHours := calendar.NewWorkingHours(config.WorkingHoursConfig{Start: "08:00", End: "18:00", Timezone: "UTC"})

	periodic := NewEquipmentPeriodicTaskService(&EquipmentPeriodicTaskDeps{
		Repo:         repo,
		TxManager:    tx,
		Tickets:      tickets,
		Categories:   categories,
		Users:        users,
		WorkingHours: workingHours,
	})
	require.Same(t, repo, periodic.repo)
	require.Same(t, tx, periodic.tm)
	require.Same(t, tickets, periodic.tickets)
	require.Same(t, categories, periodic.categories)
	require.Same(t, users, periodic.users)
	require.Same(t, workingHours, periodic.workingHours)

	operation := NewEquipmentOperationTaskService(repo, tx, tickets)
	require.Same(t, repo, operation.repo)
	require.Same(t, tx, operation.tm)
	require.Same(t, tickets, operation.tickets)

	equipment := NewEquipmentService(&EquipmentDeps{
		Repo:            repo,
		TxManager:       tx,
		Conf:            conf,
		ERPConfig:       erp,
		Tickets:         tickets,
		Access:          access,
		PeriodicStarter: starter,
		OperationTasks:  operations,
		Locations:       locations,
	})
	require.Same(t, repo, equipment.repo)
	require.Same(t, tx, equipment.tm)
	require.Same(t, conf, equipment.conf)
	require.Equal(t, erp, equipment.erpConf)
	require.Same(t, tickets, equipment.tickets)
	require.Same(t, access, equipment.access)
	require.Same(t, starter, equipment.periodicStarter)
	require.Same(t, operations, equipment.operationTasks)
	require.Same(t, locations, equipment.locations)

	importer := NewEquipmentImportService(&EquipmentImportDeps{
		Equipment: equipment,
		Sites:     &fakeImportSitesRepo{},
		Users:     &fakeImportUsersRepo{},
		Locations: locations,
	})
	require.Same(t, equipment, importer.equipment)
	require.Same(t, locations, importer.locations)

	ticketSvc := &TicketService{}
	// Единственный допустимый сеттер: разрыв цикла tickets -> equipment -> tickets.
	// Повторный вызов не должен паниковать (позднее связывание).
	ticketSvc.SetPeriodicCompletionHook(periodic)
	ticketSvc.SetPeriodicCompletionHook(periodic)
}
