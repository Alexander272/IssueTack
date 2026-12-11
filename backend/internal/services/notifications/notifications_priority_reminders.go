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

// Границы настроек напоминаний по приоритету (минуты): нижняя граница интервала
// защищает от спам-конфигурации «каждую минуту», верхняя — от абсурдных значений
// из опечатки в UI. Окно до срока ограничено 30 днями.
const (
	priorityReminderMinIntervalMinutes = 5
	priorityReminderMaxIntervalMinutes = 7 * 24 * 60
	priorityReminderMaxBeforeMinutes   = 30 * 24 * 60
	priorityReminderMaxTitleRunes      = 200
)

// priorityReminderDefaults возвращает дефолты конфига; без deps (тесты, ручная сборка) —
// хардкод, совпадающий с env-default в config.TicketConfig.
func (s *NotificationService) priorityReminderDefaults() models.PriorityReminderDefaults {
	if s.reminderDefaults != nil {
		return *s.reminderDefaults
	}
	return models.PriorityReminderDefaults{
		HighInterval:   3 * time.Hour,
		UrgentInterval: time.Hour,
		Before:         72 * time.Hour,
	}
}

// defaultReminderRule собирает правило приоритета из дефолтов конфига.
func (s *NotificationService) defaultReminderRule(realmID uuid.UUID, priority models.Priority) *models.PriorityReminderRule {
	d := s.priorityReminderDefaults()
	rule := &models.PriorityReminderRule{
		RealmID:  realmID,
		Priority: priority,
		Before:   d.Before,
		Title:    models.PriorityReminderTitle(priority),
	}
	switch priority {
	case models.PriorityHigh:
		rule.Interval = d.HighInterval
	case models.PriorityUrgent:
		rule.Interval = d.UrgentInterval
	}
	rule.Enabled = rule.Interval > 0
	return rule
}

// SetPriorityReminderRescheduler подключает перепланирование джобов напоминаний
// после сохранения настроек из UI. Позднее связывание: планировщик зависит от
// этого сервиса, а не наоборот. nil допустим — настройки просто сохранятся в БД
// и применятся при следующем старте.
func (s *NotificationService) SetPriorityReminderRescheduler(r PriorityReminderRescheduler) {
	s.rescheduler = r
}

// checkReminderSupervisor: настройки напоминаний реалма меняет только начальник
// области. Проверка — Casbin-предикат единого объекта доступа (как у рассылки
// бота и capabilities фронта): списочный GetRealmSupervisors тут не подходит —
// его SQL ищет буквальные category/site:write и не видит wildcard-грант root
// (*:*), из-за чего фронт показывал бы вкладку, а бэкенд отказывал.
func (s *NotificationService) checkReminderSupervisor(ctx context.Context, actorID, realmID uuid.UUID) error {
	if s.supervisorChecker == nil {
		return models.ErrPermissionDenied
	}
	ok, err := s.supervisorChecker.IsRealmSupervisor(ctx, actorID, realmID.String())
	if err != nil {
		return fmt.Errorf("failed to check realm supervisor: %w", err)
	}
	if !ok {
		return models.ErrPermissionDenied
	}
	return nil
}

// PriorityReminderRules возвращает эффективные правила реалма: сохранённые строки,
// дополненные дефолтами конфига для отсутствующих приоритетов.
func (s *NotificationService) PriorityReminderRules(ctx context.Context, realmID uuid.UUID) ([]*models.PriorityReminderRule, error) {
	stored, err := s.repo.GetPriorityReminders(ctx, realmID)
	if err != nil {
		return nil, err
	}
	byPriority := make(map[models.Priority]*models.PriorityReminder, len(stored))
	for _, row := range stored {
		byPriority[row.Priority] = row
	}

	rules := make([]*models.PriorityReminderRule, 0, len(models.PriorityReminderPriorities))
	for _, priority := range models.PriorityReminderPriorities {
		if row, ok := byPriority[priority]; ok {
			rules = append(rules, &models.PriorityReminderRule{
				RealmID:  realmID,
				Priority: priority,
				Enabled:  row.Enabled,
				Interval: time.Duration(row.IntervalMinutes) * time.Minute,
				Before:   time.Duration(row.BeforeMinutes) * time.Minute,
				Title:    row.Title,
			})
			continue
		}
		rules = append(rules, s.defaultReminderRule(realmID, priority))
	}
	return rules, nil
}

// ListPriorityReminderRules возвращает эффективные правила всех активных реалмов
// одной выборкой репозитория (для регистрации джобов в Start планировщика).
func (s *NotificationService) ListPriorityReminderRules(ctx context.Context) ([]*models.PriorityReminderRule, error) {
	return s.repo.ListEffectivePriorityReminders(ctx, s.priorityReminderDefaults())
}

// GetPriorityReminderSettings возвращает настройки реалма для UI: сохранённые
// значения либо дефолты конфига (Configured=false). Только начальник области.
func (s *NotificationService) GetPriorityReminderSettings(ctx context.Context, actorID, realmID uuid.UUID) ([]*models.PriorityReminderSettingDTO, error) {
	if err := s.checkReminderSupervisor(ctx, actorID, realmID); err != nil {
		return nil, err
	}
	stored, err := s.repo.GetPriorityReminders(ctx, realmID)
	if err != nil {
		return nil, err
	}
	byPriority := make(map[models.Priority]*models.PriorityReminder, len(stored))
	for _, row := range stored {
		byPriority[row.Priority] = row
	}

	settings := make([]*models.PriorityReminderSettingDTO, 0, len(models.PriorityReminderPriorities))
	for _, priority := range models.PriorityReminderPriorities {
		if row, ok := byPriority[priority]; ok {
			settings = append(settings, &models.PriorityReminderSettingDTO{
				Priority:        priority,
				Enabled:         row.Enabled,
				IntervalMinutes: row.IntervalMinutes,
				BeforeMinutes:   row.BeforeMinutes,
				Title:           row.Title,
				Configured:      true,
			})
			continue
		}
		def := s.defaultReminderRule(realmID, priority)
		settings = append(settings, &models.PriorityReminderSettingDTO{
			Priority:        priority,
			Enabled:         def.Enabled,
			IntervalMinutes: int(def.Interval / time.Minute),
			BeforeMinutes:   int(def.Before / time.Minute),
			Title:           def.Title,
		})
	}
	return settings, nil
}

