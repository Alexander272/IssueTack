package realms

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Alexander272/IssueTrack/backend/internal/constants"
	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/gin-gonic/gin"
	"github.com/goccy/go-json"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func overdueReminderHandler(t *testing.T, stub *stubPriorityReminderNotifications, user models.User) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)

	h := NewHandler(Deps{Notifications: stub})
	engine := gin.New()
	engine.Use(func(c *gin.Context) {
		if user.ID != uuid.Nil {
			c.Set(constants.CtxUser, user)
		}
	})
	engine.GET("/realms/:id/notifications/overdue-reminders", h.getOverdueReminderSettings)
	engine.PUT("/realms/:id/notifications/overdue-reminders", h.saveOverdueReminderSettings)
	return engine
}

func TestGetOverdueReminderSettings_ReturnsSettings(t *testing.T) {
	realmID, actorID := uuid.New(), uuid.New()
	stub := &stubPriorityReminderNotifications{overdueSettings: []*models.OverdueReminderSettingDTO{
		{Priority: models.PriorityUrgent, Enabled: true, IntervalMinutes: 60, Title: "Задача просрочена"},
	}}
	engine := overdueReminderHandler(t, stub, models.User{ID: actorID})

	req := httptest.NewRequest(http.MethodGet, "/realms/"+realmID.String()+"/notifications/overdue-reminders", nil)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var resp struct {
		Data []*models.OverdueReminderSettingDTO `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	require.Len(t, resp.Data, 1)
	assert.Equal(t, models.PriorityUrgent, resp.Data[0].Priority)
	assert.Equal(t, actorID, stub.gotActorID)
	assert.Equal(t, realmID, stub.gotRealmID)
}

func TestSaveOverdueReminderSettings_PassesBodyToService(t *testing.T) {
	realmID, actorID := uuid.New(), uuid.New()
	stub := &stubPriorityReminderNotifications{overdueSettings: []*models.OverdueReminderSettingDTO{
		{Priority: models.PriorityLow, Enabled: true, IntervalMinutes: 1440, Title: "Задача просрочена", Configured: true},
	}}
	engine := overdueReminderHandler(t, stub, models.User{ID: actorID})

	body := `{"reminders":[{"priority":"low","enabled":true,"intervalMinutes":1440,"title":"Задача просрочена"}]}`
	req := httptest.NewRequest(http.MethodPut, "/realms/"+realmID.String()+"/notifications/overdue-reminders", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.NotNil(t, stub.gotOverdueDTO)
	require.Len(t, stub.gotOverdueDTO.Reminders, 1)
	assert.Equal(t, models.PriorityLow, stub.gotOverdueDTO.Reminders[0].Priority)
	assert.Equal(t, realmID, stub.gotRealmID)
}

func TestOverdueReminderSettings_DeniedPropagates(t *testing.T) {
	stub := &stubPriorityReminderNotifications{err: models.ErrPermissionDenied}
	engine := overdueReminderHandler(t, stub, models.User{ID: uuid.New()})

	req := httptest.NewRequest(http.MethodGet, "/realms/"+uuid.New().String()+"/notifications/overdue-reminders", nil)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Contains(t, rec.Body.String(), "AU002")
}
