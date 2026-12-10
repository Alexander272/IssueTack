package scheduler

import (
	"context"
	"fmt"
	"time"

	"github.com/Alexander272/IssueTrack/backend/pkg/error_bot"
	"github.com/Alexander272/IssueTrack/backend/pkg/logger"
)

// mattermostUsersSyncJob — фоновая синхронизация пользователей всех активных
// Mattermost-интеграций. Сервис сам логирует итоги по реалмам и частичные ошибки.
func (s *SchedulerService) mattermostUsersSyncJob(ctx context.Context) {
	if s.mattermostSync == nil {
		return
	}
	if err := s.mattermostSync.SyncAllActiveRealms(ctx); err != nil {
		error_bot.BestEffort("failed to sync mattermost users", err, nil)
	}
}

// autoCloseJob — фоновая задача cron: автоматически закрывает resolved-тикеты, которые "зависли"
// дольше conf.ResolvedToClosedAfter после принятия решения.
func (s *SchedulerService) autoCloseJob(ctx context.Context, delay time.Duration) {
	n, err := s.tickets.AutoCloseResolved(ctx, delay)
	if err != nil {
		error_bot.BestEffort("failed to auto-close resolved tickets", err, nil)
		return
	}
	if n > 0 {
		logger.Info(fmt.Sprintf("Auto-closed %d resolved tickets", n))
	}
}

// notifyOverdueJob — фоновая задача cron: ищет активные тикеты с просроченным сроком и оповещает
// о них заинтересованных пользователей (дедупликация выполняется в сервисе уведомлений).
func (s *SchedulerService) notifyOverdueJob(ctx context.Context) {
	if !s.workingHours.Allows(time.Now()) {
		logger.Debug("overdue-notify skipped: outside working hours")
		return
	}
	ids, err := s.notifications.GetOverdueTicketIDs(ctx, time.Now())
	if err != nil {
		error_bot.BestEffort("failed to get overdue tickets", err, nil)
		return
	}
	for _, id := range ids {
		ticket, err := s.tickets.GetSummary(ctx, id)
		if err != nil {
			error_bot.BestEffort("failed to load overdue ticket", err, map[string]string{"ticket_id": id.String()})
			continue
		}
		if err := s.notifications.NotifyOverdue(ctx, ticket); err != nil {
			error_bot.BestEffort("failed to notify overdue ticket", err, map[string]string{"ticket_id": id.String()})
		}
	}
	if len(ids) > 0 {
		logger.Info(fmt.Sprintf("Found %d overdue tickets", len(ids)))
	}
}

// notifyDeadlineSoonJob — фоновая задача cron: ищет активные тикеты с будущим сроком и
// исполнителем и оповещает исполнителя о приближении срока (дедупликация по порогам —
// в сервисе уведомлений).
func (s *SchedulerService) notifyDeadlineSoonJob(ctx context.Context) {
	if !s.workingHours.Allows(time.Now()) {
		logger.Debug("deadline-soon notify skipped: outside working hours")
		return
	}
	ids, err := s.notifications.GetUpcomingDeadlineTicketIDs(ctx, time.Now())
	if err != nil {
		error_bot.BestEffort("failed to get upcoming-deadline tickets", err, nil)
		return
	}
	for _, id := range ids {
		ticket, err := s.tickets.GetSummary(ctx, id)
		if err != nil {
			error_bot.BestEffort("failed to load upcoming-deadline ticket", err, map[string]string{"ticket_id": id.String()})
			continue
		}
		if err := s.notifications.NotifyDeadlineSoon(ctx, ticket); err != nil {
			error_bot.BestEffort("failed to notify deadline soon", err, map[string]string{"ticket_id": id.String()})
		}
	}
	if len(ids) > 0 {
		logger.Info(fmt.Sprintf("Found %d upcoming-deadline tickets", len(ids)))
	}
}
