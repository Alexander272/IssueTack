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

// overdueReminderSettingsService собирает сервис настроек просрочки с флагом
// «начальник области» (Casbin-чекер) и сохранёнными строками.
func overdueReminderSettingsService(isSupervisor bool, stored []*models.OverdueReminder) (*NotificationService, *mocks.MockNotificationsRepo, *stubPriorityReminderRescheduler) {
	mockRepo := new(mocks.MockNotificationsRepo)
	mockAccess := new(mocks.MockTicketAccessChecker)
	mockAccess.On("IsRealmSupervisor", mock.Anything, mock.Anything, mock.Anything).Return(isSupervisor, nil)
	mockRepo.On("GetOverdueReminders", mock.Anything, mock.Anything).Return(stored, nil).Maybe()

	svc := &NotificationService{
		repo:              mockRepo,
		supervisorChecker: mockAccess,
	}
	rescheduler := &stubPriorityReminderRescheduler{}
	svc.SetPriorityReminderRescheduler(rescheduler)
	return svc, mockRepo, rescheduler
}

func validOverdueReminderDTO() *models.SaveOverdueReminderSettingsDTO {
	return &models.SaveOverdueReminderSettingsDTO{Reminders: []*models.OverdueReminderSettingDTO{
		{Priority: models.PriorityLow, Enabled: true, IntervalMinutes: 1440, Title: "Задача просрочена"},
		{Priority: models.PriorityMedium, Enabled: true, IntervalMinutes: 360, Title: "Задача просрочена"},
		{Priority: models.PriorityHigh, Enabled: true, IntervalMinutes: 180, Title: "Задача просрочена"},
		{Priority: models.PriorityUrgent, Enabled: false, IntervalMinutes: 60, Title: "Срочно просрочена", EscalationAfterDays: 3, EscalationDays: 2},
	}}
}

func TestNotificationService_GetOverdueReminderSettings_LadderDefaults(t *testing.T) {
	actorID := uuid.New()
	svc, mockRepo, _ := overdueReminderSettingsService(true, []*models.OverdueReminder{})

	settings, err := svc.GetOverdueReminderSettings(context.Background(), actorID, uuid.New())

	require.NoError(t, err)
	require.Len(t, settings, 4)
	want := []struct {
		priority      models.Priority
		minutes       int
		escalationDay int
	}{
		{models.PriorityLow, 1440, 30},
		{models.PriorityMedium, 360, 30},
		{models.PriorityHigh, 180, 14},
		{models.PriorityUrgent, 60, 7},
	}
	for i, w := range want {
		assert.Equal(t, w.priority, settings[i].Priority)
		assert.False(t, settings[i].Configured, "без строки действует дефолт лестницы")
		assert.Equal(t, w.minutes, settings[i].IntervalMinutes)
		assert.Equal(t, w.escalationDay, settings[i].EscalationAfterDays)
		assert.Equal(t, 0, settings[i].EscalationDays, "эскалация по умолчанию выключена")
		assert.True(t, settings[i].Enabled)
		assert.Equal(t, models.OverdueReminderDefaultTitle, settings[i].Title)
	}
	mockRepo.AssertExpectations(t)
}

func TestNotificationService_GetOverdueReminderSettings_StoredRowWins(t *testing.T) {
	actorID := uuid.New()
	realmID := uuid.New()
	stored := []*models.OverdueReminder{
		{RealmID: realmID, Priority: models.PriorityUrgent, Enabled: false, IntervalMinutes: 15, Title: "Горит"},
	}
	svc, _, _ := overdueReminderSettingsService(true, stored)

	settings, err := svc.GetOverdueReminderSettings(context.Background(), actorID, realmID)

	require.NoError(t, err)
	require.Len(t, settings, 4)
	assert.True(t, settings[3].Configured)
	assert.False(t, settings[3].Enabled)
	assert.Equal(t, 15, settings[3].IntervalMinutes)
	assert.Equal(t, "Горит", settings[3].Title)
	assert.False(t, settings[0].Configured, "low не сохранён — дефолт лестницы")
}

func TestNotificationService_GetOverdueReminderSettings_NonSupervisorDenied(t *testing.T) {
	svc, mockRepo, _ := overdueReminderSettingsService(false, nil)

	_, err := svc.GetOverdueReminderSettings(context.Background(), uuid.New(), uuid.New())

	require.ErrorIs(t, err, models.ErrPermissionDenied)
	mockRepo.AssertNotCalled(t, "GetOverdueReminders", mock.Anything, mock.Anything)
}

