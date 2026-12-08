package notifications

import (
	"context"
	"fmt"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/pkg/logger"
	json "github.com/goccy/go-json"
	"github.com/google/uuid"
)

// NotifyDeadlineSoon оповещает исполнителя тикета о приближении срока (ticket.deadline_soon).
// Для каждого порога (минут до дедлайна) напоминание уходит один раз, когда до дедлайна
// осталось не больше порога; дедупликация — по существующей строке с тем же remind_before
// (см. HasDeadlineReminder). Дата срабатывания каждого порога приходит по мере приближения
// срока: на первом прогоне cron порог «догоняет», далее тикет покидает выборку после дедлайна.
// Если срок одновременно попадает в окно нескольких порогов (дедлайн уже внутри них) —
// уведомление уходит только по ближайшему (самому тесному) достигнутому неотправленному
// порогу: по одной заявке не должно приходить несколько уведомлений о том же самом сроке.
func (s *NotificationService) NotifyDeadlineSoon(ctx context.Context, ticket *models.Ticket) error {
	if ticket.Assignee == nil || ticket.DueDate == nil {
		return nil
	}

	reminders, err := s.deadlineRemindersFor(ctx, ticket.Assignee.ID)
	if err != nil {
		return err
	}

	now := time.Now()
	// Несколько порогов могут оказаться «достигнутыми» одновременно (дедлайн уже находится
	// внутри окна любого из них). От одной заявки уходит только одно уведомление — по
	// ближайшему (самому тесному) достигнутому и ещё не отправленному порогу; остальные
	// «догнались» вместе с ним и дублировать не нужно.
	bestBefore := 0
	fired := false
	for _, before := range reminders {
		if before <= 0 {
			continue
		}
		// Порог ещё не наступил — до дедлайна больше before минут.
		if now.Before(ticket.DueDate.Add(-time.Duration(before) * time.Minute)) {
			continue
		}
		sent, err := s.repo.HasDeadlineReminder(ctx, ticket.Assignee.ID, ticket.ID, before)
		if err != nil {
			return fmt.Errorf("failed to check deadline reminder: %w", err)
		}
		if sent {
			continue
		}
		if !fired || before < bestBefore {
			bestBefore = before
			fired = true
		}
	}
	if !fired {
		return nil
	}

	data, err := json.Marshal(map[string]any{
		"ticket_id":     ticket.ID.String(),
		"title":         ticket.Title,
		"remind_before": bestBefore,
	})
	if err != nil {
		return fmt.Errorf("failed to marshal deadline reminder data: %w", err)
	}

	dto := &models.CreateNotificationDTO{
		Type:  string(models.NotificationDeadlineSoon),
		Title: "Подходит срок задачи",
		Body:  ticket.Title,
		Data:  data,
	}
	delivered := s.deliver(ctx, ticket, []uuid.UUID{ticket.Assignee.ID}, dto)
	s.persistForUsers(ctx, delivered, dto)

	logger.Info("deadline soon notification processed",
		logger.StringAttr("ticket_id", ticket.ID.String()),
		logger.StringAttr("title", ticket.Title),
		logger.IntAttr("remind_before", bestBefore),
		logger.StringAttr("assignee", ticket.Assignee.ID.String()),
		logger.IntAttr("delivered", len(delivered)),
	)
	return nil
}

// GetUpcomingDeadlineTicketIDs возвращает ID активных тикетов с будущим сроком и исполнителем.
func (s *NotificationService) GetUpcomingDeadlineTicketIDs(ctx context.Context, now time.Time) ([]uuid.UUID, error) {
	return s.repo.GetUpcomingDeadlineTicketIDs(ctx, now)
}

// GetDeadlineReminders возвращает пороги напоминаний «скоро срок» пользователя. Доступно
// только участникам групп текущего реалма (только они могут быть исполнителями): иначе
// возвращается models.ErrPermissionDenied. Хранилище порогов глобальное (одно на все реалмы).
func (s *NotificationService) GetDeadlineReminders(ctx context.Context, userID, realmID uuid.UUID) ([]int, error) {
	member, err := s.isGroupMemberInRealm(ctx, userID, realmID)
	if err != nil {
		return nil, err
	}
	if !member {
		return nil, models.ErrPermissionDenied
	}
	return s.deadlineRemindersFor(ctx, userID)
}

// SaveDeadlineReminders сохраняет пороги напоминаний «скоро срок» пользователя. Гейт членства — как
// в GetDeadlineReminders. Прочие поля настройки (мастер-переключатель, категории, группы) сохраняются.
func (s *NotificationService) SaveDeadlineReminders(ctx context.Context, userID, realmID uuid.UUID, reminders []int) error {
	member, err := s.isGroupMemberInRealm(ctx, userID, realmID)
	if err != nil {
		return err
	}
	if !member {
		return models.ErrPermissionDenied
	}

	payload, err := s.parseSettings(ctx, userID)
	if err != nil {
		return err
	}
	payload.DeadlineReminders = sanitizeReminders(reminders)
	raw, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to marshal notification settings: %w", err)
	}
	return s.repo.SaveSettings(ctx, nil, userID, raw)
}

// isGroupMemberInRealm возвращает true, если пользователь состоит хотя бы в одной группе реалма.
func (s *NotificationService) isGroupMemberInRealm(ctx context.Context, userID, realmID uuid.UUID) (bool, error) {
	groupIDs, err := s.groups.GetMemberGroups(ctx, userID, &realmID)
	if err != nil {
		return false, fmt.Errorf("failed to check group membership: %w", err)
	}
	return len(groupIDs) > 0, nil
}

// sanitizeReminders нормализует список порогов: отбрасывает неположительные и дубликаты,
// сохраняя порядок. Пустой результат означает «напоминания отключены».
func sanitizeReminders(reminders []int) []int {
	seen := make(map[int]struct{}, len(reminders))
	out := make([]int, 0, len(reminders))
	for _, r := range reminders {
		if r <= 0 {
			continue
		}
		if _, ok := seen[r]; ok {
			continue
		}
		seen[r] = struct{}{}
		out = append(out, r)
	}
	return out
}

// deadlineRemindersFor возвращает пороги напоминаний «скоро срок» пользователя.
// Пустой список означает, что напоминания отключены.
func (s *NotificationService) deadlineRemindersFor(ctx context.Context, userID uuid.UUID) ([]int, error) {
	payload, err := s.parseSettings(ctx, userID)
	if err != nil {
		return nil, err
	}
	return payload.DeadlineReminders, nil
}
