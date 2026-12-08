package services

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
	_, _, _, _, _, _, _, ticketSvc := ticketServiceFixtures()
	svc := NewSchedulerService(&SchedulerDeps{Tickets: ticketSvc})

	err := svc.Start(&config.TicketConfig{ResolvedToClosedAfter: 0})
	assert.NoError(t, err)
	assert.Len(t, svc.cron.Jobs(), 0)
}

func TestSchedulerService_Start_Enabled(t *testing.T) {
	_, _, _, _, _, _, _, ticketSvc := ticketServiceFixtures()
	svc := NewSchedulerService(&SchedulerDeps{Tickets: ticketSvc})

	err := svc.Start(&config.TicketConfig{
		ResolvedToClosedAfter: 168 * time.Hour,
		AutoCloseSchedule:     "@every 1h",
	})
	assert.NoError(t, err)
	assert.Len(t, svc.cron.Jobs(), 1)
	assert.NoError(t, svc.Stop())
}

func TestSchedulerService_Start_InvalidSchedule(t *testing.T) {
	_, _, _, _, _, _, _, ticketSvc := ticketServiceFixtures()
	svc := NewSchedulerService(&SchedulerDeps{Tickets: ticketSvc})

	err := svc.Start(&config.TicketConfig{
		ResolvedToClosedAfter: 168 * time.Hour,
		AutoCloseSchedule:     "not-a-cron",
	})
	assert.Error(t, err)
	assert.NoError(t, svc.Stop())
}

// TestSchedulerService_Start_PriorityReminders проверяет, что расписания напоминаний
// по приоритету регистрируются отдельными задачами и что пустое расписание отключает задачу.
func TestSchedulerService_Start_PriorityReminders(t *testing.T) {
	_, _, _, _, _, _, _, ticketSvc := ticketServiceFixtures()
	svc := NewSchedulerService(&SchedulerDeps{Tickets: ticketSvc})

	err := svc.Start(&config.TicketConfig{
		NotifyHighPriorityInterval:   3 * time.Hour,
		NotifyUrgentPriorityInterval: time.Hour,
	})
	assert.NoError(t, err)
	assert.Len(t, svc.cron.Jobs(), 2)
	assert.NoError(t, svc.Stop())

	svc = NewSchedulerService(&SchedulerDeps{Tickets: ticketSvc})
	err = svc.Start(&config.TicketConfig{
		NotifyHighPriorityInterval:   0,
		NotifyUrgentPriorityInterval: 0,
	})
	assert.NoError(t, err)
	assert.Len(t, svc.cron.Jobs(), 0)
	assert.NoError(t, svc.Stop())
}

// TestSchedulerService_NotifyUrgentPriorityJob проверяет, что задача берёт активные
// заявки с критичным приоритетом в окне до срока и отправляет по каждой напоминание
// через сервис.
func TestSchedulerService_NotifyUrgentPriorityJob(t *testing.T) {
	mockTickets := new(mocks.MockTicketsService)
	mockNotifications := new(mocks.MockNotificationService)
	svc := NewSchedulerService(&SchedulerDeps{Tickets: mockTickets, Notifications: mockNotifications})

	ticketID := uuid.New()
	ticket := &models.Ticket{ID: ticketID, Priority: models.PriorityUrgent}
	before := 72 * time.Hour

	mockNotifications.On("GetActiveByPriorityGlobal", mock.Anything, models.PriorityUrgent, before).Return([]uuid.UUID{ticketID}, nil).Once()
	mockTickets.On("GetSummary", mock.Anything, ticketID).Return(ticket, nil).Once()
	mockNotifications.On("NotifyReminderUrgent", mock.Anything, ticket, mock.AnythingOfType("time.Duration")).Return(nil).Once()

	svc.notifyUrgentPriorityJob(t.Context(), time.Hour, before)

	mockNotifications.AssertExpectations(t)
	mockTickets.AssertExpectations(t)
}

// TestSchedulerService_NotifyHighPriorityJob проверяет проброс окна до срока для
// высокого приоритета: оно уходит в выборку, а не теряется в планировщике.
func TestSchedulerService_NotifyHighPriorityJob(t *testing.T) {
	mockTickets := new(mocks.MockTicketsService)
	mockNotifications := new(mocks.MockNotificationService)
	svc := NewSchedulerService(&SchedulerDeps{Tickets: mockTickets, Notifications: mockNotifications})

	ticketID := uuid.New()
	ticket := &models.Ticket{ID: ticketID, Priority: models.PriorityHigh}
	before := 72 * time.Hour

	mockNotifications.On("GetActiveByPriorityGlobal", mock.Anything, models.PriorityHigh, before).Return([]uuid.UUID{ticketID}, nil).Once()
	mockTickets.On("GetSummary", mock.Anything, ticketID).Return(ticket, nil).Once()
	mockNotifications.On("NotifyReminderHigh", mock.Anything, ticket, mock.AnythingOfType("time.Duration")).Return(nil).Once()

	svc.notifyHighPriorityJob(t.Context(), 3*time.Hour, before)

	mockNotifications.AssertExpectations(t)
	mockTickets.AssertExpectations(t)
}

// TestSchedulerService_Start_WorkingHours проверяет, что окно рабочего времени
// разбирается в Start и не меняет число зарегистрированных задач.
func TestSchedulerService_Start_WorkingHours(t *testing.T) {
	_, _, _, _, _, _, _, ticketSvc := ticketServiceFixtures()
	svc := NewSchedulerService(&SchedulerDeps{Tickets: ticketSvc})

	err := svc.Start(&config.TicketConfig{
		NotifyUrgentPriorityInterval: time.Hour,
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

		svc.notifyUrgentPriorityJob(t.Context(), time.Hour, 72*time.Hour)
		svc.notifyHighPriorityJob(t.Context(), 3*time.Hour, 72*time.Hour)

		mockNotifications.AssertNotCalled(t, "GetActiveByPriorityGlobal", mock.Anything, mock.Anything, mock.Anything)
	})

	t.Run("overdue", func(t *testing.T) {
		mockNotifications := new(mocks.MockNotificationService)
		svc := NewSchedulerService(&SchedulerDeps{Tickets: new(mocks.MockTicketsService), Notifications: mockNotifications})
		svc.workingHours = window

		svc.notifyOverdueJob(t.Context())

		mockNotifications.AssertNotCalled(t, "GetOverdueTicketIDs", mock.Anything, mock.Anything)
	})
}
