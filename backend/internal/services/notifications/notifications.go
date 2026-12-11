package notifications

import (
	"context"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/Alexander272/IssueTrack/backend/internal/services/txmanager"
	"github.com/Alexander272/IssueTrack/backend/pkg/ws_hub"
	json "github.com/goccy/go-json"
	"github.com/google/uuid"
)

// NotificationService — сервис уведомлений пользователей: сохранение в БД (persist) и доставка
// по каналам (channels, сейчас Mattermost). Сервис не обращается к репозиторию тикетов напрямую:
// агрегат тикета приходит уже загруженным от сервиса-владельца (TicketService) через параметры
// методов — так удаётся избежать цикла зависимостей (tickets → notifications → tickets) и
// сохранить инкапсуляцию бизнес-правил.
type NotificationService struct {
	repo             repository.Notifications
	subscriptions    TicketSubscriptionOps
	realmSupervisors RealmSupervisors
	// supervisorChecker — Casbin-проверка начальника области для настроек
	// напоминаний (тот же предикат, что capabilities фронта и рассылка).
	supervisorChecker RealmSupervisorChecker
	groups            Groups
	txManager         txmanager.Manager
	channels          []Notifier
	// reminderDefaults — дефолты напоминаний по приоритету из конфига для
	// реалмов без сохранённых строк; nil — хардкод-фолбэк (3ч/1ч/72ч, тесты).
	reminderDefaults *models.PriorityReminderDefaults
	// rescheduler перепланирует джобы напоминаний после сохранения настроек
	// из UI. Ставится поздним связыванием: планировщик зависит от этого
	// сервиса, а не наоборот (SetPriorityReminderRescheduler).
	rescheduler PriorityReminderRescheduler
}

// NewNotificationService создаёт NotificationService. Уведомления сохраняются в БД
// (persist), а затем рассылаются по включённым каналам (channels) — сейчас
// Mattermost, в будущем push/email.
func NewNotificationService(deps *NotificationDeps) *NotificationService {
	return &NotificationService{
		repo:              deps.Repo,
		subscriptions:     deps.Subscriptions,
		realmSupervisors:  deps.RealmSupervisors,
		supervisorChecker: deps.SupervisorChecker,
		groups:            deps.Groups,
		txManager:         deps.TxManager,
		channels:          deps.Channels,
		reminderDefaults:  deps.ReminderDefaults,
	}
}

// NotificationDeps — зависимости, необходимые для создания NotificationService.
type NotificationDeps struct {
	Repo             repository.Notifications
	Subscriptions    TicketSubscriptionOps
	RealmSupervisors RealmSupervisors
	// SupervisorChecker — Casbin-предикат начальника области для настроек
	// напоминаний; nil — настройки недоступны никому (отказ).
	SupervisorChecker RealmSupervisorChecker
	Groups            Groups
	TxManager         txmanager.Manager
	Channels          []Notifier
	// ReminderDefaults — дефолты напоминаний по приоритету из конфига
	// (tickets.notify_*): действуют для реалмов без сохранённых строк.
	ReminderDefaults *models.PriorityReminderDefaults
}

