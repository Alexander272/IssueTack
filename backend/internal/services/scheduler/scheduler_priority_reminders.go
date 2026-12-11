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

// reminderTickPeriod — период тиков джоба напоминания: не реже раза в 5 минут.
// Фактическую частоту отправок держит дедуп сервиса (CanSendReminder от
// интервала правила), а частый тик гарантирует два свойства: редкий интервал
// (например, 24ч или 3 дня) не привязывается к часу регистрации (тик вне
// рабочего окна просто пропускается), и первое уведомление по просрочке
// не задерживается дольше 5 минут после наступления срока в рабочее время.
func reminderTickPeriod(interval time.Duration) time.Duration {
	if interval > 5*time.Minute {
		return 5 * time.Minute
	}
	return interval
}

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

// RegisterRealmReminders регистрирует джобы обоих видов напоминаний вновь
// созданного реалма по его эффективным правилам (дефолты, пока строк в БД нет).
// Хук жизненного цикла реалма; ошибка — на совести вызывающего (best-effort):
// потерянная регистрация чинится ближайшим стартом приложения.
func (s *SchedulerService) RegisterRealmReminders(ctx context.Context, realmID uuid.UUID) error {
	if s.notifications == nil {
		return nil
	}
	rules, err := s.notifications.PriorityReminderRules(ctx, realmID)
	if err != nil {
		return fmt.Errorf("failed to load priority reminder rules for realm %s: %w", realmID, err)
	}
	overdueRules, err := s.notifications.OverdueReminderRules(ctx, realmID)
	if err != nil {
		return fmt.Errorf("failed to load overdue reminder rules for realm %s: %w", realmID, err)
	}
	s.priorityMu.Lock()
	defer s.priorityMu.Unlock()
	for _, rule := range rules {
		if err := s.applyPriorityReminderLocked(rule); err != nil {
			return err
		}
	}
	for _, rule := range overdueRules {
		if err := s.applyOverdueReminderLocked(rule); err != nil {
			return err
		}
	}
	return nil
}

// UnregisterRealmReminders снимает джобы обоих видов напоминаний удалённого
// реалма. Строки настроек при этом удаляет ON DELETE CASCADE; здесь — только
// задачи, иначе джоб продолжил бы ходить по несуществующему реалу.
func (s *SchedulerService) UnregisterRealmReminders(realmID uuid.UUID) {
	s.priorityMu.Lock()
	defer s.priorityMu.Unlock()
	s.removeReminderJobsLocked(s.priorityJobs, realmID, models.PriorityReminderPriorities, "priority")
	s.removeReminderJobsLocked(s.overdueJobs, realmID, models.OverdueReminderPriorities, "overdue")
}

// removeReminderJobsLocked снимает джобы одного реестра для реалма; priorityMu уже взят.
func (s *SchedulerService) removeReminderJobsLocked(registry priorityJobRegistry, realmID uuid.UUID, priorities []models.Priority, kind string) {
	for _, priority := range priorities {
		key := priorityReminderKey{realmID: realmID, priority: priority}
		id, ok := registry[key]
		if !ok {
			continue
		}
		if err := s.cron.RemoveJob(id); err != nil {
			error_bot.BestEffort("failed to remove reminder job of deleted realm", err, map[string]string{
				"realm_id": realmID.String(),
				"priority": string(priority),
				"kind":     kind,
			})
			continue
		}
		delete(registry, key)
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
		if _, err := s.cron.Update(jobID, gocron.DurationJob(reminderTickPeriod(rule.Interval)), task); err != nil {
			return fmt.Errorf("failed to update priority reminder job %s: %w", key.priority, err)
		}
		logger.Info(fmt.Sprintf("priority-reminder job rescheduled, realm: %s, priority: %s, interval: %s, due window: %s",
			rule.RealmID, key.priority, rule.Interval, priorityReminderWindow(rule.Before)))
		return nil
	}

	job, err := s.cron.NewJob(gocron.DurationJob(reminderTickPeriod(rule.Interval)), task)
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
	// Батч: сервис сам разложит по получателям и свернёт в дайджест тем,
	// у кого тикетов больше порога, — иначе по пачке DM на каждый тик.
	tickets := make([]*models.Ticket, 0, len(ids))
	for _, id := range ids {
		ticket, err := s.tickets.GetSummary(ctx, id)
		if err != nil {
			error_bot.BestEffort("failed to load priority reminder ticket", err, map[string]string{"ticket_id": id.String()})
			continue
		}
		tickets = append(tickets, ticket)
	}
	if err := s.notifications.NotifyPriorityReminderBatch(ctx, tickets, rule); err != nil {
		error_bot.BestEffort("failed to notify priority reminders batch", err, map[string]string{
			"realm_id": realmID.String(),
			"priority": string(priority),
		})
	}
	if len(ids) > 0 {
		logger.Info(fmt.Sprintf("Found %d %s-priority tickets in realm %s", len(ids), priority, realmID))
	}
}

