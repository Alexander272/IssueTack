package equipment

import (
	"github.com/Alexander272/IssueTrack/backend/internal/services/users"
	"context"
	"fmt"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/Alexander272/IssueTrack/backend/pkg/logger"
	"github.com/google/uuid"
)


// EquipmentServiceLifeRepo — узкий срез репозитория оборудования для напоминаний
// о приближении окончания срока эксплуатации.
type EquipmentServiceLifeRepo interface {
	GetExpiringServiceLife(ctx context.Context, before time.Time) ([]*models.EquipmentServiceLifeExpiry, error)
	CanSendEquipmentReminder(ctx context.Context, equipmentID uuid.UUID, event string, minInterval time.Duration) (bool, error)
}

type ServiceLifeReminder struct {
	repo   EquipmentServiceLifeRepo
	mmRepo repository.Mattermost
	users  users.Users
	sender MattermostSender
}

type ServiceLifeReminderDeps struct {
	Repo   EquipmentServiceLifeRepo
	MMRepo repository.Mattermost
	Users  users.Users
	Sender MattermostSender
}

func NewServiceLifeReminder(deps *ServiceLifeReminderDeps) *ServiceLifeReminder {
	return &ServiceLifeReminder{
		repo:   deps.Repo,
		mmRepo: deps.MMRepo,
		users:  deps.Users,
		sender: deps.Sender,
	}
}

func (r *ServiceLifeReminder) NotifyExpiring(ctx context.Context, now time.Time, notifyBefore time.Duration) (int, error) {
	if r.repo == nil || r.mmRepo == nil || r.users == nil || r.sender == nil || notifyBefore <= 0 {
		return 0, nil
	}

	items, err := r.repo.GetExpiringServiceLife(ctx, now.Add(notifyBefore))
	if err != nil {
		return 0, fmt.Errorf("failed to get expiring service life equipment: %w", err)
	}

	sent := 0
	for _, item := range items {
		// Уведомляем только в окне [now, now+notifyBefore] и один раз за период.
		if item.ServiceLifeUntil.Before(now.Add(-24 * time.Hour)) {
			continue
		}
		ok, err := r.repo.CanSendEquipmentReminder(ctx, item.EquipmentID, "service_life_expiry", 7*24*time.Hour)
		if err != nil {
			logger.Warn("failed to check service life reminder dedup", logger.StringAttr("equipment_id", item.EquipmentID.String()), logger.ErrAttr(err))
			continue
		}
		if !ok {
			continue
		}
		delivered, err := r.notifyHolder(ctx, item)
		if err != nil {
			logger.Warn("failed to send service life reminder",
				logger.StringAttr("equipment_id", item.EquipmentID.String()),
				logger.ErrAttr(err),
			)
			continue
		}
		if delivered {
			sent++
		}
	}
	return sent, nil
}

func (r *ServiceLifeReminder) notifyHolder(ctx context.Context, item *models.EquipmentServiceLifeExpiry) (bool, error) {
	if item.HolderUserID == nil || *item.HolderUserID == uuid.Nil {
		return false, nil
	}
	if item.RealmID == uuid.Nil {
		return false, nil
	}

	settings, err := r.mmRepo.GetByRealm(ctx, item.RealmID)
	if err != nil {
		return false, fmt.Errorf("failed to load mattermost settings: %w", err)
	}
	if !settings.IsActive || settings.BotToken == "" {
		return false, nil
	}

	user, err := r.users.GetByID(ctx, *item.HolderUserID)
	if err != nil {
		logger.Warn("failed to load user for service life reminder", logger.StringAttr("user_id", item.HolderUserID.String()), logger.ErrAttr(err))
		return false, nil
	}
	if user.MattermostID == nil || *user.MattermostID == "" {
		return false, nil
	}

	subject := item.Name
	if item.TypeName != "" {
		subject = fmt.Sprintf("%s (%s)", item.Name, item.TypeName)
	}
	if item.InventoryNumber != nil && *item.InventoryNumber != "" {
		subject = fmt.Sprintf("%s №%s", subject, *item.InventoryNumber)
	}
	location := item.SiteName
	if location == "" {
		location = "не указано"
	}

	message := fmt.Sprintf("Приближается окончание срока эксплуатации\n%s\nМесто: %s\nСрок эксплуатации до: %s",
		subject, location, item.ServiceLifeUntil.Format("02.01.2006"))

	if err := r.sender.Send(settings.BotToken, settings.BotUserID, *user.MattermostID, message); err != nil {
		return false, fmt.Errorf("failed to send mattermost notification: %w", err)
	}
	logger.Info("equipment service life reminder sent",
		logger.StringAttr("equipment_id", item.EquipmentID.String()),
		logger.StringAttr("user_id", item.HolderUserID.String()),
	)
	return true, nil
}
