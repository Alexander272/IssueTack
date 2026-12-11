package notifications

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/pkg/error_bot"
	"github.com/google/uuid"
)

// defaultOverdueRule собирает правило просрочки приоритета из дефолтов лестницы.
func defaultOverdueRule(realmID uuid.UUID, priority models.Priority) *models.OverdueReminderRule {
	defaults := models.DefaultOverdueReminderDefaults()
	interval := defaults.Interval(priority)
	return &models.OverdueReminderRule{
		RealmID:             realmID,
		Priority:            priority,
		Enabled:             interval > 0,
		Interval:            interval,
		Title:               models.OverdueReminderDefaultTitle,
		EscalationAfterDays: defaults.EscalationAfterDays(priority),
		EscalationDays:      defaults.EscalationDays,
	}
}

// OverdueReminderRules возвращает эффективные правила просрочки реалма:
// сохранённые строки, дополненные дефолтами лестницы для отсутствующих приоритетов.
func (s *NotificationService) OverdueReminderRules(ctx context.Context, realmID uuid.UUID) ([]*models.OverdueReminderRule, error) {
	stored, err := s.repo.GetOverdueReminders(ctx, realmID)
	if err != nil {
		return nil, err
	}
	byPriority := make(map[models.Priority]*models.OverdueReminder, len(stored))
	for _, row := range stored {
		byPriority[row.Priority] = row
	}

	rules := make([]*models.OverdueReminderRule, 0, len(models.OverdueReminderPriorities))
	for _, priority := range models.OverdueReminderPriorities {
		if row, ok := byPriority[priority]; ok {
			rules = append(rules, &models.OverdueReminderRule{
				RealmID:             realmID,
				Priority:            priority,
				Enabled:             row.Enabled,
				Interval:            time.Duration(row.IntervalMinutes) * time.Minute,
				Title:               row.Title,
				EscalationAfterDays: row.EscalationAfterDays,
				EscalationDays:      row.EscalationDays,
			})
			continue
		}
		rules = append(rules, defaultOverdueRule(realmID, priority))
	}
	return rules, nil
}

// ListOverdueReminderRules возвращает эффективные правила просрочки всех активных
// реалмов одной выборкой репозитория (для регистрации джобов в Start планировщика).
func (s *NotificationService) ListOverdueReminderRules(ctx context.Context) ([]*models.OverdueReminderRule, error) {
	return s.repo.ListEffectiveOverdueReminders(ctx, models.DefaultOverdueReminderDefaults())
}

// GetOverdueReminderSettings возвращает настройки просрочки реалма для UI:
// сохранённые значения либо дефолты лестницы (Configured=false). Только начальник области.
func (s *NotificationService) GetOverdueReminderSettings(ctx context.Context, actorID, realmID uuid.UUID) ([]*models.OverdueReminderSettingDTO, error) {
	if err := s.checkReminderSupervisor(ctx, actorID, realmID); err != nil {
		return nil, err
	}
	stored, err := s.repo.GetOverdueReminders(ctx, realmID)
	if err != nil {
		return nil, err
	}
	byPriority := make(map[models.Priority]*models.OverdueReminder, len(stored))
	for _, row := range stored {
		byPriority[row.Priority] = row
	}

	settings := make([]*models.OverdueReminderSettingDTO, 0, len(models.OverdueReminderPriorities))
	for _, priority := range models.OverdueReminderPriorities {
		if row, ok := byPriority[priority]; ok {
			settings = append(settings, &models.OverdueReminderSettingDTO{
				Priority:            priority,
				Enabled:             row.Enabled,
				IntervalMinutes:     row.IntervalMinutes,
				Title:               row.Title,
				EscalationAfterDays: row.EscalationAfterDays,
				EscalationDays:      row.EscalationDays,
				Configured:          true,
			})
			continue
		}
		def := defaultOverdueRule(realmID, priority)
		settings = append(settings, &models.OverdueReminderSettingDTO{
			Priority:            priority,
			Enabled:             def.Enabled,
			IntervalMinutes:     int(def.Interval / time.Minute),
			Title:               def.Title,
			EscalationAfterDays: def.EscalationAfterDays,
			EscalationDays:      def.EscalationDays,
		})
	}
	return settings, nil
}

