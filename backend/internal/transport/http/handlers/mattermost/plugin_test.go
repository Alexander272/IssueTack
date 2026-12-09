package mattermost

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Alexander272/IssueTrack/backend/internal/config"
	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/services/mattermost"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/middleware"
	"github.com/gin-gonic/gin"
	"github.com/goccy/go-json"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// runPluginGuarded invokes middleware.PluginTokenGuard as a middleware on a minimal route so
// that the pass-through case actually runs c.Next().
func runPluginGuarded(t *testing.T, token, auth string) (*httptest.ResponseRecorder, bool) {
	t.Helper()

	engine := gin.New()
	engine.Use(middleware.PluginTokenGuard(token))
	hit := false
	engine.GET("/", func(c *gin.Context) { hit = true })

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	return rec, hit
}

func TestPluginTokenGuard(t *testing.T) {
	tests := []struct {
		name      string
		token     string
		auth      string
		wantCode  int
		wantAbort bool
	}{
		{name: "empty config token disables plugin", token: "", auth: "Bearer secret", wantCode: http.StatusUnauthorized, wantAbort: true},
		{name: "missing Authorization header", token: "secret", auth: "", wantCode: http.StatusUnauthorized, wantAbort: true},
		{name: "non-bearer token", token: "secret", auth: "secret", wantCode: http.StatusUnauthorized, wantAbort: true},
		{name: "wrong token", token: "secret", auth: "Bearer wrong", wantCode: http.StatusUnauthorized, wantAbort: true},
		{name: "correct token passes", token: "secret", auth: "Bearer secret", wantCode: http.StatusOK, wantAbort: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec, hit := runPluginGuarded(t, tt.token, tt.auth)
			assert.Equal(t, tt.wantCode, rec.Code)
			assert.Equal(t, !tt.wantAbort, hit)
		})
	}
}

