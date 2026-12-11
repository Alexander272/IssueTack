package scheduler

import (
	"context"
	"testing"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/config"
	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/services/calendar"
	"github.com/Alexander272/IssueTrack/backend/internal/services/mocks"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// stubMattermostUserSyncer считает вызовы автосинка без обращения к БД/Mattermost.
type stubMattermostUserSyncer struct {
	calls int
	err   error
}

func (s *stubMattermostUserSyncer) SyncAllActiveRealms(context.Context) error {
	s.calls++
	return s.err
}

func TestSchedulerService_Start_MattermostUsersSync(t *testing.T) {
	explicit := config.OptionalString{Value: "@hourly", Set: true}
	syncer := &stubMattermostUserSyncer{}
	svc := NewSchedulerService(&SchedulerDeps{Tickets: new(mocks.MockTicketsService), MattermostSync: syncer})

	err := svc.Start(&config.TicketConfig{MattermostUsersSyncSchedule: explicit})
	require.NoError(t, err)
	assert.Len(t, svc.cron.Jobs(), 1, "автосинк регистрируется отдельной задачей")

	svc.mattermostUsersSyncJob(t.Context())
	assert.Equal(t, 1, syncer.calls)
	assert.NoError(t, svc.Stop())

	// Явное пустое значение отключает задачу.
	disabled := config.OptionalString{Value: "", Set: true}
	syncer2 := &stubMattermostUserSyncer{}
	svc2 := NewSchedulerService(&SchedulerDeps{Tickets: new(mocks.MockTicketsService), MattermostSync: syncer2})
	require.NoError(t, svc2.Start(&config.TicketConfig{MattermostUsersSyncSchedule: disabled}))
	assert.Len(t, svc2.cron.Jobs(), 0)
	assert.NoError(t, svc2.Stop())

	// Ключа нет в конфиге — работает дефолт из кода, автосинк включён.
	syncer3 := &stubMattermostUserSyncer{}
	svc3 := NewSchedulerService(&SchedulerDeps{Tickets: new(mocks.MockTicketsService), MattermostSync: syncer3})
	require.NoError(t, svc3.Start(&config.TicketConfig{}))
	assert.Len(t, svc3.cron.Jobs(), 1, "без ключа конфига берётся дефолт @hourly")
	assert.NoError(t, svc3.Stop())
}

func TestSchedulerService_MattermostUsersSyncJob_Error(t *testing.T) {
	// Ошибка автосинка логируется, но не роняет планировщик и не мешает следующим запускам.
	syncer := &stubMattermostUserSyncer{err: assert.AnError}
	svc := NewSchedulerService(&SchedulerDeps{MattermostSync: syncer})
	svc.mattermostUsersSyncJob(t.Context())
	assert.Equal(t, 1, syncer.calls)
}

func TestSchedulerService_Start_Disabled(t *testing.T) {
	svc := NewSchedulerService(&SchedulerDeps{Tickets: new(mocks.MockTicketsService)})

	err := svc.Start(&config.TicketConfig{ResolvedToClosedAfter: 0})
	assert.NoError(t, err)
	assert.Len(t, svc.cron.Jobs(), 0)
}

func TestSchedulerService_Start_Enabled(t *testing.T) {
	svc := NewSchedulerService(&SchedulerDeps{Tickets: new(mocks.MockTicketsService)})

	err := svc.Start(&config.TicketConfig{
		ResolvedToClosedAfter: 168 * time.Hour,
		AutoCloseSchedule:     "@every 1h",
	})
	assert.NoError(t, err)
	assert.Len(t, svc.cron.Jobs(), 1)
	assert.NoError(t, svc.Stop())
}

func TestSchedulerService_Start_InvalidSchedule(t *testing.T) {
	svc := NewSchedulerService(&SchedulerDeps{Tickets: new(mocks.MockTicketsService)})

	err := svc.Start(&config.TicketConfig{
		ResolvedToClosedAfter: 168 * time.Hour,
		AutoCloseSchedule:     "not-a-cron",
	})
	assert.Error(t, err)
	assert.NoError(t, svc.Stop())
}

// overdueReminderRule собирает включённое правило просрочки для тестов.
func overdueReminderRule(realmID uuid.UUID, priority models.Priority, interval time.Duration) *models.OverdueReminderRule {
	return &models.OverdueReminderRule{
		RealmID:  realmID,
		Priority: priority,
		Enabled:  true,
		Interval: interval,
		Title:    models.OverdueReminderDefaultTitle,
	}
}

// priorityReminderRule собирает включённое правило напоминания для тестов.
func priorityReminderRule(realmID uuid.UUID, priority models.Priority, interval time.Duration) *models.PriorityReminderRule {
	return &models.PriorityReminderRule{
		RealmID:  realmID,
		Priority: priority,
		Enabled:  true,
		Interval: interval,
		Before:   72 * time.Hour,
		Title:    models.PriorityReminderTitle(priority),
	}
}

// TestSchedulerService_Start_PriorityReminders проверяет, что при старте регистрируются
// джобы эффективных правил сервиса уведомлений (по реалму и приоритету), а
// выключенные правила задач не порождают.
func TestSchedulerService_Start_PriorityReminders(t *testing.T) {
	realmID := uuid.New()
	mockNotifications := new(mocks.MockNotificationService)
	mockNotifications.On("ListPriorityReminderRules", mock.Anything).Return([]*models.PriorityReminderRule{
		priorityReminderRule(realmID, models.PriorityHigh, 3*time.Hour),
		priorityReminderRule(realmID, models.PriorityUrgent, time.Hour),
	}, nil).Once()
	mockNotifications.On("ListOverdueReminderRules", mock.Anything).Return([]*models.OverdueReminderRule{}, nil).Once()
	svc := NewSchedulerService(&SchedulerDeps{Tickets: new(mocks.MockTicketsService), Notifications: mockNotifications})

	err := svc.Start(&config.TicketConfig{})
	assert.NoError(t, err)
	assert.Len(t, svc.cron.Jobs(), 2)
	assert.Len(t, svc.priorityJobs, 2)
	assert.NoError(t, svc.Stop())

	disabledHigh := priorityReminderRule(realmID, models.PriorityHigh, 3*time.Hour)
	disabledHigh.Enabled = false
	disabledUrgent := priorityReminderRule(realmID, models.PriorityUrgent, time.Hour)
	disabledUrgent.Enabled = false
	mockNotifications2 := new(mocks.MockNotificationService)
	mockNotifications2.On("ListPriorityReminderRules", mock.Anything).Return([]*models.PriorityReminderRule{
		disabledHigh, disabledUrgent,
	}, nil).Once()
	mockNotifications2.On("ListOverdueReminderRules", mock.Anything).Return([]*models.OverdueReminderRule{}, nil).Once()
	svc = NewSchedulerService(&SchedulerDeps{Tickets: new(mocks.MockTicketsService), Notifications: mockNotifications2})
	err = svc.Start(&config.TicketConfig{})
	assert.NoError(t, err)
	assert.Len(t, svc.cron.Jobs(), 0)
	assert.NoError(t, svc.Stop())
}

// TestSchedulerService_ReschedulePriorityReminder проверяет жизненный цикл джоба
// одного (реалм, приоритет): создание, обновление на месте (тот же id),
// отключение (задача снята) и повторное включение.
func TestSchedulerService_ReschedulePriorityReminder(t *testing.T) {
	realmID := uuid.New()
	svc := NewSchedulerService(&SchedulerDeps{Tickets: new(mocks.MockTicketsService)})

	rule := priorityReminderRule(realmID, models.PriorityHigh, 3*time.Hour)
	require.NoError(t, svc.ReschedulePriorityReminder(t.Context(), rule))
	require.Len(t, svc.cron.Jobs(), 1)
	jobID := svc.cron.Jobs()[0].ID()

	updated := priorityReminderRule(realmID, models.PriorityHigh, 30*time.Minute)
	updated.Title = "Новый заголовок"
	require.NoError(t, svc.ReschedulePriorityReminder(t.Context(), updated))
	require.Len(t, svc.cron.Jobs(), 1)
	assert.Equal(t, jobID, svc.cron.Jobs()[0].ID(), "Update сохраняет id задачи")

	off := priorityReminderRule(realmID, models.PriorityHigh, 30*time.Minute)
	off.Enabled = false
	require.NoError(t, svc.ReschedulePriorityReminder(t.Context(), off))
	assert.Len(t, svc.cron.Jobs(), 0)
	assert.Empty(t, svc.priorityJobs)

	require.NoError(t, svc.ReschedulePriorityReminder(t.Context(), rule))
	assert.Len(t, svc.cron.Jobs(), 1)
	assert.NoError(t, svc.Stop())
}

// TestSchedulerService_Start_OverdueReminders проверяет регистрацию просроченных
// джобов по всем приоритетам при старте.
func TestSchedulerService_Start_OverdueReminders(t *testing.T) {
	realmID := uuid.New()
	mockNotifications := new(mocks.MockNotificationService)
	mockNotifications.On("ListPriorityReminderRules", mock.Anything).Return([]*models.PriorityReminderRule{}, nil).Once()
	mockNotifications.On("ListOverdueReminderRules", mock.Anything).Return([]*models.OverdueReminderRule{
		overdueReminderRule(realmID, models.PriorityLow, 24*time.Hour),
		overdueReminderRule(realmID, models.PriorityMedium, 6*time.Hour),
		overdueReminderRule(realmID, models.PriorityHigh, 3*time.Hour),
		overdueReminderRule(realmID, models.PriorityUrgent, time.Hour),
	}, nil).Once()
	svc := NewSchedulerService(&SchedulerDeps{Tickets: new(mocks.MockTicketsService), Notifications: mockNotifications})

	err := svc.Start(&config.TicketConfig{})
	assert.NoError(t, err)
	assert.Len(t, svc.cron.Jobs(), 4)
	assert.Len(t, svc.overdueJobs, 4)
	assert.NoError(t, svc.Stop())
}

// TestReminderTickPeriod: тик не реже 5 минут — редкие интервалы не привязываются
// к часу регистрации, а первое уведомление о просрочке не ждёт дольше 5 минут.
func TestReminderTickPeriod(t *testing.T) {
	assert.Equal(t, 5*time.Minute, reminderTickPeriod(24*time.Hour))
	assert.Equal(t, 5*time.Minute, reminderTickPeriod(time.Hour))
	assert.Equal(t, 5*time.Minute, reminderTickPeriod(30*time.Minute))
	assert.Equal(t, 3*time.Minute, reminderTickPeriod(3*time.Minute))
}

// TestSchedulerService_RescheduleOverdueReminder проверяет жизненный цикл overdue-джоба.
func TestSchedulerService_RescheduleOverdueReminder(t *testing.T) {
	realmID := uuid.New()
	svc := NewSchedulerService(&SchedulerDeps{Tickets: new(mocks.MockTicketsService)})

	rule := overdueReminderRule(realmID, models.PriorityUrgent, time.Hour)
	require.NoError(t, svc.RescheduleOverdueReminder(t.Context(), rule))
	require.Len(t, svc.cron.Jobs(), 1)
	jobID := svc.cron.Jobs()[0].ID()

	updated := overdueReminderRule(realmID, models.PriorityUrgent, 30*time.Minute)
	require.NoError(t, svc.RescheduleOverdueReminder(t.Context(), updated))
	require.Len(t, svc.cron.Jobs(), 1)
	assert.Equal(t, jobID, svc.cron.Jobs()[0].ID(), "Update сохраняет id задачи")

	off := overdueReminderRule(realmID, models.PriorityUrgent, 30*time.Minute)
	off.Enabled = false
	require.NoError(t, svc.RescheduleOverdueReminder(t.Context(), off))
	assert.Len(t, svc.cron.Jobs(), 0)
	assert.Empty(t, svc.overdueJobs)
	assert.NoError(t, svc.Stop())
}

// TestSchedulerService_NotifyOverdueReminderJob проверяет выборку просроченных
// заявок приоритета в реалме и проброс правила в сервис.
func TestSchedulerService_NotifyOverdueReminderJob(t *testing.T) {
	mockTickets := new(mocks.MockTicketsService)
	mockNotifications := new(mocks.MockNotificationService)
	svc := NewSchedulerService(&SchedulerDeps{Tickets: mockTickets, Notifications: mockNotifications})

	realmID := uuid.New()
	ticketID := uuid.New()
	ticket := &models.Ticket{ID: ticketID, Priority: models.PriorityMedium, RealmID: &realmID}

	mockNotifications.On("GetOverdueTicketIDsByPriority", mock.Anything, realmID, models.PriorityMedium, mock.AnythingOfType("time.Time")).Return([]uuid.UUID{ticketID}, nil).Once()
	mockTickets.On("GetSummary", mock.Anything, ticketID).Return(ticket, nil).Once()
	mockNotifications.On("NotifyOverdueBatch", mock.Anything, mock.MatchedBy(func(tickets []*models.Ticket) bool {
		return len(tickets) == 1 && tickets[0] == ticket
	}), mock.MatchedBy(func(rule *models.OverdueReminderRule) bool {
		return rule.RealmID == realmID && rule.Priority == models.PriorityMedium &&
			rule.Interval == 6*time.Hour && rule.Title == models.OverdueReminderDefaultTitle &&
			rule.EscalationAfterDays == 30 && rule.EscalationDays == 2
	})).Return(nil).Once()

	svc.notifyOverdueReminderJob(t.Context(), realmID, models.PriorityMedium, 6*time.Hour, models.OverdueReminderDefaultTitle, 30, 2)

	mockNotifications.AssertExpectations(t)
	mockTickets.AssertExpectations(t)
}

// TestSchedulerService_RegisterRealmReminders проверяет регистрацию джобов
// вновь созданного реалма (оба вида напоминаний) и их снятие при удалении.
func TestSchedulerService_RegisterRealmReminders(t *testing.T) {
	realmID := uuid.New()
	mockNotifications := new(mocks.MockNotificationService)
	mockNotifications.On("PriorityReminderRules", mock.Anything, realmID).Return([]*models.PriorityReminderRule{
		priorityReminderRule(realmID, models.PriorityHigh, 3*time.Hour),
		priorityReminderRule(realmID, models.PriorityUrgent, time.Hour),
	}, nil).Once()
	mockNotifications.On("OverdueReminderRules", mock.Anything, realmID).Return([]*models.OverdueReminderRule{
		overdueReminderRule(realmID, models.PriorityLow, 24*time.Hour),
		overdueReminderRule(realmID, models.PriorityMedium, 6*time.Hour),
		overdueReminderRule(realmID, models.PriorityHigh, 3*time.Hour),
		overdueReminderRule(realmID, models.PriorityUrgent, time.Hour),
	}, nil).Once()
	svc := NewSchedulerService(&SchedulerDeps{Tickets: new(mocks.MockTicketsService), Notifications: mockNotifications})

	require.NoError(t, svc.RegisterRealmReminders(t.Context(), realmID))
	assert.Len(t, svc.cron.Jobs(), 6)
	assert.Len(t, svc.priorityJobs, 2)
	assert.Len(t, svc.overdueJobs, 4)

	svc.UnregisterRealmReminders(realmID)
	assert.Len(t, svc.cron.Jobs(), 0)
	assert.Empty(t, svc.priorityJobs)
	assert.Empty(t, svc.overdueJobs)
	assert.NoError(t, svc.Stop())
}

// TestSchedulerService_NotifyPriorityReminderJob проверяет, что задача берёт активные
// заявки приоритета в реалме в окне до срока и отправляет по каждой напоминание
// с правилом (интервал и заголовок пробрасываются в сервис).
func TestSchedulerService_NotifyPriorityReminderJob(t *testing.T) {
	cases := []struct {
		name     string
		priority models.Priority
		interval time.Duration
		title    string
	}{
		{"urgent", models.PriorityUrgent, time.Hour, "Срочная задача!"},
		{"high", models.PriorityHigh, 3 * time.Hour, "Важная задача"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mockTickets := new(mocks.MockTicketsService)
			mockNotifications := new(mocks.MockNotificationService)
			svc := NewSchedulerService(&SchedulerDeps{Tickets: mockTickets, Notifications: mockNotifications})

			realmID := uuid.New()
			ticketID := uuid.New()
			ticket := &models.Ticket{ID: ticketID, Priority: tc.priority, RealmID: &realmID}
			before := 72 * time.Hour

			mockNotifications.On("GetActiveByPriority", mock.Anything, realmID, tc.priority, before).Return([]uuid.UUID{ticketID}, nil).Once()
			mockTickets.On("GetSummary", mock.Anything, ticketID).Return(ticket, nil).Once()
			mockNotifications.On("NotifyPriorityReminderBatch", mock.Anything, mock.MatchedBy(func(tickets []*models.Ticket) bool {
				return len(tickets) == 1 && tickets[0] == ticket
			}), mock.MatchedBy(func(rule *models.PriorityReminderRule) bool {
				return rule.RealmID == realmID && rule.Priority == tc.priority &&
					rule.Interval == tc.interval && rule.Before == before && rule.Title == tc.title
			})).Return(nil).Once()

			svc.notifyPriorityReminderJob(t.Context(), realmID, tc.priority, tc.interval, before, tc.title)

			mockNotifications.AssertExpectations(t)
			mockTickets.AssertExpectations(t)
		})
	}
}