// SaveOverdueReminderSettings сохраняет полный набор настроек просрочки реалма и
// перепланирует его джобы (сначала БД, затем расписание — как у активных напоминаний).
func (s *NotificationService) SaveOverdueReminderSettings(ctx context.Context, actorID, realmID uuid.UUID, dto *models.SaveOverdueReminderSettingsDTO) ([]*models.OverdueReminderSettingDTO, error) {
	if err := s.checkReminderSupervisor(ctx, actorID, realmID); err != nil {
		return nil, err
	}
	settings, err := validateOverdueReminderSettings(dto)
	if err != nil {
		return nil, err
	}

	for _, setting := range settings {
		row := &models.OverdueReminder{
			RealmID:         realmID,
			Priority:        setting.Priority,
			Enabled:         setting.Enabled,
			IntervalMinutes: setting.IntervalMinutes,
			Title:           setting.Title,
		}
		if err := s.repo.UpsertOverdueReminder(ctx, nil, row); err != nil {
			return nil, err
		}
	}

	if s.rescheduler != nil {
		for _, setting := range settings {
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
				error_bot.BestEffort("failed to reschedule overdue reminder jobs after settings save", err, map[string]string{
					"realm_id": realmID.String(),
					"priority": string(setting.Priority),
				})
				return nil, fmt.Errorf("failed to reschedule overdue reminder jobs: %w", err)
			}
		}
	}

	result := make([]*models.OverdueReminderSettingDTO, 0, len(settings))
	for _, setting := range settings {
		saved := *setting
		saved.Configured = true
		result = append(result, &saved)
	}
	return result, nil
}

// validateOverdueReminderSettings проверяет тело PUT: все приоритеты без дублей,
// интервал в границах, заголовок непустой и не длиннее лимита.
func validateOverdueReminderSettings(dto *models.SaveOverdueReminderSettingsDTO) ([]*models.OverdueReminderSettingDTO, error) {
	if dto == nil || len(dto.Reminders) != len(models.OverdueReminderPriorities) {
		return nil, fmt.Errorf("%w: нужны настройки всех приоритетов просрочки", models.ErrInvalidInput)
	}

	seen := make(map[models.Priority]struct{}, len(dto.Reminders))
	settings := make([]*models.OverdueReminderSettingDTO, 0, len(dto.Reminders))
	for _, reminder := range dto.Reminders {
		if reminder == nil {
			return nil, fmt.Errorf("%w: пустая настройка приоритета", models.ErrInvalidInput)
		}
		known := false
		for _, priority := range models.OverdueReminderPriorities {
			if reminder.Priority == priority {
				known = true
				break
			}
		}
		if !known {
			return nil, fmt.Errorf("%w: неподдерживаемый приоритет просрочки %q", models.ErrInvalidInput, reminder.Priority)
		}
		if _, dup := seen[reminder.Priority]; dup {
			return nil, fmt.Errorf("%w: повторная настройка приоритета %q", models.ErrInvalidInput, reminder.Priority)
		}
		seen[reminder.Priority] = struct{}{}

		if reminder.IntervalMinutes < priorityReminderMinIntervalMinutes || reminder.IntervalMinutes > priorityReminderMaxIntervalMinutes {
			return nil, fmt.Errorf("%w: интервал напоминаний о просрочке должен быть от %d до %d минут",
				models.ErrInvalidInput, priorityReminderMinIntervalMinutes, priorityReminderMaxIntervalMinutes)
		}
		if reminder.EscalationAfterDays < 0 || reminder.EscalationAfterDays > 365 {
			return nil, fmt.Errorf("%w: порог эскалации должен быть от 0 до 365 дней", models.ErrInvalidInput)
		}
		if reminder.EscalationDays < 0 || reminder.EscalationDays > 30 {
			return nil, fmt.Errorf("%w: периодичность эскалации должна быть от 0 до 30 дней", models.ErrInvalidInput)
		}

		title := strings.TrimSpace(reminder.Title)
		if title == "" {
			return nil, fmt.Errorf("%w: заголовок напоминания о просрочке не может быть пустым", models.ErrInvalidInput)
		}
		if utf8.RuneCountInString(title) > priorityReminderMaxTitleRunes {
			return nil, fmt.Errorf("%w: заголовок напоминания о просрочке длиннее %d символов",
				models.ErrInvalidInput, priorityReminderMaxTitleRunes)
		}

		normalized := *reminder
		normalized.Title = title
		normalized.Configured = false
		settings = append(settings, &normalized)
	}
	return settings, nil
}
