package services

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/config"
	"github.com/Alexander272/IssueTrack/backend/internal/migrate"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/Alexander272/IssueTrack/backend/internal/services/equipment"
	"github.com/Alexander272/IssueTrack/backend/internal/services/scheduler"
	"github.com/Alexander272/IssueTrack/backend/internal/services/tickets"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

// Убеждаемся, что локальный интерфейс отправителя оборудования совместим с
// MM-отправителем тикетов: корень собирает оба домена вокруг одного *mattermost.Most.
// Проверка перенесена сюда из удалённого equipment_aliases.go.
var _ equipment.MattermostSender = (tickets.MattermostSender)(nil)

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
func TestNewServices_WiresDependencies(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set; skipping integration test")
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	require.NoError(t, migrate.Migrate(pool))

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

	ticketsSvc := svc.Tickets.(*tickets.TicketService)
	periodic := svc.EquipmentPeriodicTasks
	equipmentSvc := svc.Equipment.(*equipment.EquipmentService)
	importer := svc.EquipmentImport
	// Акцессоры Tickets()/WorkingHours()/Locations() — часть конкретной
	// реализации, а не интерфейсов (как у EquipmentService выше), поэтому
	// для них нужен type assertion.
	periodicSvc := periodic.(*equipment.EquipmentPeriodicTaskService)
	importerSvc := importer.(*equipment.EquipmentImportService)
	scheduler := svc.Scheduler.(*scheduler.SchedulerService)

	// Хук завершения заявки: tickets → periodic, единственный оставшийся сеттер.
	// Повторный вызов не должен паниковать (позднее связывание).
	ticketsSvc.SetPeriodicCompletionHook(periodic)
	ticketsSvc.SetPeriodicCompletionHook(periodic)
	require.Same(t, periodic, ticketsSvc.PeriodicCompletionHook())
	require.Same(t, svc.Tickets, periodicSvc.Tickets())

	// Оборудование собрано конструктором, а не поздними сеттерами.
	require.Same(t, svc.Tickets, equipmentSvc.Tickets())
	// access у оборудования — это TicketAccessService (IsRealmSupervisor), тот же,
	// что у TicketService, а не AccessPolicies (Casbin).
	require.Same(t, ticketsSvc.Access(), equipmentSvc.Access())
	require.Same(t, periodic, equipmentSvc.PeriodicStarter())
	require.Same(t, svc.EquipmentOperationTasks, equipmentSvc.OperationTasks())
	require.NotNil(t, equipmentSvc.Locations())

	// Импорт и планировщик получили те же зависимости, что и остальные сервисы.
	require.NotNil(t, importerSvc.Locations())
	require.Same(t, periodicSvc.WorkingHours(), scheduler.WorkingHours())
	require.True(t, scheduler.WorkingHours().Enabled())
}
