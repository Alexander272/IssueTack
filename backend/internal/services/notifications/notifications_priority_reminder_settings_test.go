package notifications

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/services/mocks"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// stubPriorityReminderRescheduler фиксирует правила, ушедшие на перепланирование.
type stubPriorityReminderRescheduler struct {
	rules        []*models.PriorityReminderRule
	overdueRules []*models.OverdueReminderRule
	err          error
}

func (s *stubPriorityReminderRescheduler) ReschedulePriorityReminder(_ context.Context, rule *models.PriorityReminderRule) error {
	s.rules = append(s.rules, rule)
	return s.err
}

func (s *stubPriorityReminderRescheduler) RescheduleOverdueReminder(_ context.Context, rule *models.OverdueReminderRule) error {
	s.overdueRules = append(s.overdueRules, rule)
	return s.err
}

// priorityReminderSettingsService собирает сервис настроек с заданным флагом
// «начальник области» (Casbin-чекер) и сохранёнными строками; дефолты —
// хардкод-фолбэк (3ч/1ч/72ч).
func priorityReminderSettingsService(isSupervisor bool, stored []*models.PriorityReminder) (*NotificationService, *mocks.MockNotificationsRepo, *stubPriorityReminderRescheduler) {
	mockRepo := new(mocks.MockNotificationsRepo)
	mockAccess := new(mocks.MockTicketAccessChecker)
	mockAccess.On("IsRealmSupervisor", mock.Anything, mock.Anything, mock.Anything).Return(isSupervisor, nil)
	mockRepo.On("GetPriorityReminders", mock.Anything, mock.Anything).Return(stored, nil).Maybe()

	svc := &NotificationService{
		repo:              mockRepo,
		supervisorChecker: mockAccess,
	}
	rescheduler := &stubPriorityReminderRescheduler{}
	svc.SetPriorityReminderRescheduler(rescheduler)
	return svc, mockRepo, rescheduler
}

func validPriorityReminderDTO() *models.SavePriorityReminderSettingsDTO {
	return &models.SavePriorityReminderSettingsDTO{Reminders: []*models.PriorityReminderSettingDTO{
		{Priority: models.PriorityHigh, Enabled: true, IntervalMinutes: 120, BeforeMinutes: 2880, Title: "Важная задача"},
		{Priority: models.PriorityUrgent, Enabled: true, IntervalMinutes: 30, BeforeMinutes: 1440, Title: "Срочная задача!"},
	}}
}

func TestNotificationService_GetPriorityReminderSettings_DefaultsWhenNotConfigured(t *testing.T) {
	actorID := uuid.New()
	svc, mockRepo, _ := priorityReminderSettingsService(true, []*models.PriorityReminder{})

	settings, err := svc.GetPriorityReminderSettings(context.Background(), actorID, uuid.New())

	require.NoError(t, err)
	require.Len(t, settings, 2)
	assert.Equal(t, models.PriorityHigh, settings[0].Priority)
	assert.False(t, settings[0].Configured, "без сохранённой строки действуют дефолты конфига")
	assert.Equal(t, 180, settings[0].IntervalMinutes)
	assert.Equal(t, 4320, settings[0].BeforeMinutes)
	assert.Equal(t, "Важная задача", settings[0].Title)

	assert.Equal(t, models.PriorityUrgent, settings[1].Priority)
	assert.False(t, settings[1].Configured)
	assert.Equal(t, 60, settings[1].IntervalMinutes)
	assert.Equal(t, 4320, settings[1].BeforeMinutes)
	assert.Equal(t, "Срочная задача!", settings[1].Title)
	mockRepo.AssertExpectations(t)
}

