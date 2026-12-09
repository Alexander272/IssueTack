package scheduler

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/config"
	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/Alexander272/IssueTrack/backend/internal/services/calendar"
	"github.com/Alexander272/IssueTrack/backend/internal/services/equipment"
	"github.com/Alexander272/IssueTrack/backend/internal/services/notifications"
	"github.com/Alexander272/IssueTrack/backend/internal/services/tickets"
	"github.com/Alexander272/IssueTrack/backend/internal/services/users"
	"github.com/Alexander272/IssueTrack/backend/pkg/logger"
	"github.com/go-co-op/gocron/v2"
)

// SchedulerService управляет фоновыми cron-заданиями, в частности автозакрытием resolved-тикетов,
// уведомлениями о просроченных задачах и очисткой «закреплённых» (temporary) избранных.
type SchedulerService struct {
	cron          gocron.Scheduler
	tickets       tickets.Tickets
	notifications notifications.Notifications
	favorites     tickets.TicketFavorites
	// workingHours гейтит периодические рассылки по рабочему времени.
	// Заполняется в Start; nil/выключенное окно — рассылка без ограничений.
	workingHours *calendar.WorkingHours
	// equipmentReturn — напоминание о сроке возврата оборудования. Отдельный
	// сценарий (не связан с тикетами), поэтому своя зависимость: тикетный
	// NotificationService сюда не подходит по форме (Notifier получает заявку).
	equipmentReturn *equipment.ReturnReminder
	// equipmentPeriodicTasks — сервис периодических задач оборудования.
	equipmentPeriodicTasks *equipment.EquipmentPeriodicTaskService
	// equipmentServiceLife — уведомления о приближении окончания срока эксплуатации.
	equipmentServiceLife *equipment.ServiceLifeReminder
	// equipmentOperationTasks — правила автозадач (в т.ч. service_life_expiring и
	// return_due_expiring).
	equipmentOperationTasks *equipment.EquipmentOperationTaskService
	// calendar — производственный календарь: ежемесячная синхронизация праздников.
	calendar     calendar.WorkCalendar
	calendarConf config.CalendarConfig
	// mattermostSync — автоматическая синхронизация пользователей по всем
	// активным интеграциям. Не является каналом уведомлений, поэтому не гейтится
	// workingHours: деактивированный в MM сотрудник должен пропадать из селектов
	// и вне рабочего окна.
	mattermostSync MattermostUserSyncer
}

// MattermostSender — минимальный интерфейс отправки DM для напоминаний
// оборудования. Объявлен локально, чтобы пакет не зависел от домена тикетов.
type MattermostSender interface {
	Send(token, botUserID, targetUserID, message string) error
}

// MattermostUserSyncer — узкий срез MattermostService, нужный планировщику.
type MattermostUserSyncer interface {
	SyncAllActiveRealms(ctx context.Context) error
}

// SchedulerDeps содержит зависимости для создания SchedulerService.
type SchedulerDeps struct {
	Tickets       tickets.Tickets
	Notifications notifications.Notifications
	Favorites     tickets.TicketFavorites
	// EquipmentReturns — репозиторий оборудования для напоминаний о сроке возврата.
	EquipmentReturns         equipment.EquipmentDueReturns
	EquipmentServiceLifeRepo equipment.EquipmentServiceLifeRepo
	MMRepo                   repository.Mattermost
	Users                    users.Users
	MMSender                 MattermostSender
	EquipmentPeriodicTasks   *equipment.EquipmentPeriodicTaskService
	EquipmentOperationTasks  *equipment.EquipmentOperationTaskService
	Calendar                 calendar.WorkCalendar
	CalendarConf             config.CalendarConfig
	MattermostSync           MattermostUserSyncer
	// WorkingHours — окно рабочего времени, общее с сервисом периодических
	// задач оборудования. Создаётся в композиционном корне; nil в тестах —
	// Start соберёт окно из переданного конфига.
	WorkingHours *calendar.WorkingHours
}

// Scheduler описывает сервис планировщика фоновых заданий.
type Scheduler interface {
	// Start регистрирует фоновые задания и запускает планировщик.
	Start(conf *config.TicketConfig) error
	// Stop останавливает планировщик.
	Stop() error
}