func TestNotificationService_SaveOverdueReminderSettings_SuccessReschedules(t *testing.T) {
	actorID := uuid.New()
	realmID := uuid.New()
	svc, mockRepo, rescheduler := overdueReminderSettingsService(true, nil)
	mockRepo.On("UpsertOverdueReminder", mock.Anything, nil, mock.MatchedBy(func(r *models.OverdueReminder) bool {
		return r.RealmID == realmID
	})).Return(nil).Times(4)

	saved, err := svc.SaveOverdueReminderSettings(context.Background(), actorID, realmID, validOverdueReminderDTO())

	require.NoError(t, err)
	require.Len(t, saved, 4)
	assert.True(t, saved[0].Configured)
	mockRepo.AssertExpectations(t)

	require.Len(t, rescheduler.overdueRules, 4, "все приоритеты должны уйти на перепланирование")
	assert.Equal(t, models.PriorityLow, rescheduler.overdueRules[0].Priority)
	assert.Equal(t, 24*time.Hour, rescheduler.overdueRules[0].Interval)
	assert.Equal(t, models.PriorityUrgent, rescheduler.overdueRules[3].Priority)
	assert.Equal(t, time.Hour, rescheduler.overdueRules[3].Interval)
	assert.False(t, rescheduler.overdueRules[3].Enabled)
	assert.Equal(t, 3, rescheduler.overdueRules[3].EscalationAfterDays)
	assert.Equal(t, 2, rescheduler.overdueRules[3].EscalationDays)
}

func TestNotificationService_SaveOverdueReminderSettings_NonSupervisorDenied(t *testing.T) {
	svc, mockRepo, rescheduler := overdueReminderSettingsService(false, nil)

	_, err := svc.SaveOverdueReminderSettings(context.Background(), uuid.New(), uuid.New(), validOverdueReminderDTO())

	require.ErrorIs(t, err, models.ErrPermissionDenied)
	mockRepo.AssertNotCalled(t, "UpsertOverdueReminder", mock.Anything, mock.Anything, mock.Anything)
	assert.Empty(t, rescheduler.overdueRules)
}

func TestNotificationService_SaveOverdueReminderSettings_Validation(t *testing.T) {
	actorID := uuid.New()

	cases := []struct {
		name   string
		mutate func(dto *models.SaveOverdueReminderSettingsDTO)
	}{
		{"интервал слишком мал", func(d *models.SaveOverdueReminderSettingsDTO) { d.Reminders[0].IntervalMinutes = 1 }},
		{"порог эскалации отрицательный", func(d *models.SaveOverdueReminderSettingsDTO) { d.Reminders[0].EscalationAfterDays = -1 }},
		{"периодичность эскалации слишком велика", func(d *models.SaveOverdueReminderSettingsDTO) { d.Reminders[0].EscalationDays = 31 }},
		{"пустой заголовок", func(d *models.SaveOverdueReminderSettingsDTO) { d.Reminders[2].Title = " " }},
		{"нет одного приоритета", func(d *models.SaveOverdueReminderSettingsDTO) { d.Reminders = d.Reminders[:3] }},
		{"дубль приоритета", func(d *models.SaveOverdueReminderSettingsDTO) { d.Reminders[3].Priority = models.PriorityLow }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, mockRepo, rescheduler := overdueReminderSettingsService(true, nil)
			dto := validOverdueReminderDTO()
			tc.mutate(dto)

			_, err := svc.SaveOverdueReminderSettings(context.Background(), actorID, uuid.New(), dto)

			require.ErrorIs(t, err, models.ErrInvalidInput)
			mockRepo.AssertNotCalled(t, "UpsertOverdueReminder", mock.Anything, mock.Anything, mock.Anything)
			assert.Empty(t, rescheduler.overdueRules)
		})
	}
}

// Комбинированное сохранение: обе группы одним вызовом, перепланирование всех джобов.
func TestNotificationService_SaveReminderSettings_Success(t *testing.T) {
	actorID := uuid.New()
	realmID := uuid.New()
	svc, mockRepo, rescheduler := overdueReminderSettingsService(true, nil)
	mockRepo.On("UpsertPriorityReminder", mock.Anything, mock.Anything, mock.Anything).Return(nil).Times(2)
	mockRepo.On("UpsertOverdueReminder", mock.Anything, mock.Anything, mock.Anything).Return(nil).Times(4)

	saved, err := svc.SaveReminderSettings(context.Background(), actorID, realmID, &models.SaveReminderSettingsDTO{
		Reminders:        validPriorityReminderDTO().Reminders,
		OverdueReminders: validOverdueReminderDTO().Reminders,
	})

	require.NoError(t, err)
	assert.Len(t, saved.Reminders, 2)
	assert.Len(t, saved.OverdueReminders, 4)
	assert.True(t, saved.OverdueReminders[0].Configured)
	mockRepo.AssertExpectations(t)
	assert.Len(t, rescheduler.rules, 2)
	assert.Len(t, rescheduler.overdueRules, 4)
}

func TestNotificationService_SaveOverdueReminderSettings_RescheduleError(t *testing.T) {
	actorID := uuid.New()
	svc, mockRepo, rescheduler := overdueReminderSettingsService(true, nil)
	rescheduler.err = errors.New("boom")
	mockRepo.On("UpsertOverdueReminder", mock.Anything, nil, mock.Anything).Return(nil).Times(4)

	_, err := svc.SaveOverdueReminderSettings(context.Background(), actorID, uuid.New(), validOverdueReminderDTO())

	require.Error(t, err, "сбой перепланирования возвращается вызывающему; настройки уже в БД")
	mockRepo.AssertExpectations(t)
}