// TestSchedulerService_Start_WorkingHours проверяет, что окно рабочего времени
// разбирается в Start и не меняет число зарегистрированных задач.
func TestSchedulerService_Start_WorkingHours(t *testing.T) {
	mockNotifications := new(mocks.MockNotificationService)
	mockNotifications.On("ListPriorityReminderRules", mock.Anything).Return([]*models.PriorityReminderRule{
		priorityReminderRule(uuid.New(), models.PriorityUrgent, time.Hour),
	}, nil).Once()
	mockNotifications.On("ListOverdueReminderRules", mock.Anything).Return([]*models.OverdueReminderRule{}, nil).Once()
	svc := NewSchedulerService(&SchedulerDeps{Tickets: new(mocks.MockTicketsService), Notifications: mockNotifications})

	err := svc.Start(&config.TicketConfig{
		WorkingHours: config.WorkingHoursConfig{
			Start: "08:00", End: "18:00", Timezone: "UTC", Days: []string{"mon"},
		},
	})
	assert.NoError(t, err)
	assert.True(t, svc.workingHours.Enabled())
	assert.Equal(t, "08:00-18:00 mon (UTC)", svc.workingHours.String())
	assert.Len(t, svc.cron.Jobs(), 1)
	assert.NoError(t, svc.Stop())
}

