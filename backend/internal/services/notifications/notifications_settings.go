package notifications

import (
	"context"
	"fmt"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	json "github.com/goccy/go-json"
	"github.com/google/uuid"
)

// GetSettings возвращает персональные настройки уведомлений пользователя.
func (s *NotificationService) GetSettings(ctx context.Context, userID uuid.UUID) (*models.NotificationSettings, error) {
	return s.repo.GetSettings(ctx, userID)
}

// SaveSettings сохраняет персональные настройки уведомлений пользователя.
func (s *NotificationService) SaveSettings(ctx context.Context, userID uuid.UUID, settings json.RawMessage) error {
	return s.repo.SaveSettings(ctx, nil, userID, settings)
}

// GetSettingsPayload возвращает типизированные настройки уведомлений пользователя.
// Пустые/отсутствующие настройки трактуются как значения по умолчанию.
func (s *NotificationService) GetSettingsPayload(ctx context.Context, userID uuid.UUID) (*models.NotificationSettingsPayload, error) {
	payload, err := s.parseSettings(ctx, userID)
	if err != nil {
		return nil, err
	}
	if payload.Categories == nil {
		payload.Categories = []models.CategoryNotificationSetting{}
	}
	if payload.Groups == nil {
		payload.Groups = []models.GroupNotificationSetting{}
	}
	return payload, nil
}

// SaveSettingsPayload сохраняет типизированные настройки уведомлений пользователя.
// Поля подписок (мастер-переключатель, категории, группы) замещаются пришедшими значениями,
// а существующие пороги напоминаний «скоро срок» сохраняются без изменений — страница
// подписок ими не управляет.
func (s *NotificationService) SaveSettingsPayload(ctx context.Context, userID uuid.UUID, settings *models.NotificationSettingsPayload) error {
	prev, err := s.parseSettings(ctx, userID)
	if err != nil {
		return err
	}
	if settings.Categories == nil {
		settings.Categories = []models.CategoryNotificationSetting{}
	}
	if settings.Groups == nil {
		settings.Groups = []models.GroupNotificationSetting{}
	}
	settings.DeadlineReminders = prev.DeadlineReminders
	raw, err := json.Marshal(settings)
	if err != nil {
		return fmt.Errorf("failed to marshal notification settings: %w", err)
	}
	return s.repo.SaveSettings(ctx, nil, userID, raw)
}

// parseSettings читает и типизирует персональные настройки уведомлений пользователя.
// Пустые/отсутствующие настройки трактуются как значения по умолчанию.
func (s *NotificationService) parseSettings(ctx context.Context, userID uuid.UUID) (*models.NotificationSettingsPayload, error) {
	settings, err := s.repo.GetSettings(ctx, userID)
	if err != nil {
		return nil, err
	}
	payload := models.DefaultNotificationSettings()
	if len(settings.Settings) > 0 {
		//nolint:errcheck // при битых данных остаются дефолты
		json.Unmarshal(settings.Settings, payload)
	}
	return payload, nil
}

// subscribersByEvent возвращает подписанных на заявку пользователей, у которых для категории
// тикета включено событие event (status/comment/overdue). Если у тикета нет категории —
// возвращает всех подписанных.
func (s *NotificationService) subscribersByEvent(ctx context.Context, ticket *models.Ticket, event string) ([]uuid.UUID, error) {
	if ticket.Category == nil {
		return s.subscriptions.GetByTicket(ctx, ticket.ID)
	}
	return s.subscriptions.GetSubscribersByEvent(ctx, ticket.ID, ticket.Category.ID, models.EventFieldName(event))
}

// notifEnabled возвращает true, если у пользователя включён мастер-переключатель уведомлений
// (settings.enabled). По умолчанию (нет настроек) — включён.
func (s *NotificationService) notifEnabled(ctx context.Context, userID uuid.UUID) (bool, error) {
	settings, err := s.repo.GetSettings(ctx, userID)
	if err != nil {
		return false, err
	}
	var payload models.NotificationSettingsPayload
	if len(settings.Settings) > 0 {
		//nolint:errcheck // при битых данных остаётся дефолт
		json.Unmarshal(settings.Settings, &payload)
	}
	return payload.Enabled, nil
}

// autoSubscribeOnCreate подписывает на создаваемую заявку надзителей реалма и менеджера группы
// (у кого включены уведомления) и возвращает их ID, чтобы они получили уведомление о создании.
func (s *NotificationService) autoSubscribeOnCreate(ctx context.Context, ticket *models.Ticket) ([]uuid.UUID, error) {
	candidates := make(map[uuid.UUID]struct{})

	if ticket.RealmID != nil {
		supervisors, err := s.realmSupervisors.GetRealmSupervisors(ctx, *ticket.RealmID)
		if err != nil {
			return nil, err
		}
		for _, id := range supervisors {
			candidates[id] = struct{}{}
		}
	}

	if ticket.Group != nil {
		group, err := s.groups.GetByID(ctx, &models.GetGroupDTO{ID: ticket.Group.ID})
		if err != nil {
			return nil, err
		}
		if group.ManagerID != nil {
			candidates[*group.ManagerID] = struct{}{}
		}
	}

	var subscribed []uuid.UUID
	for id := range candidates {
		enabled, err := s.notifEnabled(ctx, id)
		if err != nil {
			continue
		}
		if !enabled {
			continue
		}
		if err := s.subscriptions.SubscribeInternal(ctx, ticket.ID, id); err != nil {
			return nil, err
		}
		subscribed = append(subscribed, id)
	}
	return subscribed, nil
}