// NewSchedulerService создаёт SchedulerService с инициализированным планировщиком.
func NewSchedulerService(deps *SchedulerDeps) *SchedulerService {
	cron, err := gocron.NewScheduler()
	if err != nil {
		log.Fatalf("failed to create scheduler. error: %s", err.Error())
	}

	return &SchedulerService{
		cron:          cron,
		tickets:       deps.Tickets,
		notifications: deps.Notifications,
		favorites:     deps.Favorites,
		equipmentReturn: equipment.NewReturnReminder(&equipment.ReturnReminderDeps{
			Equipment: deps.EquipmentReturns,
			MMRepo:    deps.MMRepo,
			Users:     deps.Users,
			Sender:    deps.MMSender,
		}),
		equipmentServiceLife: equipment.NewServiceLifeReminder(&equipment.ServiceLifeReminderDeps{
			Repo:   deps.EquipmentServiceLifeRepo,
			MMRepo: deps.MMRepo,
			Users:  deps.Users,
			Sender: deps.MMSender,
		}),
		equipmentPeriodicTasks:  deps.EquipmentPeriodicTasks,
		equipmentOperationTasks: deps.EquipmentOperationTasks,
		calendar:                deps.Calendar,
		calendarConf:            deps.CalendarConf,
		mattermostSync:          deps.MattermostSync,
		workingHours:            deps.WorkingHours,
	}
}

// WorkingHours возвращает окно рабочего времени, установленное Start.
// Экспортирован только для wiring-тестов композиционного корня: проверяется,
// что сервис периодических задач и планировщик используют один экземпляр.
func (s *SchedulerService) WorkingHours() *calendar.WorkingHours {
	return s.workingHours
}

// workingHoursOrDefault возвращает окно рабочего времени, собранное композиционным
// корнем (оно же передано сервису периодических задач), а если его нет — собирает
// из конфига. Fallback — явный контракт для вызовов без корня (тесты, отдельные
// сборки): приоритет у deps.WorkingHours, conf.WorkingHours — запасной источник.
func (s *SchedulerService) workingHoursOrDefault(conf *config.TicketConfig) *calendar.WorkingHours {
	if s.workingHours != nil {
		return s.workingHours
	}
	return calendar.NewWorkingHours(conf.WorkingHours)
}