func TestNotificationService_GetPriorityReminderSettings_StoredRowWins(t *testing.T) {
	actorID := uuid.New()
	realmID := uuid.New()
	stored := []*models.PriorityReminder{
		{RealmID: realmID, Priority: models.PriorityHigh, Enabled: false, IntervalMinutes: 45, BeforeMinutes: 1440, Title: "Свой заголовок"},
	}
	svc, _, _ := priorityReminderSettingsService(true, stored)

	settings, err := svc.GetPriorityReminderSettings(context.Background(), actorID, realmID)

	require.NoError(t, err)
	require.Len(t, settings, 2)
	assert.True(t, settings[0].Configured)
	assert.False(t, settings[0].Enabled)
	assert.Equal(t, 45, settings[0].IntervalMinutes)
	assert.Equal(t, "Свой заголовок", settings[0].Title)
	assert.False(t, settings[1].Configured, "urgent не сохранён — дефолт")
}

func TestNotificationService_GetPriorityReminderSettings_NonSupervisorDenied(t *testing.T) {
	svc, mockRepo, _ := priorityReminderSettingsService(false, nil)

	_, err := svc.GetPriorityReminderSettings(context.Background(), uuid.New(), uuid.New())

	require.ErrorIs(t, err, models.ErrPermissionDenied)
	mockRepo.AssertNotCalled(t, "GetPriorityReminders", mock.Anything, mock.Anything)
}

func TestNotificationService_SavePriorityReminderSettings_SuccessReschedules(t *testing.T) {
	actorID := uuid.New()
	realmID := uuid.New()
	svc, mockRepo, rescheduler := priorityReminderSettingsService(true, nil)
	mockRepo.On("UpsertPriorityReminder", mock.Anything, nil, mock.MatchedBy(func(r *models.PriorityReminder) bool {
		return r.RealmID == realmID
	})).Return(nil).Times(2)

	saved, err := svc.SavePriorityReminderSettings(context.Background(), actorID, realmID, validPriorityReminderDTO())

	require.NoError(t, err)
	require.Len(t, saved, 2)
	assert.True(t, saved[0].Configured)
	mockRepo.AssertExpectations(t)

	require.Len(t, rescheduler.rules, 2, "оба приоритета должны уйти на перепланирование")
	assert.Equal(t, models.PriorityHigh, rescheduler.rules[0].Priority)
	assert.Equal(t, 2*time.Hour, rescheduler.rules[0].Interval)
	assert.Equal(t, 48*time.Hour, rescheduler.rules[0].Before)
	assert.Equal(t, models.PriorityUrgent, rescheduler.rules[1].Priority)
	assert.Equal(t, 30*time.Minute, rescheduler.rules[1].Interval)
}

func TestNotificationService_SavePriorityReminderSettings_NonSupervisorDenied(t *testing.T) {
	svc, mockRepo, rescheduler := priorityReminderSettingsService(false, nil)

	_, err := svc.SavePriorityReminderSettings(context.Background(), uuid.New(), uuid.New(), validPriorityReminderDTO())

	require.ErrorIs(t, err, models.ErrPermissionDenied)
	mockRepo.AssertNotCalled(t, "UpsertPriorityReminder", mock.Anything, mock.Anything, mock.Anything)
	assert.Empty(t, rescheduler.rules)
}

func TestNotificationService_SavePriorityReminderSettings_Validation(t *testing.T) {
	actorID := uuid.New()

	cases := []struct {
		name   string
		mutate func(dto *models.SavePriorityReminderSettingsDTO)
	}{
		{"интервал слишком мал", func(d *models.SavePriorityReminderSettingsDTO) { d.Reminders[0].IntervalMinutes = 1 }},
		{"интервал слишком велик", func(d *models.SavePriorityReminderSettingsDTO) { d.Reminders[1].IntervalMinutes = 100000 }},
		{"окно отрицательное", func(d *models.SavePriorityReminderSettingsDTO) { d.Reminders[0].BeforeMinutes = -1 }},
		{"пустой заголовок", func(d *models.SavePriorityReminderSettingsDTO) { d.Reminders[0].Title = "  " }},
		{"нет одного приоритета", func(d *models.SavePriorityReminderSettingsDTO) { d.Reminders = d.Reminders[:1] }},
		{"дубль приоритета", func(d *models.SavePriorityReminderSettingsDTO) { d.Reminders[1].Priority = models.PriorityHigh }},
		{"неподдерживаемый приоритет", func(d *models.SavePriorityReminderSettingsDTO) { d.Reminders[1].Priority = models.PriorityLow }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, mockRepo, rescheduler := priorityReminderSettingsService(true, nil)
			dto := validPriorityReminderDTO()
			tc.mutate(dto)

			_, err := svc.SavePriorityReminderSettings(context.Background(), actorID, uuid.New(), dto)

			require.ErrorIs(t, err, models.ErrInvalidInput)
			mockRepo.AssertNotCalled(t, "UpsertPriorityReminder", mock.Anything, mock.Anything, mock.Anything)
			assert.Empty(t, rescheduler.rules)
		})
	}
}

