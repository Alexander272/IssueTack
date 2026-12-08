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
	groups           Groups
	txManager        txmanager.Manager
	channels         []Notifier
}

// NewNotificationService создаёт NotificationService. Уведомления сохраняются в БД
// (persist), а затем рассылаются по включённым каналам (channels) — сейчас
// Mattermost, в будущем push/email.
func NewNotificationService(deps *NotificationDeps) *NotificationService {
	return &NotificationService{
		repo:             deps.Repo,
		subscriptions:    deps.Subscriptions,
		realmSupervisors: deps.RealmSupervisors,
		groups:           deps.Groups,
		txManager:        deps.TxManager,
		channels:         deps.Channels,
	}
}

// NotificationDeps — зависимости, необходимые для создания NotificationService.
type NotificationDeps struct {
	Repo             repository.Notifications
	Subscriptions    TicketSubscriptionOps
	RealmSupervisors RealmSupervisors
	Groups           Groups
	TxManager        txmanager.Manager
	Channels         []Notifier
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
	// NotifyOverdue оповещает о просроченном тикете: исполнителя, менеджера, админов реалма,
	// а также подписчиков категории/группы на событие «Просрочка».
	NotifyOverdue(ctx context.Context, ticket *models.Ticket) error
	// GetOverdueTicketIDs возвращает ID активных тикетов с просроченным сроком.
	GetOverdueTicketIDs(ctx context.Context, now time.Time) ([]uuid.UUID, error)
	// GetActiveByPriorityGlobal возвращает ID активных непросроченных тикетов заданного
	// приоритета; before > 0 ограничивает по сроку только заявки с due_date, заявки без
	// срока попадают в выборку всегда.
	GetActiveByPriorityGlobal(ctx context.Context, priority models.Priority, before time.Duration) ([]uuid.UUID, error)
	// NotifyReminderHigh напоминает исполнителю о задаче с высоким приоритетом.
	// interval — настроенная частота напоминаний; из неё выводится минимальный интервал дедупа.
	NotifyReminderHigh(ctx context.Context, ticket *models.Ticket, interval time.Duration) error
	// NotifyReminderUrgent напоминает исполнителю о задаче с критичным приоритетом.
	NotifyReminderUrgent(ctx context.Context, ticket *models.Ticket, interval time.Duration) error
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
