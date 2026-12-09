package services

import (
	"reflect"
	"context"
	"testing"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/config"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/stretchr/testify/require"
)

// TestNewServices_WiresDependencies проверяет не отдельные конструкторы, а
// реальную сборку композиционного корня: NewServices должен собрать тикеты
// раньше оборудования, передать зависимости конструкторами и подключить
// обратный хук tickets.periodicHook тем же экземпляром сервиса периодических
// задач. Именно этот хук остался единственным сеттером, поэтому его проверка
// важнее остальных.
//
// Тест интеграционный: NewPermissionService синхронизирует справочник прав, а
// Casbin-адаптер читает политики из PostgreSQL, поэтому без TEST_DATABASE_URL он
// пропускается (как и остальные *_it_test.go).

func ticketField[T any](t *testing.T, obj any, name string) T {
	t.Helper()
	v := reflect.ValueOf(obj)
	if v.Kind() == reflect.Pointer {
		v = v.Elem()
	}
	f := v.FieldByName(name)
	require.True(t, f.IsValid(), "field %s not found", name)
	return f.Interface().(T)
}
func TestNewServices_WiresDependencies(t *testing.T) {
	pool := stockItPool(t)

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	conf := &config.Config{}
	conf.Casbin.ModelPath = "../../configs/privacy.conf"
	conf.Tickets.WorkingHours = config.WorkingHoursConfig{Start: "08:00", End: "18:00", Timezone: "UTC"}
	conf.Http.BaseURL = "http://localhost"
	conf.FileServer.UploadDir = t.TempDir()
	conf.Auth.AccessTokenTTL = time.Hour

	svc := NewServices(&Deps{
		Ctx:  ctx,
		Conf: conf,
		Repo: repository.NewRepository(pool, nil, conf.Auth),
	})
	// Casbin-сервис держит горутину прослушивания событий политик. Тип конкретного
	// сервиса живёт теперь в authz и не экспортирован, поэтому закрываем через
	// минимальный интерфейс.
	t.Cleanup(func() { svc.AccessPolicies.(interface{ Close() }).Close() })

	tickets := svc.Tickets.(*TicketService)
	periodic := svc.EquipmentPeriodicTasks
	equipment := svc.Equipment.(*EquipmentService)
	importer := svc.EquipmentImport
	scheduler := svc.Scheduler.(*SchedulerService)

	// Хук завершения заявки: tickets → periodic, единственный оставшийся сеттер.
	require.Same(t, periodic, ticketField[any](t, tickets, "periodicHook"))
	require.Same(t, svc.Tickets, ticketField[any](t, periodic, "tickets"))

	// Оборудование собрано конструктором, а не поздними сеттерами.
	require.Same(t, svc.Tickets, ticketField[any](t, equipment, "tickets"))
	// access у оборудования — это TicketAccessService (IsRealmSupervisor), тот же,
	// что у TicketService, а не AccessPolicies (Casbin).
	require.Same(t, ticketField[any](t, tickets, "access"), ticketField[any](t, equipment, "access"))
	require.Same(t, periodic, equipment.periodicStarter)
	require.Same(t, svc.EquipmentOperationTasks, equipment.operationTasks)
	require.NotNil(t, equipment.locations)

	// Импорт и планировщик получили те же зависимости, что и остальные сервисы.
	require.NotNil(t, importer.locations)
	require.Same(t, periodic.workingHours, scheduler.workingHours)
	require.True(t, scheduler.workingHours.Enabled())
}
