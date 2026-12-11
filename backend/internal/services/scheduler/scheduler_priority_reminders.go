package scheduler

import (
	"context"
	"fmt"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/pkg/error_bot"
	"github.com/Alexander272/IssueTrack/backend/pkg/logger"
	"github.com/go-co-op/gocron/v2"
	"github.com/google/uuid"
)

// priorityReminderKey — ключ задачи напоминания по приоритету в реестре
// планировщика: один джоб на пару (реалм, приоритет).
type priorityReminderKey struct {
	realmID  uuid.UUID
	priority models.Priority
}

// priorityJobRegistry — реестр id живых джобов напоминаний (защищён priorityMu).
type priorityJobRegistry map[priorityReminderKey]uuid.UUID

// priorityReminderWindow форматирует окно до срока для лога.
func priorityReminderWindow(before time.Duration) string {
	if before <= 0 {
		return "unlimited"
	}
	return before.String()
}

// ReschedulePriorityReminder приводит джоб правила к его текущему состоянию:
// выключенное правило снимает задачу, включённое создаёт либо обновляет
// существующую (gocron.Update сохраняет id задачи, меняет только расписание
// и аргументы). Вызывается сервисом уведомлений после сохранения настроек
// из UI и при регистрации реалма.
func (s *SchedulerService) ReschedulePriorityReminder(_ context.Context, rule *models.PriorityReminderRule) error {
	if rule == nil {
		return nil
	}
	s.priorityMu.Lock()
	defer s.priorityMu.Unlock()
	return s.applyPriorityReminderLocked(rule)
}

// RegisterRealmPriorityReminders регистрирует джобы напоминаний вновь созданного
// реалма по его эффективным правилам (дефолты конфига, пока строки в БД нет).
// Хук жизненного цикла реалма; ошибка — на совести вызывающего (best-effort):
// потерянная регистрация чинится ближайшим стартом приложения.
func (s *SchedulerService) RegisterRealmPriorityReminders(ctx context.Context, realmID uuid.UUID) error {
	if s.notifications == nil {
		return nil
	}
	rules, err := s.notifications.PriorityReminderRules(ctx, realmID)
	if err != nil {
		return fmt.Errorf("failed to load priority reminder rules for realm %s: %w", realmID, err)
	}
	s.priorityMu.Lock()
	defer s.priorityMu.Unlock()
	for _, rule := range rules {
		if err := s.applyPriorityReminderLocked(rule); err != nil {
			return err
		}
	}
	return nil
}

// UnregisterRealmPriorityReminders снимает джобы напоминаний удалённого реалма.
// Строки настроек при этом удаляет ON DELETE CASCADE; здесь — только задачи,
// иначе джоб продолжил бы ходить по несуществующему реалу.
func (s *SchedulerService) UnregisterRealmPriorityReminders(realmID uuid.UUID) {
	s.priorityMu.Lock()
	defer s.priorityMu.Unlock()
	for _, priority := range models.PriorityReminderPriorities {
		key := priorityReminderKey{realmID: realmID, priority: priority}
		id, ok := s.priorityJobs[key]
		if !ok {
			continue
		}
		if err := s.cron.RemoveJob(id); err != nil {
			error_bot.BestEffort("failed to remove priority reminder job of deleted realm", err, map[string]string{
				"realm_id": realmID.String(),
				"priority": string(priority),
			})
			continue
		}
		delete(s.priorityJobs, key)
	}
}

// applyPriorityReminderLocked применяет правило к реестру; priorityMu уже взят.
func (s *SchedulerService) applyPriorityReminderLocked(rule *models.PriorityReminderRule) error {
	key := priorityReminderKey{realmID: rule.RealmID, priority: rule.Priority}
	jobID, exists := s.priorityJobs[key]

	if !rule.Enabled || rule.Interval <= 0 {
		if !exists {
			return nil
		}
		if err := s.cron.RemoveJob(jobID); err != nil {
			return fmt.Errorf("failed to remove priority reminder job %s: %w", key.priority, err)
		}
		delete(s.priorityJobs, key)
		logger.Info(fmt.Sprintf("priority-reminder job removed, realm: %s, priority: %s",
			rule.RealmID, key.priority))
		return nil
	}

	task := gocron.NewTask(s.notifyPriorityReminderJob,
		rule.RealmID, rule.Priority, rule.Interval, rule.Before, rule.Title)
	if exists {
		if _, err := s.cron.Update(jobID, gocron.DurationJob(rule.Interval), task); err != nil {
			return fmt.Errorf("failed to update priority reminder job %s: %w", key.priority, err)
		}
		logger.Info(fmt.Sprintf("priority-reminder job rescheduled, realm: %s, priority: %s, interval: %s, due window: %s",
			rule.RealmID, key.priority, rule.Interval, priorityReminderWindow(rule.Before)))
		return nil
	}

	job, err := s.cron.NewJob(gocron.DurationJob(rule.Interval), task)
	if err != nil {
		return fmt.Errorf("failed to create priority reminder job %s: %w", key.priority, err)
	}
	if s.priorityJobs == nil {
		s.priorityJobs = make(priorityJobRegistry)
	}
	s.priorityJobs[key] = job.ID()
	logger.Info(fmt.Sprintf("priority-reminder job registered, realm: %s, priority: %s, interval: %s, due window: %s",
		rule.RealmID, key.priority, rule.Interval, priorityReminderWindow(rule.Before)))
	return nil
}

// notifyPriorityReminderJob — джоб периодического напоминания одного
// (реалм, приоритет): выбирает активные заявки реалма в окне до срока и
// напоминает по каждой через сервис уведомлений с заголовком правила.
func (s *SchedulerService) notifyPriorityReminderJob(ctx context.Context, realmID uuid.UUID, priority models.Priority, interval, before time.Duration, title string) {
	if !s.workingHours.Allows(time.Now()) {
		logger.Debug("priority-reminder skipped: outside working hours",
			logger.StringAttr("realm_id", realmID.String()),
			logger.StringAttr("priority", string(priority)))
		return
	}
	ids, err := s.notifications.GetActiveByPriority(ctx, realmID, priority, before)
	if err != nil {
		error_bot.BestEffort("failed to get priority reminder tickets", err, map[string]string{
			"realm_id": realmID.String(),
			"priority": string(priority),
		})
		return
	}
	rule := &models.PriorityReminderRule{
		RealmID:  realmID,
		Priority: priority,
		Enabled:  true,
		Interval: interval,
		Before:   before,
		Title:    title,
	}
	for _, id := range ids {
		ticket, err := s.tickets.GetSummary(ctx, id)
		if err != nil {
			error_bot.BestEffort("failed to load priority reminder ticket", err, map[string]string{"ticket_id": id.String()})
			continue
		}
		if err := s.notifications.NotifyPriorityReminder(ctx, ticket, rule); err != nil {
			error_bot.BestEffort("failed to notify priority reminder", err, map[string]string{"ticket_id": id.String()})
		}
	}
	if len(ids) > 0 {
		logger.Info(fmt.Sprintf("Found %d %s-priority tickets in realm %s", len(ids), priority, realmID))
	}
}
