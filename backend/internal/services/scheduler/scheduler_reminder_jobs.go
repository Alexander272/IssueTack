package scheduler

import (
	"context"
	"fmt"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/pkg/error_bot"
	"github.com/Alexander272/IssueTrack/backend/pkg/logger"
)

// favoriteCleanupJob — фоновая задача cron: страховочная очистка «закреплённых»
// (temporary) избранных на «замороженных» заявках. Основная очистка идёт в момент
// смены статуса (TicketService.Update / AutoCloseResolved), джоб добирает строки,
// оставшиеся от прежних версий и пропущенных запусков.
func (s *SchedulerService) favoriteCleanupJob(ctx context.Context) {
	if s.favorites == nil {
		return
	}
	n, err := s.favorites.CleanupTemporary(ctx)
	if err != nil {
		error_bot.BestEffort("failed to cleanup temporary favorites", err, nil)
		return
	}
	if n > 0 {
		logger.Info(fmt.Sprintf("Cleaned up %d temporary favorites", n))
	}
}

// priorityReminderWindow форматирует окно до срока для стартового лога.
func priorityReminderWindow(before time.Duration) string {
	if before <= 0 {
		return "unlimited"
	}
	return before.String()
}

func (s *SchedulerService) notifyHighPriorityJob(ctx context.Context, interval, before time.Duration) {
	if !s.workingHours.Allows(time.Now()) {
		logger.Debug("high-priority-reminder skipped: outside working hours")
		return
	}
	ids, err := s.notifications.GetActiveByPriorityGlobal(ctx, models.PriorityHigh, before)
	if err != nil {
		error_bot.BestEffort("failed to get high-priority tickets", err, nil)
		return
	}
	for _, id := range ids {
		ticket, err := s.tickets.GetSummary(ctx, id)
		if err != nil {
			error_bot.BestEffort("failed to load high-priority ticket", err, map[string]string{"ticket_id": id.String()})
			continue
		}
		if err := s.notifications.NotifyReminderHigh(ctx, ticket, interval); err != nil {
			error_bot.BestEffort("failed to notify reminder high", err, map[string]string{"ticket_id": id.String()})
		}
	}
	if len(ids) > 0 {
		logger.Info(fmt.Sprintf("Found %d high-priority tickets", len(ids)))
	}
}

func (s *SchedulerService) notifyUrgentPriorityJob(ctx context.Context, interval, before time.Duration) {
	if !s.workingHours.Allows(time.Now()) {
		logger.Debug("urgent-priority-reminder skipped: outside working hours")
		return
	}
	ids, err := s.notifications.GetActiveByPriorityGlobal(ctx, models.PriorityUrgent, before)
	if err != nil {
		error_bot.BestEffort("failed to get critical-priority tickets", err, nil)
		return
	}
	for _, id := range ids {
		ticket, err := s.tickets.GetSummary(ctx, id)
		if err != nil {
			error_bot.BestEffort("failed to load critical-priority ticket", err, map[string]string{"ticket_id": id.String()})
			continue
		}
		if err := s.notifications.NotifyReminderUrgent(ctx, ticket, interval); err != nil {
			error_bot.BestEffort("failed to notify reminder critical", err, map[string]string{"ticket_id": id.String()})
		}
	}
	if len(ids) > 0 {
		logger.Info(fmt.Sprintf("Found %d critical-priority tickets", len(ids)))
	}
}

// equipmentReturnJob — фоновая задача cron: напоминает тем, кто выдал оборудование, что
// наступил срок возврата, и создаёт заявки по правилам return_due_expiring.
// Дедупликация напоминания не нужна: оно уходит один раз — когда дата возврата уже
// прошла, а выдача всё ещё открыта; вернули единицу — выдача закрыта и в выборку
// больше не попадает. Автозадачи дедуплицируются в сервисе по id выдачи.
func (s *SchedulerService) equipmentReturnJob(ctx context.Context, notifyBefore time.Duration) {
	now := time.Now()
	sent, err := s.equipmentReturn.NotifyDueReturns(ctx, now)
	if err != nil {
		error_bot.BestEffort("failed to notify equipment return due", err, nil)
	} else if sent > 0 {
		logger.Info(fmt.Sprintf("Sent %d equipment return reminders", sent))
	}

	if s.equipmentOperationTasks != nil {
		if err := s.equipmentOperationTasks.ProcessReturnDueExpiring(ctx, now, notifyBefore); err != nil {
			error_bot.BestEffort("failed to process equipment return due operation tasks", err, nil)
		}
	}
}

// equipmentPeriodicTasksJob — фоновая задача cron: создаёт заявки по периодическим
// шаблонам оборудования. Задачи создаются по расписанию (pending → created),
// следующий старт планируется автоматически.
func (s *SchedulerService) equipmentPeriodicTasksJob(ctx context.Context) {
	// Сначала reconcile потерянных пост-коммит стартов от установки,
	// затем обычная обработка pending. Сбой reconcile не должен отменять
	// обработку уже запланированных задач.
	if s.equipmentPeriodicTasks != nil {
		if err := s.equipmentPeriodicTasks.ReconcileInstalledPeriodicStarts(ctx); err != nil {
			error_bot.BestEffort("failed to reconcile equipment periodic task starts", err, nil)
		}
	}
	if err := s.equipmentPeriodicTasks.ProcessPendingTasks(ctx); err != nil {
		error_bot.BestEffort("failed to process equipment periodic tasks", err, nil)
		return
	}
}

// equipmentServiceLifeJob — фоновая задача cron: уведомляет о приближении окончания
// срока эксплуатации и создаёт автоматические заявки по правилам service_life_expiring.
func (s *SchedulerService) equipmentServiceLifeJob(ctx context.Context, notifyBefore time.Duration) {
	if !s.workingHours.Allows(time.Now()) {
		logger.Debug("equipment-service-life skipped: outside working hours")
		return
	}

	if s.equipmentServiceLife != nil {
		sent, err := s.equipmentServiceLife.NotifyExpiring(ctx, time.Now(), notifyBefore)
		if err != nil {
			error_bot.BestEffort("failed to notify equipment service life expiring", err, nil)
		} else if sent > 0 {
			logger.Info(fmt.Sprintf("Sent %d equipment service life reminders", sent))
		}
	}

	if s.equipmentOperationTasks != nil {
		if err := s.equipmentOperationTasks.ProcessServiceLifeExpiring(ctx, time.Now(), notifyBefore); err != nil {
			error_bot.BestEffort("failed to process equipment service life operation tasks", err, nil)
		}
	}
}

// calendarSyncJob — фоновая задача cron: синхронизирует производственный календарь
// (текущий и следующий год) из внешнего источника.
func (s *SchedulerService) calendarSyncJob(ctx context.Context) {
	if s.calendar == nil {
		return
	}
	now := time.Now()
	if err := s.calendar.Sync(ctx, now.Year(), now.Year()+1); err != nil {
		error_bot.BestEffort("failed to sync production calendar", err, nil)
	}
}