// Notifications — интерфейс уведомлений о событиях тикетов.
type Notifications interface {
	// TicketCreated оповещает заинтересованных пользователей о создании тикета.
	// Сам создатель (actorID) уведомление не получает.
	TicketCreated(ctx context.Context, ticket *models.Ticket, actorID uuid.UUID) error
	// TicketUpdated оповещает заинтересованных пользователей об обновлении тикета.
	TicketUpdated(ctx context.Context, ticket *models.Ticket, actorID uuid.UUID, changes []*models.FieldChange) error
	// TicketDeleted оповещает заинтересованных пользователей об удалении тикета.
	TicketDeleted(ctx context.Context, ticket *models.Ticket) error
	// NotifyDuplicate оповещает автора и заказчика дубля (и автора/заказчика
	// основной заявки) о связывании или отвязке. linked=true — привязка.
	NotifyDuplicate(ctx context.Context, ticket, primary *models.Ticket, actorID uuid.UUID, linked bool) error
	// TicketCommented оповещает исполнителя и подписанных о новом комментарии.
	// c.CommentText и c.AuthorLabel — текст комментария и «Фамилия Имя» его автора
	// (пустая строка, если автора не удалось определить); они попадают в DM и в Data.
	TicketCommented(ctx context.Context, c *models.NotificationCommentDTO) error
	// AttachmentAdded оповещает исполнителя и подписанных о новом вложении.
	AttachmentAdded(ctx context.Context, ticket *models.Ticket, actorID uuid.UUID) error
	// NotifyDueDateRequested оповещает менеджера группы о новом запросе переноса срока.
	NotifyDueDateRequested(ctx context.Context, ticket *models.Ticket, request *models.DueDateRequest) error
	// NotifyDueDateDecided оповещает исполнителя о решении по его запросу переноса срока.
	NotifyDueDateDecided(ctx context.Context, ticket *models.Ticket, request *models.DueDateRequest) error
	// NotifyOverdue периодически напоминает о просроченном тикете по правилу
	// приоритета: исполнителю и явно подписавшимся на событие «Просрочка»
	// (менеджер по роли не добавляется). Дедуп — CanSendReminder от интервала правила.
	NotifyOverdue(ctx context.Context, ticket *models.Ticket, rule *models.OverdueReminderRule) error
	// NotifyOverdueBatch — напоминания о просрочке пачки тикетов одного тика:
	// дедуп по тикетам, затем отправка по получателям (дайджест при превышении порога).
	NotifyOverdueBatch(ctx context.Context, tickets []*models.Ticket, rule *models.OverdueReminderRule) error
	// GetOverdueTicketIDsByPriority возвращает ID активных просроченных тикетов
	// заданного приоритета в реалме.
	GetOverdueTicketIDsByPriority(ctx context.Context, realmID uuid.UUID, priority models.Priority, now time.Time) ([]uuid.UUID, error)
	// OverdueReminderRules возвращает эффективные правила просрочки реалма
	// (сохранённые строки либо дефолты лестницы) — для планировщика.
	OverdueReminderRules(ctx context.Context, realmID uuid.UUID) ([]*models.OverdueReminderRule, error)
	// ListOverdueReminderRules возвращает эффективные правила просрочки всех
	// активных реалмов — для регистрации джобов при старте планировщика.
	ListOverdueReminderRules(ctx context.Context) ([]*models.OverdueReminderRule, error)
	// GetOverdueReminderSettings возвращает настройки просрочки реалма для UI.
	// Только начальник области.
	GetOverdueReminderSettings(ctx context.Context, actorID, realmID uuid.UUID) ([]*models.OverdueReminderSettingDTO, error)
	// SaveOverdueReminderSettings сохраняет настройки просрочки реалма и
	// перепланирует его джобы. Только начальник области.
	SaveOverdueReminderSettings(ctx context.Context, actorID, realmID uuid.UUID, dto *models.SaveOverdueReminderSettingsDTO) ([]*models.OverdueReminderSettingDTO, error)
	// GetReminderSettings возвращает обе группы настроек напоминаний реалма
	// одним объектом (активные + просрочка). Только начальник области.
	GetReminderSettings(ctx context.Context, actorID, realmID uuid.UUID) (*models.ReminderSettingsDTO, error)
	// SaveReminderSettings сохраняет обе группы настроек одной транзакцией БД
	// и перепланирует все джобы. Только начальник области.
	SaveReminderSettings(ctx context.Context, actorID, realmID uuid.UUID, dto *models.SaveReminderSettingsDTO) (*models.ReminderSettingsDTO, error)
	// GetActiveByPriority возвращает ID активных непросроченных тикетов заданного
	// приоритета в реалме; before > 0 ограничивает по сроку только заявки с due_date,
	// заявки без срока попадают в выборку всегда.
	GetActiveByPriority(ctx context.Context, realmID uuid.UUID, priority models.Priority, before time.Duration) ([]uuid.UUID, error)
	// NotifyReminderHigh напоминает исполнителю о задаче с высоким приоритетом.
	// interval — настроенная частота напоминаний; из неё выводится минимальный интервал дедупа.
	NotifyReminderHigh(ctx context.Context, ticket *models.Ticket, interval time.Duration) error
	// NotifyReminderUrgent напоминает исполнителю о задаче с критичным приоритетом.
	NotifyReminderUrgent(ctx context.Context, ticket *models.Ticket, interval time.Duration) error
	// NotifyPriorityReminder напоминает исполнителю по эффективному правилу реалма
	// (приоритет, интервал дедупа и заголовок — из rule).
	NotifyPriorityReminder(ctx context.Context, ticket *models.Ticket, rule *models.PriorityReminderRule) error
	// NotifyPriorityReminderBatch — напоминания по приоритету пачки тикетов тика:
	// дедуп по тикетам, отправка по получателям (дайджест при превышении порога).
	NotifyPriorityReminderBatch(ctx context.Context, tickets []*models.Ticket, rule *models.PriorityReminderRule) error
	// PriorityReminderRules возвращает эффективные правила напоминаний реалма
	// (сохранённые строки либо дефолты конфига) — для планировщика.
	PriorityReminderRules(ctx context.Context, realmID uuid.UUID) ([]*models.PriorityReminderRule, error)
	// ListPriorityReminderRules возвращает эффективные правила всех активных
	// реалмов — для регистрации джобов при старте планировщика.
	ListPriorityReminderRules(ctx context.Context) ([]*models.PriorityReminderRule, error)
	// GetPriorityReminderSettings возвращает настройки напоминаний реалма для UI
	// (эффективные значения). Только начальник области.
	GetPriorityReminderSettings(ctx context.Context, actorID, realmID uuid.UUID) ([]*models.PriorityReminderSettingDTO, error)
	// SavePriorityReminderSettings сохраняет настройки напоминаний реалма и
	// перепланирует его джобы. Только начальник области.
	SavePriorityReminderSettings(ctx context.Context, actorID, realmID uuid.UUID, dto *models.SavePriorityReminderSettingsDTO) ([]*models.PriorityReminderSettingDTO, error)
	// NotifyDeadlineSoon оповещает исполнителя о приближении срока тикета (ticket.deadline_soon).
	NotifyDeadlineSoon(ctx context.Context, ticket *models.Ticket) error
	// GetUpcomingDeadlineTicketIDs возвращает ID активных тикетов с будущим сроком и исполнителем.
	GetUpcomingDeadlineTicketIDs(ctx context.Context, now time.Time) ([]uuid.UUID, error)
	// GetDeadlineReminders возвращает пороги напоминаний «скоро срок» пользователя (в минутах
	// до дедлайна). Доступно только участникам групп текущего реалма.
	GetDeadlineReminders(ctx context.Context, userID, realmID uuid.UUID) ([]int, error)
	// SaveDeadlineReminders сохраняет пороги напоминаний «скоро срок» пользователя.
	SaveDeadlineReminders(ctx context.Context, userID, realmID uuid.UUID, reminders []int) error
	// GetSettings возвращает персональные настройки уведомлений пользователя.
	GetSettings(ctx context.Context, userID uuid.UUID) (*models.NotificationSettings, error)
	// SaveSettings сохраняет персональные настройки уведомлений пользователя.
	SaveSettings(ctx context.Context, userID uuid.UUID, settings json.RawMessage) error
	// GetSettingsPayload возвращает типизированные настройки уведомлений пользователя.
	GetSettingsPayload(ctx context.Context, userID uuid.UUID) (*models.NotificationSettingsPayload, error)
	// SaveSettingsPayload сохраняет типизированные настройки уведомлений пользователя.
	SaveSettingsPayload(ctx context.Context, userID uuid.UUID, settings *models.NotificationSettingsPayload) error
	// SendUnread отправляет клиенту непрочитанные уведомления.
	SendUnread(ctx context.Context, client *ws_hub.Client) error
}
