package services

import (
	"context"
	"log"

	"github.com/Alexander272/IssueTrack/backend/internal/config"
	"github.com/Alexander272/IssueTrack/backend/internal/events"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/Alexander272/IssueTrack/backend/internal/services/authz"
	"github.com/Alexander272/IssueTrack/backend/internal/services/calendar"
	"github.com/Alexander272/IssueTrack/backend/internal/services/catalog"
	"github.com/Alexander272/IssueTrack/backend/internal/services/notifications"
	"github.com/Alexander272/IssueTrack/backend/internal/services/users"
	"github.com/Alexander272/IssueTrack/backend/pkg/auth"
	"github.com/Alexander272/IssueTrack/backend/pkg/mattermost"
)

// Services — композиционный корень всех бизнес-сервисов приложения.
// Поля сгруппированы по кластерам: доступ/аутентификация, домен, интеграции.
type Services struct {
	// Доступ и аутентификация
	Realms
	Roles
	RoleHierarchy
	Permissions
	AuditLogs
	AccessPolicies
	Users
	Session

	// Домен (каталог, группы, заявки)
	Groups
	Categories
	CategoryGroups
	CategoryModifiers
	Sites
	Tickets
	Statistics
	Subtasks
	Attachments
	Checklists
	Comments
	Notifications
	TicketFavorites
	ActivityLog
	UserRealms
	Equipment
	// EquipmentImport — импорт единиц оборудования из файла. Отдельный сервис,
	// а не метод сервиса оборудования: импорту нужны справочники площадок и
	// пользователей, которых у оборудования нет.
	EquipmentImport         *EquipmentImportService
	EquipmentPeriodicTasks  *EquipmentPeriodicTaskService
	EquipmentOperationTasks *EquipmentOperationTaskService
	// Интеграции
	Calendar calendar.WorkCalendar
	Scheduler
	Mattermost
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
	transaction := NewTransactionManager(deps.Repo.Transaction)
	updatePolicyEvent := &events.PolicyEventManager{}

	// --- Кластер доступа и аутентификации -------------------------------
	audit := NewAuditLogService(deps.Repo.AuditLogs, transaction)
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
	users := users.NewUserService(&users.UsersDeps{
		Repo:      deps.Repo.Users,
		Tickets:   deps.Repo.Tickets,
		TxManager: transaction,
		UserRealm: userRealms,
		Keycloak:  deps.Keycloak,
		EventBus:  updatePolicyEvent,
	})

	cacheSvc := authz.NewSessionCacheService(deps.Repo.SessionCache)
	adapter := authz.NewAdapter(&authz.AdapterDeps{
		Users:         users,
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
	access := NewTicketAccessService(deps.Repo.Tickets, groups, policies)

	session := authz.NewSessionService(deps.Keycloak, policies, userRealms, users, groups, access, cacheSvc)

	categoryVisibility := catalog.NewCategoryVisibility(access, groups)
	categoryModifiers := catalog.NewCategoryModifierService(deps.Repo.CategoryModifiers, deps.Repo.Categories)
	categories := catalog.NewCategoryService(deps.Repo.Categories, deps.Repo.Tickets, deps.Repo.CategoryModifiers, categoryVisibility)
	categoryGroups := catalog.NewCategoryGroupService(deps.Repo.CategoryGroups, categoryVisibility)
	sites := catalog.NewSiteService(deps.Repo.Sites, deps.Repo.SiteLocations)
	logs := NewActivityLogService(deps.Repo.ActivityLog, transaction)
	subtasks := NewSubtaskService(deps.Repo.Subtasks, logs, users, access)
	statistics := NewStatisticsService(deps.Repo.Statistics, groups, access)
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
	mmMost := mattermost.NewMost(mattermost.MostConfig{
		ServerURL: deps.Conf.Mattermost.URL,
		BaseURL:   deps.Conf.Http.BaseURL,
	})
	notifChan := NewMattermostNotifier(deps.Repo.Mattermost, users, mmMost, policies, deps.Conf.Http.BaseURL)
	notificationsSvc := notifications.NewNotificationService(&notifications.NotificationDeps{
		Repo:             deps.Repo.Notifications,
		Subscriptions:    subscriptionOps,
		RealmSupervisors: userRealms,
		Groups:           groups,
		TxManager:        transaction,
		Channels:         []notifications.Notifier{notifChan},
	})
	attachments := NewAttachmentService(deps.Repo.Attachments, &deps.Conf.FileServer, access, subtasks)
	checklists := NewChecklistService(deps.Repo.Checklists, subtasks, policies)

	// Тикеты собираются до своих потребителей (comments/favorites) и до оборудования:
	// те зависят от сервиса — владельца агрегата тикетов, а оборудование создаёт
	// через него заявки. TicketService от оборудования не зависит.
	tickets := NewTicketService(&TicketDeps{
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
		Users:           users,
		Sites:           sites,
		DueDateRequests: deps.Repo.DueDateRequests,
		Favorites:       deps.Repo.TicketFavorites,
		Calendar:        calendarSvc,
	})

	// Периодические задачи оборудования: создают заявки по расписанию через
	// TicketService, поэтому собираются после него.
	equipmentPeriodicTasks := NewEquipmentPeriodicTaskService(&EquipmentPeriodicTaskDeps{
		Repo:         deps.Repo.Equipment,
		TxManager:    transaction,
		Tickets:      tickets,
		Categories:   categories,
		Users:        users,
		WorkingHours: workingHours,
	})
	// Обратная связь: завершённая заявка запускает следующий цикл в режиме
	// «от даты выполнения» (base_mode = completion). Единственный оставшийся
	// сеттер: периодические задачи зависят от TicketCreator, а он — от этого хука.
	tickets.SetPeriodicCompletionHook(equipmentPeriodicTasks)

	// Правила автоматических задач после выдачи/возврата оборудования:
	// настраиваются в БД через UI, при отсутствии правил работает конфиг.
	equipmentOperationTasks := NewEquipmentOperationTaskService(deps.Repo.Equipment, transaction, tickets)

	// Оборудование заводит заявку в 1C:ERP при выдаче/возврате, списание разрешает
	// начальник области, а после выдачи стартуют периодические задачи — все
	// зависимости уже собраны выше.
	equipment := NewEquipmentService(&EquipmentDeps{
		Repo:            deps.Repo.Equipment,
		TxManager:       transaction,
		Conf:            &deps.Conf.FileServer,
		ERPConfig:       deps.Conf.Equipment,
		Tickets:         tickets,
		Access:          access,
		PeriodicStarter: equipmentPeriodicTasks,
		OperationTasks:  equipmentOperationTasks,
		Locations:       deps.Repo.SiteLocations,
	})

	// Импорт оборудования: создаёт единицы через сервис оборудования, а
	// разрешает площадки, расположения и получателей по справочникам.
	equipmentImport := NewEquipmentImportService(&EquipmentImportDeps{
		Equipment: equipment,
		Sites:     deps.Repo.Sites,
		Users:     deps.Repo.Users,
		Locations: deps.Repo.SiteLocations,
	})

	// Цикл tickets → attachments разорван: уведомление о вложении рассылает сам
	// TicketService (UploadAttachment), поэтому attachments не зависят от тикетов
	// и позднее связывание не требуется.
	favorites := NewTicketFavoritesService(deps.Repo.TicketFavorites, tickets, access)

	comments := NewCommentService(deps.Repo.Comments, access, tickets, users, deps.Repo.Mattermost, mmMost, notificationsSvc, transaction, attachments)

	// --- Кластер интеграций ---------------------------------------------
	audit.StartListening(deps.Ctx, updatePolicyEvent)

	mattermostSvc := NewMattermostService(&MattermostDeps{
		Repo:        deps.Repo.Mattermost,
		Users:       users,
		UserRealms:  userRealms,
		Roles:       roles,
		Realms:      realms,
		Tickets:     tickets,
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
	})

	// Планировщик создаётся после MattermostService: автосинк пользователей
	// работает через тот же фасад, что и ручная кнопка/команда.
	scheduler := NewSchedulerService(&SchedulerDeps{
		Tickets:                  tickets,
		Notifications:            notificationsSvc,
		Favorites:                favorites,
		EquipmentReturns:         deps.Repo.Equipment,
		EquipmentServiceLifeRepo: deps.Repo.Equipment,
		MMRepo:                   deps.Repo.Mattermost,
		Users:                    users,
		MMSender:                 mmMost,
		EquipmentPeriodicTasks:   equipmentPeriodicTasks,
		EquipmentOperationTasks:  equipmentOperationTasks,
		Calendar:                 calendarSvc,
		CalendarConf:             deps.Conf.Calendar,
		MattermostSync:           mattermostSvc,
		WorkingHours:             workingHours,
	})

	return &Services{
		// Доступ и аутентификация
		Realms:         realms,
		AuditLogs:      audit,
		Roles:          roles,
		RoleHierarchy:  rolesHierarchy,
		Permissions:    perms,
		Users:          users,
		AccessPolicies: policies,
		Session:        session,

		// Домен
		Groups:                  groups,
		Categories:              categories,
		CategoryGroups:          categoryGroups,
		CategoryModifiers:       categoryModifiers,
		Sites:                   sites,
		Tickets:                 tickets,
		Statistics:              statistics,
		Subtasks:                subtasks,
		Attachments:             attachments,
		Checklists:              checklists,
		Comments:                comments,
		Notifications:           notificationsSvc,
		TicketFavorites:         favorites,
		ActivityLog:             logs,
		UserRealms:              userRealms,
		Equipment:               equipment,
		EquipmentImport:         equipmentImport,
		EquipmentPeriodicTasks:  equipmentPeriodicTasks,
		EquipmentOperationTasks: equipmentOperationTasks,

		// Интеграции
		Calendar:   calendarSvc,
		Scheduler:  scheduler,
		Mattermost: mattermostSvc,
	}
}