func TestNotificationService_SavePriorityReminderSettings_RescheduleError(t *testing.T) {
	actorID := uuid.New()
	svc, mockRepo, rescheduler := priorityReminderSettingsService(true, nil)
	rescheduler.err = errors.New("boom")
	mockRepo.On("UpsertPriorityReminder", mock.Anything, nil, mock.Anything).Return(nil).Times(2)

	_, err := svc.SavePriorityReminderSettings(context.Background(), actorID, uuid.New(), validPriorityReminderDTO())

	require.Error(t, err, "сбой перепланирования возвращается вызывающему; настройки уже в БД, повторный PUT доведёт расписание")
	mockRepo.AssertExpectations(t)
}

// PriorityReminderRules дополняет единственную сохранённую строку дефолтами конфига,
// включая случай «интервал 0 в конфиге = выключено».
func TestNotificationService_PriorityReminderRules_MergesDefaults(t *testing.T) {
	realmID := uuid.New()
	svc, _, _ := priorityReminderSettingsService(false, []*models.PriorityReminder{
		{RealmID: realmID, Priority: models.PriorityUrgent, Enabled: true, IntervalMinutes: 15, BeforeMinutes: 60, Title: "Быстро"},
	})
	svc.reminderDefaults = &models.PriorityReminderDefaults{
		HighInterval:   5 * time.Hour,
		UrgentInterval: 0,
		Before:         24 * time.Hour,
	}

	rules, err := svc.PriorityReminderRules(context.Background(), realmID)

	require.NoError(t, err)
	require.Len(t, rules, 2)
	assert.Equal(t, 5*time.Hour, rules[0].Interval)
	assert.True(t, rules[0].Enabled)
	assert.Equal(t, 24*time.Hour, rules[0].Before)
	assert.Equal(t, "Важная задача", rules[0].Title)

	assert.Equal(t, 15*time.Minute, rules[1].Interval)
	assert.Equal(t, time.Hour, rules[1].Before)
	assert.Equal(t, "Быстро", rules[1].Title)
}

// NotifyPriorityReminder с кастомным заголовком правила: заголовок уходит в DTO канала.
func TestNotificationService_NotifyPriorityReminder_CustomTitle(t *testing.T) {
	mockRepo, mockNotifier, svc := notificationServiceFixtures()

	assigneeID := uuid.New()
	ticket := &models.Ticket{
		ID:       uuid.New(),
		Title:    "High priority task",
		Assignee: &models.UserShort{ID: assigneeID},
	}
	rule := &models.PriorityReminderRule{
		Priority: models.PriorityHigh,
		Interval: 2 * time.Hour,
		Title:    "Своё напоминание",
	}

	mockRepo.On("CanSendReminder", mock.Anything, ticket.ID, models.EventReminderHigh, reminderDedupInterval(2*time.Hour)).Return(true, nil).Once()
	mockNotifier.On("Notify", mock.Anything, assigneeID, mock.MatchedBy(func(dto *models.CreateNotificationDTO) bool {
		return dto.Title == "Своё напоминание" && dto.Type == string(models.NotificationTicketReminderHigh)
	}), mock.Anything).Return(true, nil).Once()
	mockRepo.On("Create", mock.Anything, nil, mock.Anything).Return(nil).Once()

	err := svc.NotifyPriorityReminder(context.Background(), ticket, rule)

	require.NoError(t, err)
	mockRepo.AssertExpectations(t)
	mockNotifier.AssertExpectations(t)
}
