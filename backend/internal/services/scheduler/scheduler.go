package scheduler

import (
	"context"
	"fmt"
	"log"
	"sync"
	"sync/atomic"

	"github.com/Alexander272/IssueTrack/backend/internal/config"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/Alexander272/IssueTrack/backend/internal/services/calendar"
	"github.com/Alexander272/IssueTrack/backend/internal/services/equipment"
	"github.com/Alexander272/IssueTrack/backend/internal/services/licenses"
	"github.com/Alexander272/IssueTrack/backend/internal/services/notifications"
	"github.com/Alexander272/IssueTrack/backend/internal/services/tickets"
	"github.com/Alexander272/IssueTrack/backend/internal/services/users"
	"github.com/Alexander272/IssueTrack/backend/pkg/logger"
	"github.com/go-co-op/gocron/v2"
)

// SchedulerService управляет фоновыми cron-заданиями, в частности автозакрытием resolved-тикетов,
// уведомлениями о просроченных задачах и очисткой «закреплённых» (temporary) избранных.
type SchedulerService struct {
	cron gocron.Scheduler
	// running — Start отработал успешно и Stop не вызывался (для /readyz).
	running       atomic.Bool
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
	equipmentPeriodicTasks equipment.EquipmentPeriodicTasks
	// equipmentServiceLife — уведомления о приближении окончания срока эксплуатации.
	equipmentServiceLife *equipment.ServiceLifeReminder
	// equipmentOperationTasks — правила автозадач (в т.ч. service_life_expiring и
	// return_due_expiring).
	equipmentOperationTasks equipment.EquipmentOperationTasks
	// licenses — авто-задачи на продление лицензий по истечению срока.
	licenses licenses.Licenses
	// calendar — производственный календарь: ежемесячная синхронизация праздников.
	calendar     calendar.WorkCalendar
	calendarConf config.CalendarConfig
	// mattermostSync — автоматическая синхронизация пользователей по всем
	// активным интеграциям. Не является каналом уведомлений, поэтому не гейтится
	// workingHours: деактивированный в MM сотрудник должен пропадать из селектов
	// и вне рабочего окна.
	mattermostSync MattermostUserSyncer
	// priorityMu охраняет priorityJobs: перепланирование напоминаний по приоритету
	// приходит из HTTP-запросов параллельно с тиками.
	priorityMu sync.Mutex
	// priorityJobs — живые джобы напоминаний по приоритету в разрезе
	// (реалм, приоритет); заполняется в Start и при сохранении настроек из UI.
	priorityJobs priorityJobRegistry
	// overdueJobs — живые джобы периодических напоминаний о просрочке,
	// тот же ключ (реалм, приоритет), тот же priorityMu.
	overdueJobs priorityJobRegistry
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
	EquipmentPeriodicTasks   equipment.EquipmentPeriodicTasks
	EquipmentOperationTasks  equipment.EquipmentOperationTasks
	Licenses                 licenses.Licenses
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
	// Alive сообщает, что Start отработал успешно и планировщик не остановлен
	// (readiness-проба /readyz).
	Alive() bool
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
		licenses:                deps.Licenses,
		calendar:                deps.Calendar,
		calendarConf:            deps.CalendarConf,
		mattermostSync:          deps.MattermostSync,
		workingHours:            deps.WorkingHours,
		priorityJobs:            make(priorityJobRegistry),
		overdueJobs:             make(priorityJobRegistry),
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

	// Напоминания по приоритету: эффективные правила всех реалмов из сервиса
	// уведомлений (сохранённые в БД настройки либо дефолты этого конфига —
	// сервис собран с теми же значениями). Дальше расписанием управляют
	// настройки из UI: ReschedulePriorityReminder обновляет/снимает джобы.
	if s.notifications != nil {
		rules, err := s.notifications.ListPriorityReminderRules(context.Background())
		if err != nil {
			return fmt.Errorf("failed to load priority reminder rules. error: %w", err)
		}
		for _, rule := range rules {
			if err := s.ReschedulePriorityReminder(context.Background(), rule); err != nil {
				return fmt.Errorf("failed to register priority reminder job. error: %w", err)
			}
			if rule.Enabled && rule.Interval > 0 {
				registered = true
			}
		}
		logger.Info(fmt.Sprintf("priority reminder rules loaded: %d (realm × priority)", len(rules)))
	}

	// Напоминания о просрочке: эффективные правила на (реалм, приоритет) из
	// сервиса уведомлений — периодические джобы вместо прежнего одного
	// глобального cron по NotifyOverdueSchedule (ключ конфига deprecated).
	if s.notifications != nil {
		rules, err := s.notifications.ListOverdueReminderRules(context.Background())
		if err != nil {
			return fmt.Errorf("failed to load overdue reminder rules. error: %w", err)
		}
		for _, rule := range rules {
			if err := s.RescheduleOverdueReminder(context.Background(), rule); err != nil {
				return fmt.Errorf("failed to register overdue reminder job. error: %w", err)
			}
			if rule.Enabled && rule.Interval > 0 {
				registered = true
			}
		}
		logger.Info(fmt.Sprintf("overdue reminder rules loaded: %d (realm × priority)", len(rules)))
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

	if conf.LicenseExpirySchedule != "" {
		_, err := s.cron.NewJob(
			gocron.CronJob(conf.LicenseExpirySchedule, false),
			gocron.NewTask(s.licenseExpiryJob),
		)
		if err != nil {
			return fmt.Errorf("failed to create license-expiry job. error: %w", err)
		}
		registered = true
		logger.Info("license-expiry scheduler started, schedule: " + conf.LicenseExpirySchedule)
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
	s.running.Store(true)
	return nil
}

// Alive сообщает, что Start отработал успешно и Stop не вызывался.
func (s *SchedulerService) Alive() bool {
	return s.running.Load()
}

// Stop останавливает планировщик.
func (s *SchedulerService) Stop() error {
	s.running.Store(false)
	if err := s.cron.Shutdown(); err != nil {
		return fmt.Errorf("failed to shutdown cron scheduler. error: %w", err)
	}
	return nil
}
