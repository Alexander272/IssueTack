package realms

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Alexander272/IssueTrack/backend/internal/constants"
	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/services/notifications"
	"github.com/gin-gonic/gin"
	"github.com/goccy/go-json"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// stubPriorityReminderNotifications реализует notifications.Notifications через
// встраивание интерфейса: проверяются только методы настроек напоминаний.
type stubPriorityReminderNotifications struct {
	notifications.Notifications

	settings        []*models.PriorityReminderSettingDTO
	overdueSettings []*models.OverdueReminderSettingDTO
	combined        *models.ReminderSettingsDTO
	err             error

	gotActorID    uuid.UUID
	gotRealmID    uuid.UUID
	gotDTO        *models.SavePriorityReminderSettingsDTO
	gotOverdueDTO *models.SaveOverdueReminderSettingsDTO
	gotCombined   *models.SaveReminderSettingsDTO
}

func (s *stubPriorityReminderNotifications) GetPriorityReminderSettings(_ context.Context, actorID, realmID uuid.UUID) ([]*models.PriorityReminderSettingDTO, error) {
	s.gotActorID, s.gotRealmID = actorID, realmID
	return s.settings, s.err
}

func (s *stubPriorityReminderNotifications) SavePriorityReminderSettings(_ context.Context, actorID, realmID uuid.UUID, dto *models.SavePriorityReminderSettingsDTO) ([]*models.PriorityReminderSettingDTO, error) {
	s.gotActorID, s.gotRealmID, s.gotDTO = actorID, realmID, dto
	return s.settings, s.err
}

func (s *stubPriorityReminderNotifications) GetOverdueReminderSettings(_ context.Context, actorID, realmID uuid.UUID) ([]*models.OverdueReminderSettingDTO, error) {
	s.gotActorID, s.gotRealmID = actorID, realmID
	return s.overdueSettings, s.err
}

func (s *stubPriorityReminderNotifications) SaveOverdueReminderSettings(_ context.Context, actorID, realmID uuid.UUID, dto *models.SaveOverdueReminderSettingsDTO) ([]*models.OverdueReminderSettingDTO, error) {
	s.gotActorID, s.gotRealmID, s.gotOverdueDTO = actorID, realmID, dto
	return s.overdueSettings, s.err
}

func (s *stubPriorityReminderNotifications) GetReminderSettings(_ context.Context, actorID, realmID uuid.UUID) (*models.ReminderSettingsDTO, error) {
	s.gotActorID, s.gotRealmID = actorID, realmID
	return s.combined, s.err
}

func (s *stubPriorityReminderNotifications) SaveReminderSettings(_ context.Context, actorID, realmID uuid.UUID, dto *models.SaveReminderSettingsDTO) (*models.ReminderSettingsDTO, error) {
	s.gotActorID, s.gotRealmID, s.gotCombined = actorID, realmID, dto
	return s.combined, s.err
}

func priorityReminderHandler(t *testing.T, stub *stubPriorityReminderNotifications, user models.User) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)

	h := NewHandler(Deps{Notifications: stub})
	engine := gin.New()
	engine.Use(func(c *gin.Context) {
		if user.ID != uuid.Nil {
			c.Set(constants.CtxUser, user)
		}
	})
	engine.GET("/realms/:id/notifications/priority-reminders", h.getPriorityReminderSettings)
	engine.PUT("/realms/:id/notifications/priority-reminders", h.savePriorityReminderSettings)
	engine.GET("/realms/:id/notifications/reminder-settings", h.getReminderSettings)
	engine.PUT("/realms/:id/notifications/reminder-settings", h.saveReminderSettings)
	return engine
}

