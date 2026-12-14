package transport

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Alexander272/IssueTrack/backend/internal/config"
	"github.com/Alexander272/IssueTrack/backend/internal/services"
	mattermostsvc "github.com/Alexander272/IssueTrack/backend/internal/services/mattermost"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeScheduler — минимальный двойник интерфейса планировщика для проб.
type fakeScheduler struct {
	alive bool
}

func (f *fakeScheduler) Start(*config.TicketConfig) error { f.alive = true; return nil }
func (f *fakeScheduler) Stop() error                      { f.alive = false; return nil }
func (f *fakeScheduler) Alive() bool                      { return f.alive }

// fakeMattermost встраивает nil-интерфейс и переопределяет только Ping.
type fakeMattermost struct {
	mattermostsvc.Mattermost
	err error
}

func (f *fakeMattermost) Ping(context.Context) error { return f.err }

func healthRouter(svc *services.Services) *gin.Engine {
	gin.SetMode(gin.TestMode)
	h := &Handler{services: svc}
	router := gin.New()
	h.registerHealth(router)
	return router
}

func newHealthServices(schedulerAlive bool, mmErr error) *services.Services {
	return &services.Services{
		Scheduler:  &fakeScheduler{alive: schedulerAlive},
		Mattermost: &fakeMattermost{err: mmErr},
	}
}

func TestHealthz_AlwaysOk(t *testing.T) {
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	healthRouter(newHealthServices(false, errors.New("mm down"))).ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"status":"ok"`)
}

func TestReadyz_AllReady(t *testing.T) {
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	healthRouter(newHealthServices(true, nil)).ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Contains(t, w.Body.String(), `"database":"ok"`)
	assert.Contains(t, w.Body.String(), `"scheduler":"ok"`)
	assert.Contains(t, w.Body.String(), `"mattermost":"ok"`)
}

func TestReadyz_SchedulerDown(t *testing.T) {
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	healthRouter(newHealthServices(false, nil)).ServeHTTP(w, req)

	require.Equal(t, http.StatusServiceUnavailable, w.Code)
	assert.Contains(t, w.Body.String(), `"status":"not_ready"`)
	assert.Contains(t, w.Body.String(), `"scheduler":"down"`)
}

func TestReadyz_MattermostDown(t *testing.T) {
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	healthRouter(newHealthServices(true, errors.New("connection refused"))).ServeHTTP(w, req)

	require.Equal(t, http.StatusServiceUnavailable, w.Code)
	assert.Contains(t, w.Body.String(), `"mattermost":"error: connection refused"`)
}