// RescheduleOverdueReminder приводит джоб напоминаний о просрочке к состоянию
// правила (создание/обновление/снятие), как ReschedulePriorityReminder.
func (s *SchedulerService) RescheduleOverdueReminder(_ context.Context, rule *models.OverdueReminderRule) error {
	if rule == nil {
		return nil
	}
	s.priorityMu.Lock()
	defer s.priorityMu.Unlock()
	return s.applyOverdueReminderLocked(rule)
}

// applyOverdueReminderLocked применяет правило просрочки к реестру; priorityMu уже взят.
func (s *SchedulerService) applyOverdueReminderLocked(rule *models.OverdueReminderRule) error {
	key := priorityReminderKey{realmID: rule.RealmID, priority: rule.Priority}
	jobID, exists := s.overdueJobs[key]

	if !rule.Enabled || rule.Interval <= 0 {
		if !exists {
			return nil
		}
		if err := s.cron.RemoveJob(jobID); err != nil {
			return fmt.Errorf("failed to remove overdue reminder job %s: %w", key.priority, err)
		}
		delete(s.overdueJobs, key)
		logger.Info(fmt.Sprintf("overdue-reminder job removed, realm: %s, priority: %s",
			rule.RealmID, key.priority))
		return nil
	}

	task := gocron.NewTask(s.notifyOverdueReminderJob,
		rule.RealmID, rule.Priority, rule.Interval, rule.Title, rule.EscalationAfterDays, rule.EscalationDays)
	if exists {
		if _, err := s.cron.Update(jobID, gocron.DurationJob(reminderTickPeriod(rule.Interval)), task); err != nil {
			return fmt.Errorf("failed to update overdue reminder job %s: %w", key.priority, err)
		}
		logger.Info(fmt.Sprintf("overdue-reminder job rescheduled, realm: %s, priority: %s, interval: %s",
			rule.RealmID, key.priority, rule.Interval))
		return nil
	}

	job, err := s.cron.NewJob(gocron.DurationJob(reminderTickPeriod(rule.Interval)), task)
	if err != nil {
		return fmt.Errorf("failed to create overdue reminder job %s: %w", key.priority, err)
	}
	if s.overdueJobs == nil {
		s.overdueJobs = make(priorityJobRegistry)
	}
	s.overdueJobs[key] = job.ID()
	logger.Info(fmt.Sprintf("overdue-reminder job registered, realm: %s, priority: %s, interval: %s",
		rule.RealmID, key.priority, rule.Interval))
	return nil
}

// notifyOverdueReminderJob — джоб периодического напоминания о просрочке одного
// (реалм, приоритет): выбирает просроченные активные заявки приоритета и
// напоминает по каждой через сервис уведомлений с заголовком правила.
func (s *SchedulerService) notifyOverdueReminderJob(ctx context.Context, realmID uuid.UUID, priority models.Priority, interval time.Duration, title string, escalationAfterDays, escalationDays int) {
	if !s.workingHours.Allows(time.Now()) {
		logger.Debug("overdue-reminder skipped: outside working hours",
			logger.StringAttr("realm_id", realmID.String()),
			logger.StringAttr("priority", string(priority)))
		return
	}
	ids, err := s.notifications.GetOverdueTicketIDsByPriority(ctx, realmID, priority, time.Now())
	if err != nil {
		error_bot.BestEffort("failed to get overdue reminder tickets", err, map[string]string{
			"realm_id": realmID.String(),
			"priority": string(priority),
		})
		return
	}
	rule := &models.OverdueReminderRule{
		RealmID:             realmID,
		Priority:            priority,
		Enabled:             true,
		Interval:            interval,
		Title:               title,
		EscalationAfterDays: escalationAfterDays,
		EscalationDays:      escalationDays,
	}
	// Батч: сервис сам разложит по получателям и свернёт в дайджест тем,
	// у кого тикетов больше порога, — иначе по 30 DM в час одному исполнителю.
	tickets := make([]*models.Ticket, 0, len(ids))
	for _, id := range ids {
		ticket, err := s.tickets.GetSummary(ctx, id)
		if err != nil {
			error_bot.BestEffort("failed to load overdue reminder ticket", err, map[string]string{"ticket_id": id.String()})
			continue
		}
		tickets = append(tickets, ticket)
	}
	if err := s.notifications.NotifyOverdueBatch(ctx, tickets, rule); err != nil {
		error_bot.BestEffort("failed to notify overdue reminders batch", err, map[string]string{
			"realm_id": realmID.String(),
			"priority": string(priority),
		})
	}
	if len(ids) > 0 {
		logger.Info(fmt.Sprintf("Found %d overdue %s-priority tickets in realm %s", len(ids), priority, realmID))
	}
}