// Start регистрирует фоновые задания и запускает планировщик.
func (s *SchedulerService) Start(conf *config.TicketConfig) error {
	registered := false

	s.workingHours = s.workingHoursOrDefault(conf)
	if s.workingHours.Enabled() {
		logger.Info("working-hours window for periodic notifications: " + s.workingHours.String())
	} else {
		logger.Info("working-hours window disabled: periodic notifications run on every tick")
	}

	if conf.ResolvedToClosedAfter > 0 {
		_, err := s.cron.NewJob(
			gocron.CronJob(conf.AutoCloseSchedule, false),
			gocron.NewTask(s.autoCloseJob, conf.ResolvedToClosedAfter),
		)
		if err != nil {
			return fmt.Errorf("failed to create auto-close job. error: %w", err)
		}
		registered = true
		logger.Info("auto-close scheduler started, schedule: " + conf.AutoCloseSchedule)
	} else {
		logger.Info("auto-close of resolved tickets is disabled")
	}

	if conf.NotifyOverdueSchedule != "" {
		_, err := s.cron.NewJob(
			gocron.CronJob(conf.NotifyOverdueSchedule, false),
			gocron.NewTask(s.notifyOverdueJob),
		)
		if err != nil {
			return fmt.Errorf("failed to create overdue-notify job. error: %w", err)
		}
		registered = true
		logger.Info("overdue-notify scheduler started, schedule: " + conf.NotifyOverdueSchedule)
	}

	if conf.DeadlineSoonSchedule != "" {
		_, err := s.cron.NewJob(
			gocron.CronJob(conf.DeadlineSoonSchedule, false),
			gocron.NewTask(s.notifyDeadlineSoonJob),
		)
		if err != nil {
			return fmt.Errorf("failed to create deadline-soon job. error: %w", err)
		}
		registered = true
		logger.Info("deadline-soon scheduler started, schedule: " + conf.DeadlineSoonSchedule)
	}

	if conf.FavoriteCleanupSchedule != "" {
		_, err := s.cron.NewJob(
			gocron.CronJob(conf.FavoriteCleanupSchedule, false),
			gocron.NewTask(s.favoriteCleanupJob),
		)
		if err != nil {
			return fmt.Errorf("failed to create favorite-cleanup job. error: %w", err)
		}
		registered = true
		logger.Info("favorite-cleanup scheduler started, schedule: " + conf.FavoriteCleanupSchedule)
	}

	if conf.NotifyHighPriorityInterval > 0 {
		_, err := s.cron.NewJob(
			gocron.DurationJob(conf.NotifyHighPriorityInterval),
			gocron.NewTask(s.notifyHighPriorityJob, conf.NotifyHighPriorityInterval, conf.NotifyPriorityReminderBefore),
		)
		if err != nil {
			return fmt.Errorf("failed to create high-priority-reminder job. error: %w", err)
		}
		registered = true
		logger.Info(fmt.Sprintf("high-priority-reminder scheduler started, interval: %s, due window: %s",
			conf.NotifyHighPriorityInterval, priorityReminderWindow(conf.NotifyPriorityReminderBefore)))
	}

	if conf.NotifyUrgentPriorityInterval > 0 {
		_, err := s.cron.NewJob(
			gocron.DurationJob(conf.NotifyUrgentPriorityInterval),
			gocron.NewTask(s.notifyUrgentPriorityJob, conf.NotifyUrgentPriorityInterval, conf.NotifyPriorityReminderBefore),
		)
		if err != nil {
			return fmt.Errorf("failed to create urgent-priority-reminder job. error: %w", err)
		}
		registered = true
		logger.Info(fmt.Sprintf("urgent-priority-reminder scheduler started, interval: %s, due window: %s",
			conf.NotifyUrgentPriorityInterval, priorityReminderWindow(conf.NotifyPriorityReminderBefore)))
	}

	if conf.EquipmentReturnSchedule != "" {
		_, err := s.cron.NewJob(
			gocron.CronJob(conf.EquipmentReturnSchedule, false),
			gocron.NewTask(s.equipmentReturnJob, conf.EquipmentReturnNotifyBefore),
		)
		if err != nil {
			return fmt.Errorf("failed to create equipment-return job. error: %w", err)
		}
		registered = true
		logger.Info(fmt.Sprintf("equipment-return scheduler started, schedule: %s, notify before: %s",
			conf.EquipmentReturnSchedule, conf.EquipmentReturnNotifyBefore))
	}

	if conf.EquipmentPeriodicTasksSchedule != "" {
		_, err := s.cron.NewJob(
			gocron.CronJob(conf.EquipmentPeriodicTasksSchedule, false),
			gocron.NewTask(s.equipmentPeriodicTasksJob),
		)
		if err != nil {
			return fmt.Errorf("failed to create equipment-periodic-tasks job. error: %w", err)
		}
		registered = true
		logger.Info("equipment-periodic-tasks scheduler started, schedule: " + conf.EquipmentPeriodicTasksSchedule)
	}

	if conf.EquipmentServiceLifeSchedule != "" {
		_, err := s.cron.NewJob(
			gocron.CronJob(conf.EquipmentServiceLifeSchedule, false),
			gocron.NewTask(s.equipmentServiceLifeJob, conf.EquipmentServiceLifeNotifyBefore),
		)
		if err != nil {
			return fmt.Errorf("failed to create equipment-service-life job. error: %w", err)
		}
		registered = true
		logger.Info(fmt.Sprintf("equipment-service-life scheduler started, schedule: %s, notify before: %s",
			conf.EquipmentServiceLifeSchedule, conf.EquipmentServiceLifeNotifyBefore))
	}

	if s.calendar != nil && s.calendarConf.Enabled && s.calendarConf.SyncSchedule != "" {
		_, err := s.cron.NewJob(
			gocron.CronJob(s.calendarConf.SyncSchedule, false),
			gocron.NewTask(s.calendarSyncJob),
		)
		if err != nil {
			return fmt.Errorf("failed to create production-calendar-sync job. error: %w", err)
		}
		registered = true
		logger.Info("production-calendar-sync scheduler started, schedule: " + s.calendarConf.SyncSchedule)
	}

	// Отсутствующий ключ конфига означает дефолт; явное '' — выключение.
	mmSyncSchedule := conf.MattermostUsersSyncSchedule.OrDefault("@hourly")
	if s.mattermostSync != nil && mmSyncSchedule != "" {
		_, err := s.cron.NewJob(
			gocron.CronJob(mmSyncSchedule, false),
			gocron.NewTask(s.mattermostUsersSyncJob),
			// Синк проходит по всем реалмам и может идти дольше интервала — не запускать
			// вторую копию, пока первая не закончила (сервис дополнительно держит syncMu).
			gocron.WithSingletonMode(gocron.LimitModeReschedule),
		)
		if err != nil {
			return fmt.Errorf("failed to create mattermost users sync job. error: %w", err)
		}
		registered = true
		logger.Info("mattermost-users-sync scheduler started, schedule: " + mmSyncSchedule)
	}

	if registered {
		s.cron.Start()
	}
	return nil
}

// Stop останавливает планировщик.
func (s *SchedulerService) Stop() error {
	if err := s.cron.Shutdown(); err != nil {
		return fmt.Errorf("failed to shutdown cron scheduler. error: %w", err)
	}
	return nil
}

// mattermostUsersSyncJob — фоновая синхронизация пользователей всех активных
// Mattermost-интеграций. Сервис сам логирует итоги по реалмам и частичные ошибки.
func (s *SchedulerService) mattermostUsersSyncJob(ctx context.Context) {
	if s.mattermostSync == nil {
		return
	}
	if err := s.mattermostSync.SyncAllActiveRealms(ctx); err != nil {
		logger.Error("failed to sync mattermost users", logger.ErrAttr(err))
	}
}