// TestPluginLinkContextRouteWiring проверяет, что ручка deep-link зарегистрирована:
// запрошенный путь отвечает 400 (невалидный ввод), а не 404 (маршрут не зарегистрирован).
// Guards проходятся корректными IP/токеном, но до сервиса дело не доходит —
// userId обязателен, поэтому nil-сервис не трогается.
func TestPluginLinkContextRouteWiring(t *testing.T) {
	engine := gin.New()
	h := &Handler{service: nil}
	h.registerPluginRoutes(engine.Group("/api/v1"), config.MattermostConfig{
		PluginToken:      "secret",
		AllowedServerIPs: []string{"192.0.2.0/24"},
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/plugin/tickets/abc/link-context", nil)
	req.Header.Set("Authorization", "Bearer secret")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.NotContains(t, rec.Body.String(), "404")
}

// TestPluginRoutesWiring проверяет, что fail-closed срабатывает раньше хендлера:
// плагин с пустым токеном получит 401, с запрещённым источником — 403.
func TestPluginRoutesWiring(t *testing.T) {
	tests := []struct {
		name     string
		cfg      config.MattermostConfig
		wantCode int
	}{
		{
			name:     "untrusted source is rejected (403)",
			cfg:      config.MattermostConfig{PluginToken: "secret"},
			wantCode: http.StatusForbidden,
		},
		{
			name:     "empty plugin token disables plugin (401)",
			cfg:      config.MattermostConfig{AllowedServerIPs: []string{"192.0.2.0/24"}},
			wantCode: http.StatusUnauthorized,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			engine := gin.New()
			h := &Handler{service: nil} // guard abortит раньше обращения к сервису
			h.registerPluginRoutes(engine.Group("/api/v1"), tt.cfg)

			req := httptest.NewRequest(http.MethodPost, "/api/v1/plugin/context",
				strings.NewReader(`{"channelId":"c1","userId":"u1"}`))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			engine.ServeHTTP(rec, req)

			assert.Equal(t, tt.wantCode, rec.Code)
		})
	}
}

// stubCreateMattermost реализует mattermost.Mattermost через встраивание интерфейса:
// переопределён только PluginCreateTicket, остальные методы не вызываются.
type stubCreateMattermost struct {
	mattermost.Mattermost
	result *models.PluginCreateTicketResult
}

func (s stubCreateMattermost) PluginCreateTicket(context.Context, *models.PluginCreateTicketInput) (*models.PluginCreateTicketResult, error) {
	return s.result, nil
}

// TestPluginCreateTicketReturnsDeepLink защищает от регрессии, при которой хендлер
// собирает ответ вручную через gin.H и теряет deepLink: без него webapp-плагин
// не получает site-relative ссылку на заявку внутри Mattermost.
func TestPluginCreateTicketReturnsDeepLink(t *testing.T) {
	ticketID := uuid.MustParse("b80349e7-9344-4217-8548-2860e381f2fd")
	deepLink := models.PluginRoutePrefix + "/ticket/" + ticketID.String()

	engine := gin.New()
	h := &Handler{service: stubCreateMattermost{result: &models.PluginCreateTicketResult{
		ID:       ticketID,
		Number:   31,
		Title:    "t",
		Link:     "http://192.168.4.159:9000/tasks/" + ticketID.String(),
		DeepLink: deepLink,
	}}}
	h.registerPluginRoutes(engine.Group("/api/v1"), config.MattermostConfig{
		PluginToken:      "secret",
		AllowedServerIPs: []string{"192.0.2.0/24"},
	})

	body := &bytes.Buffer{}
	mw := multipart.NewWriter(body)
	require.NoError(t, mw.WriteField("channelId", "c1"))
	require.NoError(t, mw.WriteField("userId", "u1"))
	require.NoError(t, mw.WriteField("title", "t"))
	require.NoError(t, mw.Close())

	req := httptest.NewRequest(http.MethodPost, "/api/v1/plugin/tickets", body)
	req.Header.Set("Authorization", "Bearer secret")
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	var resp struct {
		Data struct {
			Link     string `json:"link"`
			DeepLink string `json:"deepLink"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	assert.NotEmpty(t, resp.Data.Link)
	assert.Equal(t, deepLink, resp.Data.DeepLink)
}

// stubScopeMattermost захватывает scope, дошедший до сервиса, — так проверяется
// проброс botUserId из личного диалога.
type stubScopeMattermost struct {
	mattermost.Mattermost
	got models.PluginScope
}

func (s *stubScopeMattermost) PluginContext(_ context.Context, scope models.PluginScope) (*models.PluginContextResult, error) {
	s.got = scope
	return &models.PluginContextResult{Bound: false}, nil
}

func TestPluginContextPassesBotUserID(t *testing.T) {
	engine := gin.New()
	stub := &stubScopeMattermost{}
	h := &Handler{service: stub}
	h.registerPluginRoutes(engine.Group("/api/v1"), config.MattermostConfig{
		PluginToken:      "secret",
		AllowedServerIPs: []string{"192.0.2.0/24"},
	})

	req := httptest.NewRequest(http.MethodPost, "/api/v1/plugin/context",
		strings.NewReader(`{"channelId":"dm1","userId":"u1","botUserId":"bot1"}`))
	req.Header.Set("Authorization", "Bearer secret")
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, models.PluginScope{ChannelID: "dm1", MmUserID: "u1", BotUserID: "bot1"}, stub.got)
}

// stubListMattermost захватывает query списка заявок плагина.
type stubListMattermost struct {
	mattermost.Mattermost
	got *models.PluginTicketListQuery
}

func (s *stubListMattermost) PluginListMine(_ context.Context, query *models.PluginTicketListQuery) (*models.PluginTicketListResult, error) {
	s.got = query
	return &models.PluginTicketListResult{Items: []models.PluginTicketShort{}, Total: 0}, nil
}

func TestPluginListMineParsesArchiveQuery(t *testing.T) {
	engine := gin.New()
	stub := &stubListMattermost{}
	h := &Handler{service: stub}
	h.registerPluginRoutes(engine.Group("/api/v1"), config.MattermostConfig{
		PluginToken:      "secret",
		AllowedServerIPs: []string{"192.0.2.0/24"},
	})

	req := httptest.NewRequest(http.MethodGet,
		"/api/v1/plugin/tickets?channelId=ch1&userId=mm1&archived=1&limit=500&offset=25&search=%2042%20&closedAtFrom=2026-10-01&closedAtTo=2026-10-20", nil)
	req.Header.Set("Authorization", "Bearer secret")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.NotNil(t, stub.got)
	assert.Equal(t, models.PluginScope{ChannelID: "ch1", MmUserID: "mm1"}, stub.got.PluginScope)
	assert.True(t, stub.got.Archived)
	assert.Equal(t, 500, stub.got.Limit)
	assert.Equal(t, 25, stub.got.Offset)
	assert.Equal(t, "42", stub.got.Search)
	require.NotNil(t, stub.got.ClosedAtFrom)
	require.NotNil(t, stub.got.ClosedAtTo)
	assert.Equal(t, 1, stub.got.ClosedAtFrom.Day())
	assert.Equal(t, 21, stub.got.ClosedAtTo.Day(), "closedAtTo сдвигается на начало следующего дня")
}

func TestPluginBoolQuery(t *testing.T) {
	tests := map[string]bool{
		"1": true, "true": true, "yes": true, "TRUE": true,
		"0": false, "false": false, "": false, "no": false,
	}
	for raw, want := range tests {
		assert.Equal(t, want, pluginBoolQuery(raw), "raw=%q", raw)
	}
}

// stubCaptureCreate захватывает input, дошедший до сервиса.
type stubCaptureCreate struct {
	mattermost.Mattermost
	got *models.PluginCreateTicketInput
}

func (s *stubCaptureCreate) PluginCreateTicket(_ context.Context, in *models.PluginCreateTicketInput) (*models.PluginCreateTicketResult, error) {
	s.got = in
	return &models.PluginCreateTicketResult{ID: uuid.New(), Title: in.Title}, nil
}

// TestPluginCreateTicketParsesExtendedFields проверяет, что хендлер разбирает
// поля доп. секций менеджера/исполнителя и кладёт их в input: priority enum,
// uuid-поля (включая подкатегорию) и дату срока.
func TestPluginCreateTicketParsesExtendedFields(t *testing.T) {
	ownerID := uuid.New()
	groupID := uuid.New()
	modifierID := uuid.New()
	notifierID1 := uuid.New()
	notifierID2 := uuid.New()
	engine := gin.New()
	stub := &stubCaptureCreate{}
	h := &Handler{service: stub}
	h.registerPluginRoutes(engine.Group("/api/v1"), config.MattermostConfig{
		PluginToken:      "secret",
		AllowedServerIPs: []string{"192.0.2.0/24"},
	})

	body := &bytes.Buffer{}
	mw := multipart.NewWriter(body)
	require.NoError(t, mw.WriteField("channelId", "c1"))
	require.NoError(t, mw.WriteField("userId", "u1"))
	require.NoError(t, mw.WriteField("title", "t"))
	require.NoError(t, mw.WriteField("priority", "urgent"))
	require.NoError(t, mw.WriteField("categoryModifierId", modifierID.String()))
	require.NoError(t, mw.WriteField("groupId", groupID.String()))
	require.NoError(t, mw.WriteField("ownerId", ownerID.String()))
	require.NoError(t, mw.WriteField("dueDate", "2026-11-05T14:30"))
	require.NoError(t, mw.WriteField("ownerMuted", "true"))
	require.NoError(t, mw.WriteField("notifierIds", notifierID1.String()))
	require.NoError(t, mw.WriteField("notifierIds", notifierID2.String()))
	require.NoError(t, mw.Close())

	req := httptest.NewRequest(http.MethodPost, "/api/v1/plugin/tickets", body)
	req.Header.Set("Authorization", "Bearer secret")
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.NotNil(t, stub.got)
	assert.Equal(t, "urgent", stub.got.Priority)
	assert.Equal(t, modifierID, stub.got.CategoryModifierID)
	assert.Equal(t, groupID, stub.got.GroupID)
	assert.Equal(t, ownerID, stub.got.OwnerID)
	require.NotNil(t, stub.got.DueDate)
	assert.Equal(t, "2026-11-05T14:30", stub.got.DueDate.Format("2006-01-02T15:04"))
	assert.True(t, stub.got.OwnerMuted)
	require.Len(t, stub.got.NotifierIDs, 2)
	assert.Equal(t, []uuid.UUID{notifierID1, notifierID2}, stub.got.NotifierIDs)
}

func TestPluginCreateTicketRejectsBadPriority(t *testing.T) {
	engine := gin.New()
	h := &Handler{service: nil}
	h.registerPluginRoutes(engine.Group("/api/v1"), config.MattermostConfig{
		PluginToken:      "secret",
		AllowedServerIPs: []string{"192.0.2.0/24"},
	})

	body := &bytes.Buffer{}
	mw := multipart.NewWriter(body)
	require.NoError(t, mw.WriteField("channelId", "c1"))
	require.NoError(t, mw.WriteField("userId", "u1"))
	require.NoError(t, mw.WriteField("title", "t"))
	require.NoError(t, mw.WriteField("priority", "top-priority"))
	require.NoError(t, mw.Close())

	req := httptest.NewRequest(http.MethodPost, "/api/v1/plugin/tickets", body)
	req.Header.Set("Authorization", "Bearer secret")
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
}

// stubDMMattermost отдаёт фиксированный личный диалог и захватывает userId.
type stubDMMattermost struct {
	mattermost.Mattermost
	gotUserID string
}

func (s *stubDMMattermost) PluginDM(_ context.Context, mmUserID string) (*models.PluginDMResult, error) {
	s.gotUserID = mmUserID
	return &models.PluginDMResult{ChannelID: "dm1", BotUserID: "bot1"}, nil
}

func TestPluginDMPassesUserID(t *testing.T) {
	engine := gin.New()
	stub := &stubDMMattermost{}
	h := &Handler{service: stub}
	h.registerPluginRoutes(engine.Group("/api/v1"), config.MattermostConfig{
		PluginToken:      "secret",
		AllowedServerIPs: []string{"192.0.2.0/24"},
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/plugin/dm?userId=mm1", nil)
	req.Header.Set("Authorization", "Bearer secret")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, "mm1", stub.gotUserID)

	var resp struct {
		Data struct {
			ChannelID string `json:"channelId"`
			BotUserID string `json:"botUserId"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	assert.Equal(t, "dm1", resp.Data.ChannelID)
	assert.Equal(t, "bot1", resp.Data.BotUserID)
}

func TestPluginDMMissingUserID(t *testing.T) {
	engine := gin.New()
	h := &Handler{service: nil}
	h.registerPluginRoutes(engine.Group("/api/v1"), config.MattermostConfig{
		PluginToken:      "secret",
		AllowedServerIPs: []string{"192.0.2.0/24"},
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/plugin/dm", nil)
	req.Header.Set("Authorization", "Bearer secret")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
}

// stubPreviewMattermost захватывает scope и DTO предпросмотра: хендлер обязан
// взять реалм из scope, а текст заявки — из тела, не подменяя одно другим.
type stubPreviewMattermost struct {
	mattermost.Mattermost
	gotScope models.PluginScope
	gotDTO   *models.ModifierPreviewDTO
	result   *models.CategoryModifierShort
}

func (s *stubPreviewMattermost) PluginPreviewModifier(_ context.Context, scope models.PluginScope, dto *models.ModifierPreviewDTO) (*models.CategoryModifierShort, error) {
	s.gotScope = scope
	s.gotDTO = dto
	return s.result, nil
}

func TestPluginModifierPreviewReturnsData(t *testing.T) {
	categoryID, modifierID := uuid.New(), uuid.New()
	engine := gin.New()
	stub := &stubPreviewMattermost{result: &models.CategoryModifierShort{ID: modifierID, Name: "Ошибки"}}
	h := &Handler{service: stub}
	h.registerPluginRoutes(engine.Group("/api/v1"), config.MattermostConfig{
		PluginToken:      "secret",
		AllowedServerIPs: []string{"192.0.2.0/24"},
	})

	body, err := json.Marshal(&models.ModifierPreviewDTO{
		CategoryID: categoryID, Title: "лагает", Description: "Приложение лагает",
	})
	require.NoError(t, err)
	req := httptest.NewRequest(http.MethodPost,
		"/api/v1/plugin/modifier/preview?channelId=ch1&userId=u1&botUserId=bot1", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer secret")
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var resp struct {
		Data struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	assert.Equal(t, modifierID.String(), resp.Data.ID)
	assert.Equal(t, "Ошибки", resp.Data.Name)
	assert.Equal(t, models.PluginScope{ChannelID: "ch1", MmUserID: "u1", BotUserID: "bot1"}, stub.gotScope)
	require.NotNil(t, stub.gotDTO)
	assert.Equal(t, categoryID, stub.gotDTO.CategoryID)
	assert.Equal(t, "лагает", stub.gotDTO.Title)
	assert.Equal(t, "Приложение лагает", stub.gotDTO.Description)
	assert.Equal(t, uuid.Nil, stub.gotDTO.RealmID, "реалм определяет сервис по scope")
}