// SavePriorityReminderSettings сохраняет полный набор настроек реалма и
// перепланирует его джобы. Сначала БД, затем расписание: при сбое
// перепланирования ошибка уходит в error_bot и возвращается вызывающему —
// повторный PUT идемпотентно доведёт расписание до сохранённого состояния
// (а ближайший Start применит его сам).
func (s *NotificationService) SavePriorityReminderSettings(ctx context.Context, actorID, realmID uuid.UUID, dto *models.SavePriorityReminderSettingsDTO) ([]*models.PriorityReminderSettingDTO, error) {
	if err := s.checkReminderSupervisor(ctx, actorID, realmID); err != nil {
		return nil, err
	}
	settings, err := validatePriorityReminderSettings(dto)
	if err != nil {
		return nil, err
	}

	for _, setting := range settings {
		row := &models.PriorityReminder{
			RealmID:         realmID,
			Priority:        setting.Priority,
			Enabled:         setting.Enabled,
			IntervalMinutes: setting.IntervalMinutes,
			BeforeMinutes:   setting.BeforeMinutes,
			Title:           setting.Title,
		}
		if err := s.repo.UpsertPriorityReminder(ctx, nil, row); err != nil {
			return nil, err
		}
	}

	if s.rescheduler != nil {
		for _, setting := range settings {
			rule := &models.PriorityReminderRule{
				RealmID:  realmID,
				Priority: setting.Priority,
				Enabled:  setting.Enabled,
				Interval: time.Duration(setting.IntervalMinutes) * time.Minute,
				Before:   time.Duration(setting.BeforeMinutes) * time.Minute,
				Title:    setting.Title,
			}
			if err := s.rescheduler.ReschedulePriorityReminder(ctx, rule); err != nil {
				error_bot.BestEffort("failed to reschedule priority reminder jobs after settings save", err, map[string]string{
					"realm_id": realmID.String(),
					"priority": string(setting.Priority),
				})
				return nil, fmt.Errorf("failed to reschedule priority reminder jobs: %w", err)
			}
		}
	}

	result := make([]*models.PriorityReminderSettingDTO, 0, len(settings))
	for _, setting := range settings {
		saved := *setting
		saved.Configured = true
		result = append(result, &saved)
	}
	return result, nil
}

// validatePriorityReminderSettings проверяет тело PUT: полный набор приоритетов
// без дублей, интервал и окно в границах, заголовок непустой и не длиннее лимита.
// Возвращает нормализованные настройки (заголовок обрезан по краям).
func validatePriorityReminderSettings(dto *models.SavePriorityReminderSettingsDTO) ([]*models.PriorityReminderSettingDTO, error) {
	if dto == nil || len(dto.Reminders) != len(models.PriorityReminderPriorities) {
		return nil, fmt.Errorf("%w: нужны настройки всех приоритетов напоминаний", models.ErrInvalidInput)
	}

	seen := make(map[models.Priority]struct{}, len(dto.Reminders))
	settings := make([]*models.PriorityReminderSettingDTO, 0, len(dto.Reminders))
	for _, reminder := range dto.Reminders {
		if reminder == nil {
			return nil, fmt.Errorf("%w: пустая настройка приоритета", models.ErrInvalidInput)
		}
		known := false
		for _, priority := range models.PriorityReminderPriorities {
			if reminder.Priority == priority {
				known = true
				break
			}
		}
		if !known {
			return nil, fmt.Errorf("%w: неподдерживаемый приоритет напоминаний %q", models.ErrInvalidInput, reminder.Priority)
		}
		if _, dup := seen[reminder.Priority]; dup {
			return nil, fmt.Errorf("%w: повторная настройка приоритета %q", models.ErrInvalidInput, reminder.Priority)
		}
		seen[reminder.Priority] = struct{}{}

		if reminder.IntervalMinutes < priorityReminderMinIntervalMinutes || reminder.IntervalMinutes > priorityReminderMaxIntervalMinutes {
			return nil, fmt.Errorf("%w: интервал напоминаний должен быть от %d до %d минут",
				models.ErrInvalidInput, priorityReminderMinIntervalMinutes, priorityReminderMaxIntervalMinutes)
		}
		if reminder.BeforeMinutes < 0 || reminder.BeforeMinutes > priorityReminderMaxBeforeMinutes {
			return nil, fmt.Errorf("%w: окно до срока должно быть от 0 до %d минут",
				models.ErrInvalidInput, priorityReminderMaxBeforeMinutes)
		}

		title := strings.TrimSpace(reminder.Title)
		if title == "" {
			return nil, fmt.Errorf("%w: заголовок напоминания не может быть пустым", models.ErrInvalidInput)
		}
		if utf8.RuneCountInString(title) > priorityReminderMaxTitleRunes {
			return nil, fmt.Errorf("%w: заголовок напоминания длиннее %d символов",
				models.ErrInvalidInput, priorityReminderMaxTitleRunes)
		}

		normalized := *reminder
		normalized.Title = title
		normalized.Configured = false
		settings = append(settings, &normalized)
	}
	return settings, nil
}