// autoCloseJob — фоновая задача cron: автоматически закрывает resolved-тикеты, которые "зависли"
// дольше conf.ResolvedToClosedAfter после принятия решения.
func (s *SchedulerService) autoCloseJob(ctx context.Context, delay time.Duration) {
	n, err := s.tickets.AutoCloseResolved(ctx, delay)
	if err != nil {
		logger.Error("failed to auto-close resolved tickets:", logger.ErrAttr(err))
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
		logger.Error("failed to get overdue tickets:", logger.ErrAttr(err))
		return
	}
	for _, id := range ids {
		ticket, err := s.tickets.GetSummary(ctx, id)
		if err != nil {
			logger.Error("failed to load overdue ticket", logger.StringAttr("ticket_id", id.String()), logger.ErrAttr(err))
			continue
		}
		if err := s.notifications.NotifyOverdue(ctx, ticket); err != nil {
			logger.Error("failed to notify overdue ticket:", logger.StringAttr("ticket_id", id.String()), logger.ErrAttr(err))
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
		logger.Error("failed to get upcoming-deadline tickets:", logger.ErrAttr(err))
		return
	}
	for _, id := range ids {
		ticket, err := s.tickets.GetSummary(ctx, id)
		if err != nil {
			logger.Error("failed to load upcoming-deadline ticket", logger.StringAttr("ticket_id", id.String()), logger.ErrAttr(err))
			continue
		}
		if err := s.notifications.NotifyDeadlineSoon(ctx, ticket); err != nil {
			logger.Error("failed to notify deadline soon:", logger.StringAttr("ticket_id", id.String()), logger.ErrAttr(err))
		}
	}
	if len(ids) > 0 {
		logger.Info(fmt.Sprintf("Found %d upcoming-deadline tickets", len(ids)))
	}
}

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
		logger.Error("failed to cleanup temporary favorites:", logger.ErrAttr(err))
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
		logger.Error("failed to get high-priority tickets:", logger.ErrAttr(err))
		return
	}
	for _, id := range ids {
		ticket, err := s.tickets.GetSummary(ctx, id)
		if err != nil {
			logger.Error("failed to load high-priority ticket", logger.StringAttr("ticket_id", id.String()), logger.ErrAttr(err))
			continue
		}
		if err := s.notifications.NotifyReminderHigh(ctx, ticket, interval); err != nil {
			logger.Error("failed to notify reminder high:", logger.StringAttr("ticket_id", id.String()), logger.ErrAttr(err))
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
		logger.Error("failed to get critical-priority tickets:", logger.ErrAttr(err))
		return
	}
	for _, id := range ids {
		ticket, err := s.tickets.GetSummary(ctx, id)
		if err != nil {
			logger.Error("failed to load critical-priority ticket", logger.StringAttr("ticket_id", id.String()), logger.ErrAttr(err))
			continue
		}
		if err := s.notifications.NotifyReminderUrgent(ctx, ticket, interval); err != nil {
			logger.Error("failed to notify reminder critical:", logger.StringAttr("ticket_id", id.String()), logger.ErrAttr(err))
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
		logger.Error("failed to notify equipment return due:", logger.ErrAttr(err))
	} else if sent > 0 {
		logger.Info(fmt.Sprintf("Sent %d equipment return reminders", sent))
	}

	if s.equipmentOperationTasks != nil {
		if err := s.equipmentOperationTasks.ProcessReturnDueExpiring(ctx, now, notifyBefore); err != nil {
			logger.Error("failed to process equipment return due operation tasks:", logger.ErrAttr(err))
		}
	}
}

// equipmentPeriodicTasksJob — фоновая задача cron: создаёт заявки по периодическим
// шаблонам оборудования. Задачи создаются по расписанию (pending → created),
// следующий старт планируется автоматически.
func (s *SchedulerService) equipmentPeriodicTasksJob(ctx context.Context) {
	if err := s.equipmentPeriodicTasks.ProcessPendingTasks(ctx); err != nil {
		logger.Error("failed to process equipment periodic tasks:", logger.ErrAttr(err))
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
			logger.Error("failed to notify equipment service life expiring:", logger.ErrAttr(err))
		} else if sent > 0 {
			logger.Info(fmt.Sprintf("Sent %d equipment service life reminders", sent))
		}
	}

	if s.equipmentOperationTasks != nil {
		if err := s.equipmentOperationTasks.ProcessServiceLifeExpiring(ctx, time.Now(), notifyBefore); err != nil {
			logger.Error("failed to process equipment service life operation tasks:", logger.ErrAttr(err))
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
		logger.Error("failed to sync production calendar:", logger.ErrAttr(err))
	}
}
