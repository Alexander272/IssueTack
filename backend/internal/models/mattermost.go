package models

import (
	"time"

	"github.com/google/uuid"
)

type RealmMattermost struct {
	RealmID       uuid.UUID `json:"realmId" db:"realm_id"`
	BotToken      string    `json:"-" db:"bot_token"`
	BotUserID     string    `json:"botUserId" db:"bot_user_id"`
	ChannelID     string    `json:"channelId" db:"channel_id"`
	WebhookSecret string    `json:"webhookSecret" db:"webhook_secret"`
	IsActive      bool      `json:"isActive" db:"is_active"`
	CreatedAt     time.Time `json:"createdAt" db:"created_at"`
	UpdatedAt     time.Time `json:"updatedAt" db:"updated_at"`
}

type RealmMattermostDTO struct {
	BotToken  string `json:"botToken" binding:"required"`
	ChannelID string `json:"channelId"`
}

// DialogOpenDTO — данные запроса на открытие диалога создания заявки
// Mattermost (нажатие кнопки «Создать заявку»).
type DialogOpenDTO struct {
	TriggerID    string            `json:"trigger_id"`
	UserID       string            `json:"user_id"`
	ChannelID    string            `json:"channel_id"`
	ButtonPostID string            `json:"post_id"`
	Context      map[string]string `json:"context"`
}

// InteractiveActionDTO — данные события нажатия интерактивной кнопки
// Mattermost (action в контексте, напр. «my_tickets», «ticket_cancel»).
// TriggerID нужен, чтобы открыть диалог прямо с кнопки, PostID — чтобы
// перерисовать исходный пост.
type InteractiveActionDTO struct {
	UserID    string            `json:"user_id"`
	ChannelID string            `json:"channel_id"`
	PostID    string            `json:"post_id"`
	TriggerID string            `json:"trigger_id"`
	Context   map[string]string `json:"context"`
}

// RealmMembershipDTO — параметры гарантии членства пользователя в realm
// (MattermostService.ensureRealmMembership). Три uuid подряд (userID, realmID,
// actorID) позиционно неразличимы, поэтому передаются по именам.
type RealmMembershipDTO struct {
	RealmID   uuid.UUID
	UserID    uuid.UUID
	ActorID   uuid.UUID
	ActorName string
}

// TicketDialogDTO — параметры диалога подтверждения по заявке из карточки
// «Мои заявки»: настройки бота, заявка, реалм, смещение среза списка и нажатая
// кнопка. Причину возврата в работу диалог спрашивает сам, поэтому отдельного
// поля для неё нет.
type TicketDialogDTO struct {
	Settings *RealmMattermost
	TicketID uuid.UUID
	RealmID  uuid.UUID
	From     int
	Input    *InteractiveActionDTO
}

// BroadcastMessageFile — вложение произвольного сообщения от бота. Данные
// лежат в памяти: файл нигде не сохраняется, а сразу уходит в Mattermost.
type BroadcastMessageFile struct {
	Name string
	Data []byte
}

// BroadcastMessageDTO — запрос администратора области на отправку
// произвольного сообщения от бота в личные диалоги пользователей.
type BroadcastMessageDTO struct {
	RealmID uuid.UUID
	Actor   *Actor
	Text    string
	// All отправляет сообщение всем активным пользователям области,
	// у которых есть учётная запись Mattermost.
	All        bool
	Recipients []uuid.UUID
	Files      []BroadcastMessageFile
}

// BroadcastRecipient — пользователь, которому можно отправить сообщение от
// бота (активен, состоит в области и привязан к Mattermost).
type BroadcastRecipient struct {
	ID       uuid.UUID `json:"id"`
	Name     string    `json:"name"`
	Username string    `json:"username"`
}

// BroadcastMessageFailure — получатель, которому сообщение не доставлено, и
// причина. Причина человекочитаемая: подробности ошибки остаются в логах.
type BroadcastMessageFailure struct {
	UserID uuid.UUID `json:"userId"`
	Name   string    `json:"name"`
	Reason string    `json:"reason"`
}

// BroadcastJobStatus — состояние фоновой рассылки.
type BroadcastJobStatus string

const (
	// BroadcastJobRunning — сообщения ещё отправляются.
	BroadcastJobRunning BroadcastJobStatus = "running"
	// BroadcastJobDone — рассылка завершена, отчёт окончательный.
	BroadcastJobDone BroadcastJobStatus = "done"
)

// BroadcastJob — состояние фоновой рассылки от бота. Запустивший её
// администратор опрашивает задачу по id, пока Status не станет done.
// Total — сколько получателей было в списке (вместе с теми, кому доставить
// нельзя), Processed — сколько уже обработано, Failures — кому и почему
// сообщение не доставлено. Failures всегда массив, даже пустой.
type BroadcastJob struct {
	ID         string                    `json:"id"`
	Status     BroadcastJobStatus        `json:"status"`
	Total      int                       `json:"total"`
	Processed  int                       `json:"processed"`
	Sent       int                       `json:"sent"`
	Failed     int                       `json:"failed"`
	Failures   []BroadcastMessageFailure `json:"failures"`
	StartedAt  time.Time                 `json:"startedAt"`
	FinishedAt *time.Time                `json:"finishedAt,omitempty"`
	// RealmID наружу не уходит: по нему проверяется, что отчёт запрошен в той
	// же области, где запускалась рассылка.
	RealmID uuid.UUID `json:"-"`
}

// HandleDMInput — входящее личное сообщение от пользователя Mattermost
// (уже распарсенное обработчиком) вместе с загруженными файлами.
type HandleDMInput struct {
	MmUserID  string
	BotUserID string
	ChannelID string
	Message   string
	FileIDs   []string
	TriggerID string
}