// TestSchedulerService_Jobs_SkippedOutsideWorkingHours — вне рабочего окна джобы
// выходят до выборки: сервис уведомлений не вызывается, значит дедуп-слот
// (reminder_last_sent) не занимается и напоминание не сдвигается на пол интервала.
// Окно берётся «на завтрашний день» — сегодняшний weekday гарантированно вне
// списка, результат не зависит от часа запуска теста.
func TestSchedulerService_Jobs_SkippedOutsideWorkingHours(t *testing.T) {
	tomorrow := time.Weekday((int(time.Now().Weekday()) + 1) % 7)
	window := calendar.NewWorkingHours(config.WorkingHoursConfig{
		Start: "08:00", End: "18:00", Days: []string{tomorrow.String()[:3]},
	})
	assert.False(t, window.Allows(time.Now()), "окно должно быть вне сегодняшнего дня")

	t.Run("priority reminder", func(t *testing.T) {
		mockNotifications := new(mocks.MockNotificationService)
		svc := NewSchedulerService(&SchedulerDeps{Tickets: new(mocks.MockTicketsService), Notifications: mockNotifications})
		svc.workingHours = window

		svc.notifyPriorityReminderJob(t.Context(), uuid.New(), models.PriorityUrgent, time.Hour, 72*time.Hour, "Срочная задача!")
		svc.notifyPriorityReminderJob(t.Context(), uuid.New(), models.PriorityHigh, 3*time.Hour, 72*time.Hour, "Важная задача")

		mockNotifications.AssertNotCalled(t, "GetActiveByPriority", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	})

	t.Run("overdue", func(t *testing.T) {
		mockNotifications := new(mocks.MockNotificationService)
		svc := NewSchedulerService(&SchedulerDeps{Tickets: new(mocks.MockTicketsService), Notifications: mockNotifications})
		svc.workingHours = window

		svc.notifyOverdueReminderJob(t.Context(), uuid.New(), models.PriorityHigh, 3*time.Hour, models.OverdueReminderDefaultTitle, 14, 2)

		mockNotifications.AssertNotCalled(t, "GetOverdueTicketIDsByPriority", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	})
}