func TestGetPriorityReminderSettings_ReturnsSettings(t *testing.T) {
	realmID, actorID := uuid.New(), uuid.New()
	stub := &stubPriorityReminderNotifications{settings: []*models.PriorityReminderSettingDTO{
		{Priority: models.PriorityHigh, Enabled: true, IntervalMinutes: 180, BeforeMinutes: 4320, Title: "Важная задача"},
	}}
	engine := priorityReminderHandler(t, stub, models.User{ID: actorID})

	req := httptest.NewRequest(http.MethodGet, "/realms/"+realmID.String()+"/notifications/priority-reminders", nil)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var resp struct {
		Data []*models.PriorityReminderSettingDTO `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	require.Len(t, resp.Data, 1)
	assert.Equal(t, models.PriorityHigh, resp.Data[0].Priority)
	assert.Equal(t, actorID, stub.gotActorID)
	assert.Equal(t, realmID, stub.gotRealmID)
}

func TestSavePriorityReminderSettings_PassesBodyToService(t *testing.T) {
	realmID, actorID := uuid.New(), uuid.New()
	stub := &stubPriorityReminderNotifications{settings: []*models.PriorityReminderSettingDTO{
		{Priority: models.PriorityUrgent, Enabled: true, IntervalMinutes: 30, BeforeMinutes: 1440, Title: "Срочная задача!", Configured: true},
	}}
	engine := priorityReminderHandler(t, stub, models.User{ID: actorID})

	body := `{"reminders":[{"priority":"urgent","enabled":true,"intervalMinutes":30,"beforeMinutes":1440,"title":"Срочная задача!"}]}`
	req := httptest.NewRequest(http.MethodPut, "/realms/"+realmID.String()+"/notifications/priority-reminders", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.NotNil(t, stub.gotDTO)
	require.Len(t, stub.gotDTO.Reminders, 1)
	assert.Equal(t, models.PriorityUrgent, stub.gotDTO.Reminders[0].Priority)
	assert.Equal(t, 30, stub.gotDTO.Reminders[0].IntervalMinutes)
	assert.Equal(t, realmID, stub.gotRealmID)
}

func TestPriorityReminderSettings_DeniedPropagates(t *testing.T) {
	stub := &stubPriorityReminderNotifications{err: models.ErrPermissionDenied}
	engine := priorityReminderHandler(t, stub, models.User{ID: uuid.New()})

	req := httptest.NewRequest(http.MethodGet, "/realms/"+uuid.New().String()+"/notifications/priority-reminders", nil)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Contains(t, rec.Body.String(), "AU002")
}

func TestSaveReminderSettings_CombinedPassesBody(t *testing.T) {
	realmID, actorID := uuid.New(), uuid.New()
	stub := &stubPriorityReminderNotifications{combined: &models.ReminderSettingsDTO{
		Reminders:        []*models.PriorityReminderSettingDTO{{Priority: models.PriorityHigh, Enabled: true, IntervalMinutes: 180, BeforeMinutes: 4320, Title: "Важная задача", Configured: true}},
		OverdueReminders: []*models.OverdueReminderSettingDTO{{Priority: models.PriorityLow, Enabled: true, IntervalMinutes: 1440, Title: "Напоминание о просроченной задаче", Configured: true}},
	}}
	engine := priorityReminderHandler(t, stub, models.User{ID: actorID})

	body := `{"reminders":[{"priority":"high","enabled":true,"intervalMinutes":180,"beforeMinutes":4320,"title":"Важная задача"}],"overdueReminders":[{"priority":"low","enabled":true,"intervalMinutes":1440,"title":"Напоминание о просроченной задаче"}]}`
	req := httptest.NewRequest(http.MethodPut, "/realms/"+realmID.String()+"/notifications/reminder-settings", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.NotNil(t, stub.gotCombined)
	require.Len(t, stub.gotCombined.Reminders, 1)
	require.Len(t, stub.gotCombined.OverdueReminders, 1)
	assert.Equal(t, realmID, stub.gotRealmID)
	assert.Equal(t, actorID, stub.gotActorID)
}

func TestPriorityReminderSettings_InvalidRealmID(t *testing.T) {
	stub := &stubPriorityReminderNotifications{}
	engine := priorityReminderHandler(t, stub, models.User{ID: uuid.New()})

	req := httptest.NewRequest(http.MethodGet, "/realms/not-a-uuid/notifications/priority-reminders", nil)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
}
