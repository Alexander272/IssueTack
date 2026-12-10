package mattermost

import (
	"context"
	"fmt"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/Alexander272/IssueTrack/backend/internal/services/authz"
	"github.com/Alexander272/IssueTrack/backend/internal/services/notifications"
	"github.com/Alexander272/IssueTrack/backend/internal/services/tickets"
	"github.com/Alexander272/IssueTrack/backend/internal/services/users"
	"github.com/Alexander272/IssueTrack/backend/pkg/logger"
	"github.com/google/uuid"
)

// mattermostNotifier — канал доставки уведомлений в личные сообщения Mattermost
// (DM от бота реалма). Условия доставки: у тикета есть realm, для реалма настроена
// активная Mattermost-интеграция, у пользователя заполнен mattermost_id. Формат
// сообщения настраивается отдельно для каждого типа события в format.
type mattermostNotifier struct {
	mmRepo   repository.Mattermost
	users    users.Users
	sender   tickets.MattermostSender
	policies authz.AccessPolicies
	baseURL  string
}

// mattermostNotifier обязан реализовывать канал доставки уведомлений.
var _ notifications.Notifier = (*mattermostNotifier)(nil)

// NewMattermostNotifier создаёт канал Mattermost. policies нужен для проверки
// coarse-права ticket:read: веб-ссылка на заявку ведёт на маршрут, закрытый
// Casbin-мидлваром, и без проверки получателю уходит ссылка, которая откроет 403.
func NewMattermostNotifier(mmRepo repository.Mattermost, userSvc users.Users, sender tickets.MattermostSender, policies authz.AccessPolicies, baseURL string) *mattermostNotifier {
	return &mattermostNotifier{
		mmRepo:   mmRepo,
		users:    userSvc,
		sender:   sender,
		policies: policies,
		baseURL:  baseURL,
	}
}

func (n *mattermostNotifier) Name() string { return "mattermost" }

// Notify отправляет DM пользователю, если интеграция активна и у пользователя есть
// mattermost_id. Пропуски (нет реалма/интеграции/адреса) — штатные условия, ошибками
// не считаются, но сообщаются как delivered=false (получатель не сохраняется в БД и
// будет обслужен при следующей попытке). Сбой самой отправки возвращается как ошибка.
func (n *mattermostNotifier) Notify(ctx context.Context, userID uuid.UUID, notif *models.CreateNotificationDTO, ticket *models.Ticket) (bool, error) {
	if n.mmRepo == nil || n.users == nil || n.sender == nil {
		return false, nil
	}
	if ticket == nil || ticket.RealmID == nil {
		return false, nil
	}

	settings, err := n.mmRepo.GetByRealm(ctx, *ticket.RealmID)
	if err != nil {
		logger.Warn("failed to load mattermost settings for notification",
			logger.StringAttr("ticket_id", ticket.ID.String()),
			logger.ErrAttr(err),
		)
		return false, nil
	}
	if !settings.IsActive || settings.BotToken == "" {
		logger.Info("mattermost notification skipped: integration is not active",
			logger.StringAttr("ticket_id", ticket.ID.String()),
			logger.StringAttr("user_id", userID.String()),
		)
		return false, nil
	}

	user, err := n.users.GetByID(ctx, userID)
	if err != nil {
		logger.Warn("failed to load user for mattermost notification",
			logger.StringAttr("user_id", userID.String()),
			logger.ErrAttr(err),
		)
		return false, nil
	}
	if user.MattermostID == nil || *user.MattermostID == "" {
		logger.Info("mattermost notification skipped: user has no mattermost_id",
			logger.StringAttr("ticket_id", ticket.ID.String()),
			logger.StringAttr("user_id", userID.String()),
			logger.StringAttr("username", user.Username),
		)
		return false, nil
	}

	if err := n.sender.Send(settings.BotToken, settings.BotUserID, *user.MattermostID, n.format(ctx, user, ticket, notif)); err != nil {
		return false, fmt.Errorf("failed to send mattermost notification: %w", err)
	}
	logger.Info("mattermost notification sent",
		logger.StringAttr("ticket_id", ticket.ID.String()),
		logger.StringAttr("user_id", userID.String()),
		logger.StringAttr("username", user.Username),
	)
	return true, nil
}
