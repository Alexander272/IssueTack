package services

import (
	"context"
	"log"

	"github.com/Alexander272/IssueTrack/backend/internal/config"
	"github.com/Alexander272/IssueTrack/backend/internal/events"
	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/Alexander272/IssueTrack/backend/internal/services/audit"
	"github.com/Alexander272/IssueTrack/backend/internal/services/authz"
	"github.com/Alexander272/IssueTrack/backend/internal/services/calendar"
	"github.com/Alexander272/IssueTrack/backend/internal/services/catalog"
	"github.com/Alexander272/IssueTrack/backend/internal/services/equipment"
	"github.com/Alexander272/IssueTrack/backend/internal/services/licenses"
	"github.com/Alexander272/IssueTrack/backend/internal/services/mattermost"
	"github.com/Alexander272/IssueTrack/backend/internal/services/notifications"
	"github.com/Alexander272/IssueTrack/backend/internal/services/scheduler"
	"github.com/Alexander272/IssueTrack/backend/internal/services/search"
	"github.com/Alexander272/IssueTrack/backend/internal/services/statistics"
	"github.com/Alexander272/IssueTrack/backend/internal/services/tickets"
	"github.com/Alexander272/IssueTrack/backend/internal/services/txmanager"
	"github.com/Alexander272/IssueTrack/backend/internal/services/users"
	"github.com/Alexander272/IssueTrack/backend/pkg/auth"
	mm "github.com/Alexander272/IssueTrack/backend/pkg/mattermost"
)

// Services — композиционный корень всех бизнес-сервисов приложения.
// Поля сгруппированы по кластерам: доступ/аутентификация, домен, интеграции.
type Services struct {
	// Доступ и аутентификация
	authz.Realms
	authz.Roles
	authz.RoleHierarchy
	authz.Permissions
	audit.AuditLogs
	authz.AccessPolicies
	users.Users
	authz.Session

	// Домен (каталог, группы, заявки)
	catalog.Groups
	catalog.Categories
	catalog.CategoryGroups
	catalog.CategoryModifiers
	catalog.Sites
	catalog.Departments
	tickets.Tickets
	tickets.Statistics
	// Статистика оборудования и лицензий (запросы только для начальника реалма).
	statistics.EntityStats
	tickets.Subtasks
	tickets.Attachments
	tickets.Checklists
	tickets.Comments
	notifications.Notifications
	tickets.TicketFavorites
	tickets.ActivityLog
	authz.UserRealms
	equipment.Equipment
	// EquipmentImport — импорт единиц оборудования из файла. Отдельный сервис,
	// а не метод сервиса оборудования: импорту нужны справочники площадок и
	// пользователей, которых у оборудования нет.
	equipment.EquipmentImport
	equipment.EquipmentPeriodicTasks
	equipment.EquipmentOperationTasks
	licenses.Licenses
	// LicenseImport — импорт лицензий из файла: создаёт через Licenses,
	// площадки/пользователей резолвит по справочникам.
	licenses.LicenseImport
	// Интеграции
	Calendar calendar.WorkCalendar
	scheduler.Scheduler
	mattermost.Mattermost

	// dbPing — пинг пула БД для readiness-пробы; задаётся в NewServices из
	// репозитория (вне интерфейсов доменных сервисов).
	dbPing func(ctx context.Context) error

	// GlobalSearch — глобальный поиск (Ctrl+K) по реестрам; конкретный тип,
	// потребитель один (хендлер поиска).
	GlobalSearch *search.Service
}

// PingDB проверяет доступность БД (readiness-проба /readyz). Без заданного
// пинга (ручная сборка Services в тестах) считается доступной.
func (s *Services) PingDB(ctx context.Context) error {
	if s.dbPing == nil {
		return nil
	}
	return s.dbPing(ctx)
}

// Deps — готовые внешние зависимости (конфиг, репозитории, keycloak),
// которые сервисы не создают сами.
type Deps struct {
	Ctx      context.Context
	Conf     *config.Config
	Repo     *repository.Repository
	Keycloak *auth.KeycloakClient
}

