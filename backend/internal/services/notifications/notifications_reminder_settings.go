package notifications

import (
	"context"
	"fmt"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/Alexander272/IssueTrack/backend/pkg/error_bot"
	"github.com/google/uuid"
)

// GetReminderSettings возвращает обе группы настроек напоминаний реалма одним
// объектом — вкладка «Напоминания» грузит их одним запросом. Право проверяют
// вложенные геттеры (начальник области), повторная проверка здесь не нужна.
func (s *NotificationService) GetReminderSettings(ctx context.Context, actorID, realmID uuid.UUID) (*models.ReminderSettingsDTO, error) {
	active, err := s.GetPriorityReminderSettings(ctx, actorID, realmID)
	if err != nil {
		return nil, err
	}
	overdue, err := s.GetOverdueReminderSettings(ctx, actorID, realmID)
	if err != nil {
		return nil, err
	}
	return &models.ReminderSettingsDTO{
		Reminders:        active,
		OverdueReminders: overdue,
	}, nil
}

// SaveReminderSettings сохраняет обе группы настроек одной транзакцией БД
// (нет состояния «активные сохранились, просроченные нет»), затем
// перепланирует все джобы реалма. Сбой перепланирования уходит в error_bot
// и возвращается вызывающему: повторный PUT идемпотентно доводит расписание,
// а ближайший Start применит сохранённое сам.
func (s *NotificationService) SaveReminderSettings(ctx context.Context, actorID, realmID uuid.UUID, dto *models.SaveReminderSettingsDTO) (*models.ReminderSettingsDTO, error) {
	if err := s.checkReminderSupervisor(ctx, actorID, realmID); err != nil {
		return nil, err
	}
	if dto == nil {
		return nil, fmt.Errorf("%w: пустое тело настроек", models.ErrInvalidInput)
	}
	activeSettings, err := validatePriorityReminderSettings(&models.SavePriorityReminderSettingsDTO{Reminders: dto.Reminders})
	if err != nil {
		return nil, err
	}
	overdueSettings, err := validateOverdueReminderSettings(&models.SaveOverdueReminderSettingsDTO{Reminders: dto.OverdueReminders})
	if err != nil {
		return nil, err
	}

	save := func(tx repository.Tx) error {
		for _, setting := range activeSettings {
			row := &models.PriorityReminder{
				RealmID:         realmID,
				Priority:        setting.Priority,
				Enabled:         setting.Enabled,
				IntervalMinutes: setting.IntervalMinutes,
				BeforeMinutes:   setting.BeforeMinutes,
				Title:           setting.Title,
			}
			if err := s.repo.UpsertPriorityReminder(ctx, tx, row); err != nil {
				return err
			}
		}
		for _, setting := range overdueSettings {
			row := &models.OverdueReminder{
				RealmID:         realmID,
				Priority:        setting.Priority,
				Enabled:         setting.Enabled,
				IntervalMinutes: setting.IntervalMinutes,
				Title:           setting.Title,
			}
			if err := s.repo.UpsertOverdueReminder(ctx, tx, row); err != nil {
				return err
			}
		}
		return nil
	}

	if s.txManager != nil {
		if err := s.txManager.WithinTransaction(ctx, func(tx repository.Tx) error {
			return save(tx)
		}); err != nil {
			return nil, err
		}
	} else if err := save(nil); err != nil {
		return nil, err
	}

	if s.rescheduler != nil {
		for _, setting := range activeSettings {
			rule := &models.PriorityReminderRule{
				RealmID:  realmID,
				Priority: setting.Priority,
				Enabled:  setting.Enabled,
				Interval: time.Duration(setting.IntervalMinutes) * time.Minute,
				Before:   time.Duration(setting.BeforeMinutes) * time.Minute,
				Title:    setting.Title,
			}
			if err := s.rescheduler.ReschedulePriorityReminder(ctx, rule); err != nil {
				error_bot.BestEffort("failed to reschedule reminder jobs after settings save", err, map[string]string{
					"realm_id": realmID.String(),
					"priority": string(setting.Priority),
					"kind":     "priority",
				})
				return nil, fmt.Errorf("failed to reschedule reminder jobs: %w", err)
			}
		}
		for _, setting := range overdueSettings {
			rule := &models.OverdueReminderRule{
				RealmID:             realmID,
				Priority:            setting.Priority,
				Enabled:             setting.Enabled,
				Interval:            time.Duration(setting.IntervalMinutes) * time.Minute,
				Title:               setting.Title,
				EscalationAfterDays: setting.EscalationAfterDays,
				EscalationDays:      setting.EscalationDays,
			}
			if err := s.rescheduler.RescheduleOverdueReminder(ctx, rule); err != nil {
				error_bot.BestEffort("failed to reschedule reminder jobs after settings save", err, map[string]string{
					"realm_id": realmID.String(),
					"priority": string(setting.Priority),
					"kind":     "overdue",
				})
				return nil, fmt.Errorf("failed to reschedule reminder jobs: %w", err)
			}
		}
	}

	result := &models.ReminderSettingsDTO{
		Reminders:        make([]*models.PriorityReminderSettingDTO, 0, len(activeSettings)),
		OverdueReminders: make([]*models.OverdueReminderSettingDTO, 0, len(overdueSettings)),
	}
	for _, setting := range activeSettings {
		saved := *setting
		saved.Configured = true
		result.Reminders = append(result.Reminders, &saved)
	}
	for _, setting := range overdueSettings {
		saved := *setting
		saved.Configured = true
		result.OverdueReminders = append(result.OverdueReminders, &saved)
	}
	return result, nil
}
