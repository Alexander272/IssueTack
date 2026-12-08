package notifications

import (
	"context"
	"fmt"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository/postgres"
	"github.com/Alexander272/IssueTrack/backend/pkg/logger"
	"github.com/Alexander272/IssueTrack/backend/pkg/ws_hub"
	"github.com/google/uuid"
)

// SendUnread отправляет клиенту непрочитанные уведомления и помечает их прочитанными.
func (s *NotificationService) SendUnread(ctx context.Context, client *ws_hub.Client) error {
	notifications, err := s.repo.GetUnread(ctx, client.UserID)
	if err != nil {
		return fmt.Errorf("failed to get unread notifications: %w", err)
	}

	for _, n := range notifications {
		if err := client.SendJSON("notification", n); err != nil {
			logger.Warn("failed to send unread notification", logger.StringAttr("user_id", client.UserID.String()), logger.ErrAttr(err))
		}
	}

	if len(notifications) > 0 {
		if err := s.repo.MarkAllRead(ctx, nil, client.UserID); err != nil {
			logger.Warn("failed to mark notifications as read", logger.StringAttr("user_id", client.UserID.String()), logger.ErrAttr(err))
		}
	}

	return nil
}

// persist сохраняет уведомление в БД. Запись выполняется в отдельной транзакции на каждого
// получателя, чтобы сбой одного не откатывал создание уведомлений остальным.
func (s *NotificationService) persist(ctx context.Context, dto *models.CreateNotificationDTO) error {
	return s.txManager.WithinTransaction(ctx, func(tx postgres.Tx) error {
		if err := s.repo.Create(ctx, tx, dto); err != nil {
			return fmt.Errorf("failed to create notification: %w", err)
		}
		return nil
	})
}

// persistForUsers сохраняет уведомление каждому доставленному получателю. Запись выполняется
// только для тех, кого канал фактически обслужил (см. deliver) — это одновременно и фиксация
// факта доставки, и дедупликация для повторных прогонов (overdue). Ошибки записи логируются.
func (s *NotificationService) persistForUsers(ctx context.Context, userIDs []uuid.UUID, dto *models.CreateNotificationDTO) {
	for _, userID := range userIDs {
		dto.UserID = userID
		if err := s.persist(ctx, dto); err != nil {
			logger.Warn("failed to save notification", logger.StringAttr("user_id", userID.String()), logger.ErrAttr(err))
		}
	}
}

// deliver рассылает уведомление по всем включённым каналам (best-effort) и возвращает
// получателей, которым реально доставлено хотя бы одним каналом. Для необслуженных (нет
// адреса/интеграции или сбой канала) строка в БД не создаётся — уведомление будет
// повторно предложено на следующей попытке (для overdue — на следующем прогоне cron).
// Ошибки каналов лишь логируются, пострадавшие получатели доставленными не считаются.
func (s *NotificationService) deliver(ctx context.Context, ticket *models.Ticket, userIDs []uuid.UUID, dto *models.CreateNotificationDTO) []uuid.UUID {
	deliveredByUser := make(map[uuid.UUID]struct{})
	for _, ch := range s.channels {
		for _, userID := range userIDs {
			ok, err := ch.Notify(ctx, userID, dto, ticket)
			switch {
			case err != nil:
				logger.Warn("failed to deliver notification",
					logger.StringAttr("channel", ch.Name()),
					logger.StringAttr("ticket_id", ticket.ID.String()),
					logger.StringAttr("user_id", userID.String()),
					logger.ErrAttr(err),
				)
			case ok:
				deliveredByUser[userID] = struct{}{}
			}
		}
	}
	if len(deliveredByUser) == 0 {
		return nil
	}
	return recipientsToSlice(deliveredByUser)
}

// recipientsToSlice превращает множество получателей в слайс.