// NewServices собирает все сервисы, разрешая их зависимости.
func NewServices(deps *Deps) *Services {
	transaction := txmanager.New(deps.Repo.Transaction)
	updatePolicyEvent := &events.PolicyEventManager{}

	// --- Кластер доступа и аутентификации -------------------------------
	auditSvc := audit.NewAuditLogService(deps.Repo.AuditLogs, transaction)
	realms := authz.NewRealmService(deps.Repo.Realms, transaction)

	perms, err := authz.NewPermissionService(deps.Repo.Permissions, transaction, updatePolicyEvent)
	if err != nil {
		log.Fatalf("failed to initialize permission service: %s", err.Error())
	}
	rolesHierarchy := authz.NewRoleHierarchyService(deps.Repo.RoleHierarchy)
	roles := authz.NewRolesService(&authz.RoleDeps{
		Repo:        deps.Repo.Roles,
		Realms:      deps.Repo.Realms,
		Hierarchy:   rolesHierarchy,
		Permissions: perms,
		EventBus:    updatePolicyEvent,
		TM:          transaction,
	})
	userRealms := authz.NewUserRealmService(deps.Repo.UserRealms, transaction)
	usersSvc := users.NewUserService(&users.UsersDeps{
		Repo:        deps.Repo.Users,
		Departments: deps.Repo.Departments,
		Sites:       deps.Repo.Sites,
		Tickets:     deps.Repo.Tickets,
		TxManager:   transaction,
		UserRealm:   userRealms,
		Keycloak:    deps.Keycloak,
		EventBus:    updatePolicyEvent,
	})

	cacheSvc := authz.NewSessionCacheService(deps.Repo.SessionCache)
	adapter := authz.NewAdapter(&authz.AdapterDeps{
		Users:         usersSvc,
		RoleHierarchy: rolesHierarchy,
		Permissions:   perms,
		Ctx:           deps.Ctx,
	})
	policies := authz.NewAccessPoliciesService(&authz.PoliciesDeps{
		Conf:     deps.Conf.Casbin,
		Adapter:  adapter,
		EventBus: updatePolicyEvent,
		Cache:    cacheSvc,
	})

	// --- Кластер домена (группы, каталог, заявки) -----------------------
	// Группы создаются здесь же: они нужны и session (доступ), и тикетам.
	groups := catalog.NewGroupService(deps.Repo.Groups, deps.Repo.Tickets, transaction)

	// Объект доступа к тикетам — единственный держатель Casbin-политик среди домена;
	// все проверки прав (включая realm-supervisor и «управление») идут через него.
	access := tickets.NewTicketAccessService(deps.Repo.Tickets, groups, policies)
	entityStats := statistics.New(deps.Repo.Statistics, access, deps.Conf.Tickets.WorkingHours.Timezone)

	session := authz.NewSessionService(deps.Keycloak, policies, userRealms, usersSvc, groups, access, cacheSvc)

	categoryVisibility := catalog.NewCategoryVisibility(access, groups)
	categoryModifiers := catalog.NewCategoryModifierService(deps.Repo.CategoryModifiers, deps.Repo.Categories)
	categories := catalog.NewCategoryService(deps.Repo.Categories, deps.Repo.Tickets, deps.Repo.CategoryModifiers, categoryVisibility)
	categoryGroups := catalog.NewCategoryGroupService(deps.Repo.CategoryGroups, categoryVisibility)
	sites := catalog.NewSiteService(deps.Repo.Sites, deps.Repo.SiteLocations)
	departments := catalog.NewDepartmentService(deps.Repo.Departments)
	logs := tickets.NewActivityLogService(deps.Repo.ActivityLog, transaction)
	subtasks := tickets.NewSubtaskService(deps.Repo.Subtasks, logs, usersSvc, access)
	statistics := tickets.NewStatisticsService(deps.Repo.Statistics, groups, access)
	subscriptionOps := notifications.NewTicketSubscriptionOpsService(deps.Repo.TicketSubscriptions)
	calendarSvc := calendar.NewWorkCalendar(&calendar.WorkCalendarDeps{
		Repo:           deps.Repo.Calendar,
		Conf:           deps.Conf.Calendar,
		WorkingHoursTZ: deps.Conf.Tickets.WorkingHours.Timezone,
	})
	// Окно рабочего времени общее у планировщика и периодических задач оборудования;
	// собирается один раз из того же конфига, который планировщик получает в Start.
	workingHours := calendar.NewWorkingHours(deps.Conf.Tickets.WorkingHours)

	// Канал уведомлений в Mattermost: DM от бота реалма. Собирается до NotificationService,
	// чтобы уведомления всех событий тикетов доставлялись в Mattermost через него.
	mmMost := mm.NewMost(mm.MostConfig{
		ServerURL: deps.Conf.Mattermost.URL,
		BaseURL:   deps.Conf.Http.BaseURL,
	})
	notifChan := mattermost.NewMattermostNotifier(deps.Repo.Mattermost, usersSvc, mmMost, policies, deps.Conf.Http.BaseURL)
	notificationsSvc := notifications.NewNotificationService(&notifications.NotificationDeps{
		Repo:             deps.Repo.Notifications,
		Subscriptions:    subscriptionOps,
		RealmSupervisors: userRealms,
		// Начальник области для настроек напоминаний — единый Casbin-предикат
		// (тот же, что capabilities фронта и рассылка): wildcard root (*:*)
		// SQL-список GetRealmSupervisors не видит.
		SupervisorChecker: access,
		Groups:            groups,
		TxManager:         transaction,
		Channels:          []notifications.Notifier{notifChan},
		// Дефолты напоминаний по приоритету из конфига — для реалмов без
		// сохранённых в БД настроек (дальше их ведёт UI по реалмам).
		ReminderDefaults: &models.PriorityReminderDefaults{
			HighInterval:   deps.Conf.Tickets.NotifyHighPriorityInterval,
			UrgentInterval: deps.Conf.Tickets.NotifyUrgentPriorityInterval,
			Before:         deps.Conf.Tickets.NotifyPriorityReminderBefore,
		},
	})
	attachments := tickets.NewAttachmentService(&tickets.AttachmentDeps{
		Repo:                  deps.Repo.Attachments,
		Conf:                  &deps.Conf.FileServer,
		TicketAccess:          access,
		Subtasks:              subtasks,
		Equipment:             deps.Repo.Equipment,
		Licenses:              deps.Repo.Licenses,
		LicenseCategoryAccess: deps.Repo.Licenses,
		Policies:              policies,
	})
	checklists := tickets.NewChecklistService(deps.Repo.Checklists, subtasks, policies)

	// Тикеты собираются до своих потребителей (comments/favorites) и до оборудования:
	// те зависят от сервиса — владельца агрегата тикетов, а оборудование создаёт
	// через него заявки. TicketService от оборудования не зависит.
	ticketsSvc := tickets.NewTicketService(&tickets.TicketDeps{
		Repo:            deps.Repo.Tickets,
		TxManager:       transaction,
		Logs:            logs,
		Subtasks:        subtasks,
		Attachments:     attachments,
		Notifications:   notificationsSvc,
		Groups:          groups,
		Categories:      categories,
		Modifiers:       categoryModifiers,
		Access:          access,
		Users:           usersSvc,
		Sites:           sites,
		DueDateRequests: deps.Repo.DueDateRequests,
		Favorites:       deps.Repo.TicketFavorites,
		Calendar:        calendarSvc,
	})

	// Периодические задачи оборудования: создают заявки по расписанию через
	// TicketService, поэтому собираются после него.
	equipmentPeriodicTasks := equipment.NewEquipmentPeriodicTaskService(&equipment.EquipmentPeriodicTaskDeps{
		Repo:         deps.Repo.Equipment,
		TxManager:    transaction,
		Tickets:      ticketsSvc,
		Categories:   categories,
		Users:        usersSvc,
		WorkingHours: workingHours,
	})
	// Обратная связь: завершённая заявка запускает следующий цикл в режиме
	// «от даты выполнения» (base_mode = completion): периодические задачи
	// зависят от TicketCreator, а он — от этого хука, поэтому сеттер.
	ticketsSvc.SetPeriodicCompletionHook(equipmentPeriodicTasks)

	// Правила автоматических задач после выдачи/возврата оборудования:
	// настраиваются в БД через UI, при отсутствии правил работает конфиг.
	equipmentOperationTasks := equipment.NewEquipmentOperationTaskService(deps.Repo.Equipment, transaction, ticketsSvc)

	// Оборудование заводит заявку в 1C:ERP при выдаче/возврате, списание разрешает
	// начальник области, а после выдачи стартуют периодические задачи — все
	// зависимости уже собраны выше.
	equipmentSvc := equipment.NewEquipmentService(&equipment.EquipmentDeps{
		Repo:            deps.Repo.Equipment,
		TxManager:       transaction,
		Conf:            &deps.Conf.FileServer,
		ERPConfig:       deps.Conf.Equipment,
		Tickets:         ticketsSvc,
		Access:          access,
		PeriodicStarter: equipmentPeriodicTasks,
		OperationTasks:  equipmentOperationTasks,
		Locations:       deps.Repo.SiteLocations,
		Attachments:     attachments,
	})

	// Импорт оборудования: создаёт единицы через сервис оборудования, а
	// разрешает площадки, расположения и получателей по справочникам.
	equipmentImport := equipment.NewEquipmentImportService(&equipment.EquipmentImportDeps{
		Equipment: equipmentSvc,
		Sites:     deps.Repo.Sites,
		Users:     deps.Repo.Users,
		Locations: deps.Repo.SiteLocations,
	})

	// Лицензии: после TicketService (авто-задачи на продление) и оборудования
	// (привязка выдачи к единице). Журнал — общий ActivityLogService.
	licensesSvc := licenses.NewLicenseService(&licenses.LicenseDeps{
		Repo:        deps.Repo.Licenses,
		TxManager:   transaction,
		Tickets:     ticketsSvc,
		Categories:  categories,
		Users:       usersSvc,
		Equipment:   equipmentSvc,
		Access:      access,
		Policies:    policies,
		Logs:        logs,
		Attachments: attachments,
	})
	licensesImport := licenses.NewLicenseImportService(&licenses.LicenseImportDeps{
		Licenses:  licensesSvc,
		Sites:     deps.Repo.Sites,
		Users:     deps.Repo.Users,
		Equipment: deps.Repo.Equipment,
		Keys:      deps.Repo.Licenses,
	})

	// Цикл tickets → attachments разорван: уведомление о вложении рассылает сам
	// TicketService (UploadAttachment), поэтому attachments не зависят от тикетов
	// и позднее связывание не требуется.
	favorites := tickets.NewTicketFavoritesService(deps.Repo.TicketFavorites, ticketsSvc, access)

	comments := tickets.NewCommentService(deps.Repo.Comments, access, ticketsSvc, usersSvc, deps.Repo.Mattermost, mmMost, notificationsSvc, transaction, attachments)

	// --- Кластер интеграций ---------------------------------------------
	auditSvc.StartListening(deps.Ctx, updatePolicyEvent)

	mattermostSvc := mattermost.NewMattermostService(&mattermost.MattermostDeps{
		Repo:        deps.Repo.Mattermost,
		Users:       usersSvc,
		UserRealms:  userRealms,
		Roles:       roles,
		Realms:      realms,
		Tickets:     ticketsSvc,
		Groups:      groups,
		Categories:  categories,
		Sites:       sites,
		Attachments: attachments,
		Comments:    comments,
		Access:      access,
		Policies:    policies,
		EventBus:    updatePolicyEvent,
		Most:        mmMost,
		BaseURL:     deps.Conf.Http.BaseURL,
		Calendar:    calendarSvc,
		MaxFileSize: deps.Conf.FileServer.MaxSize,
	})

	// Планировщик создаётся после MattermostService: автосинк пользователей
	// работает через тот же фасад, что и ручная кнопка/команда.
	schedulerSvc := scheduler.NewSchedulerService(&scheduler.SchedulerDeps{
		Tickets:                  ticketsSvc,
		Notifications:            notificationsSvc,
		Favorites:                favorites,
		EquipmentReturns:         deps.Repo.Equipment,
		EquipmentServiceLifeRepo: deps.Repo.Equipment,
		MMRepo:                   deps.Repo.Mattermost,
		Users:                    usersSvc,
		MMSender:                 mmMost,
		EquipmentPeriodicTasks:   equipmentPeriodicTasks,
		EquipmentOperationTasks:  equipmentOperationTasks,
		Licenses:                 licensesSvc,
		Calendar:                 calendarSvc,
		CalendarConf:             deps.Conf.Calendar,
		MattermostSync:           mattermostSvc,
		WorkingHours:             workingHours,
	})

	// Напоминания по приоритету: сохранение настроек из UI перепланирует джобы
	// реалма, создание/удаление реалма регистрирует/снимает его джобы.
	notificationsSvc.SetPriorityReminderRescheduler(schedulerSvc)
	realms.SetLifecycleHooks(schedulerSvc.RegisterRealmReminders, schedulerSvc.UnregisterRealmReminders)

	return &Services{
		// Доступ и аутентификация
		Realms:         realms,
		AuditLogs:      auditSvc,
		Roles:          roles,
		RoleHierarchy:  rolesHierarchy,
		Permissions:    perms,
		Users:          usersSvc,
		AccessPolicies: policies,
		Session:        session,

		// Домен
		Groups:                  groups,
		Categories:              categories,
		CategoryGroups:          categoryGroups,
		CategoryModifiers:       categoryModifiers,
		Sites:                   sites,
		Departments:             departments,
		Tickets:                 ticketsSvc,
		Statistics:              statistics,
		EntityStats:             entityStats,
		Subtasks:                subtasks,
		Attachments:             attachments,
		Checklists:              checklists,
		Comments:                comments,
		Notifications:           notificationsSvc,
		TicketFavorites:         favorites,
		ActivityLog:             logs,
		UserRealms:              userRealms,
		Equipment:               equipmentSvc,
		EquipmentImport:         equipmentImport,
		EquipmentPeriodicTasks:  equipmentPeriodicTasks,
		EquipmentOperationTasks: equipmentOperationTasks,
		Licenses:                licensesSvc,
		LicenseImport:           licensesImport,

		// Интеграции
		Calendar:   calendarSvc,
		Scheduler:  schedulerSvc,
		Mattermost: mattermostSvc,
		dbPing:     deps.Repo.Ping,
		GlobalSearch: search.NewSearchService(&search.Deps{
			Tickets:   ticketsSvc,
			Equipment: equipmentSvc,
			Licenses:  licensesSvc,
			Users:     usersSvc,
			Policies:  policies,
		}),
	}
}
