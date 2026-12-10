package realms

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Alexander272/IssueTrack/backend/internal/constants"
	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/services/mattermost"
	"github.com/gin-gonic/gin"
	"github.com/goccy/go-json"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// stubBroadcastMattermost реализует mattermost.Mattermost через встраивание
// интерфейса: проверяются только методы рассылки.
type stubBroadcastMattermost struct {
	mattermost.Mattermost

	recipients []*models.BroadcastRecipient
	job        *models.BroadcastJob
	err        error

	called     bool
	gotDTO     *models.BroadcastMessageDTO
	gotJobID   string
	gotRealmID uuid.UUID
}

func (s *stubBroadcastMattermost) CheckBroadcastAccess(_ context.Context, _ uuid.UUID, _ *models.Actor) error {
	return s.err
}

func (s *stubBroadcastMattermost) ListMessageRecipients(_ context.Context, _ uuid.UUID, _ *models.Actor) ([]*models.BroadcastRecipient, error) {
	return s.recipients, s.err
}

func (s *stubBroadcastMattermost) BroadcastMessage(_ context.Context, dto *models.BroadcastMessageDTO) (*models.BroadcastJob, error) {
	s.called = true
	s.gotDTO = dto
	return s.job, s.err
}

func (s *stubBroadcastMattermost) GetBroadcastJob(_ context.Context, realmID uuid.UUID, jobID string, _ *models.Actor) (*models.BroadcastJob, error) {
	s.gotRealmID = realmID
	s.gotJobID = jobID
	return s.job, s.err
}

func broadcastHandler(t *testing.T, stub *stubBroadcastMattermost, user models.User, maxSize int64) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)

	h := NewHandler(Deps{Mattermost: stub, MaxSize: maxSize})
	engine := gin.New()
	engine.Use(func(c *gin.Context) {
		if user.ID != uuid.Nil {
			c.Set(constants.CtxUser, user)
		}
	})
	engine.POST("/realms/:id/mattermost/message", h.sendMattermostMessage)
	engine.GET("/realms/:id/mattermost/message/:jobId", h.getMattermostMessage)
	engine.GET("/realms/:id/mattermost/recipients", h.getMattermostRecipients)
	return engine
}

// messageBody собирает multipart-тело запроса рассылки.
func messageBody(t *testing.T, fields map[string][]string, files map[string]string) (*bytes.Buffer, string) {
	t.Helper()

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	for key, values := range fields {
		for _, value := range values {
			require.NoError(t, writer.WriteField(key, value))
		}
	}
	for name, content := range files {
		part, err := writer.CreateFormFile("files", name)
		require.NoError(t, err)
		_, err = part.Write([]byte(content))
		require.NoError(t, err)
	}
	require.NoError(t, writer.Close())
	return body, writer.FormDataContentType()
}

func sendMessage(t *testing.T, engine *gin.Engine, realmID string, body *bytes.Buffer, contentType string) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(http.MethodPost, "/realms/"+realmID+"/mattermost/message", body)
	req.Header.Set("Content-Type", contentType)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	return rec
}

func TestSendMattermostMessage_PassesFormToService(t *testing.T) {
	realmID, actorID := uuid.New(), uuid.New()
	recipient := uuid.New()

	stub := &stubBroadcastMattermost{job: &models.BroadcastJob{
		ID: "job-1", Status: models.BroadcastJobRunning, Total: 2, Failures: []models.BroadcastMessageFailure{},
	}}
	engine := broadcastHandler(t, stub, models.User{ID: actorID, Name: "admin"}, 0)

	body, contentType := messageBody(t,
		map[string][]string{"text": {"Привет"}, "all": {"false"}, "recipients": {recipient.String()}},
		map[string]string{"file.txt": "hello"},
	)
	rec := sendMessage(t, engine, realmID.String(), body, contentType)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.True(t, stub.called)

	require.NotNil(t, stub.gotDTO)
	assert.Equal(t, realmID, stub.gotDTO.RealmID)
	require.NotNil(t, stub.gotDTO.Actor)
	assert.Equal(t, actorID, stub.gotDTO.Actor.ID)
	assert.Equal(t, "Привет", stub.gotDTO.Text)
	assert.False(t, stub.gotDTO.All)
	assert.Equal(t, []uuid.UUID{recipient}, stub.gotDTO.Recipients)
	require.Len(t, stub.gotDTO.Files, 1)
	assert.Equal(t, "file.txt", stub.gotDTO.Files[0].Name)
	assert.Equal(t, "hello", string(stub.gotDTO.Files[0].Data))

	var resp struct {
		Data models.BroadcastJob `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	assert.Equal(t, "job-1", resp.Data.ID)
	assert.Equal(t, models.BroadcastJobRunning, resp.Data.Status)
	assert.NotNil(t, resp.Data.Failures, "пустой список неудач — массив, а не null")
}

func TestSendMattermostMessage_All(t *testing.T) {
	stub := &stubBroadcastMattermost{job: &models.BroadcastJob{
		ID: "job-2", Status: models.BroadcastJobRunning, Total: 1, Failures: []models.BroadcastMessageFailure{},
	}}
	engine := broadcastHandler(t, stub, models.User{ID: uuid.New()}, 0)

	body, contentType := messageBody(t, map[string][]string{"text": {"Всем"}, "all": {"true"}}, nil)
	rec := sendMessage(t, engine, uuid.New().String(), body, contentType)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.True(t, stub.gotDTO.All)
	assert.Empty(t, stub.gotDTO.Recipients)
}

func TestGetMattermostMessage_ReturnsJob(t *testing.T) {
	realmID, jobID := uuid.New(), "job-42"
	stub := &stubBroadcastMattermost{job: &models.BroadcastJob{
		ID: jobID, Status: models.BroadcastJobDone, Total: 2, Processed: 2, Sent: 1, Failed: 1,
		Failures: []models.BroadcastMessageFailure{{UserID: uuid.New(), Name: "Петров", Reason: "нет учётной записи"}},
	}}
	engine := broadcastHandler(t, stub, models.User{ID: uuid.New()}, 0)

	req := httptest.NewRequest(http.MethodGet, "/realms/"+realmID.String()+"/mattermost/message/"+jobID, nil)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, realmID, stub.gotRealmID)
	assert.Equal(t, jobID, stub.gotJobID)

	var resp struct {
		Data models.BroadcastJob `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	assert.Equal(t, models.BroadcastJobDone, resp.Data.Status)
	assert.Equal(t, 1, resp.Data.Failed)
}

func TestGetMattermostMessage_RejectsBadRealmID(t *testing.T) {
	stub := &stubBroadcastMattermost{}
	engine := broadcastHandler(t, stub, models.User{ID: uuid.New()}, 0)

	req := httptest.NewRequest(http.MethodGet, "/realms/not-a-uuid/mattermost/message/job-1", nil)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	require.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Contains(t, rec.Body.String(), "BR001")
}

func TestSendMattermostMessage_RejectsBadRealmID(t *testing.T) {
	stub := &stubBroadcastMattermost{}
	engine := broadcastHandler(t, stub, models.User{ID: uuid.New()}, 0)

	body, contentType := messageBody(t, map[string][]string{"text": {"hi"}, "all": {"true"}}, nil)
	rec := sendMessage(t, engine, "not-a-uuid", body, contentType)

	require.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Contains(t, rec.Body.String(), "BR001")
	assert.False(t, stub.called)
}

func TestSendMattermostMessage_RejectsBadRecipient(t *testing.T) {
	stub := &stubBroadcastMattermost{}
	engine := broadcastHandler(t, stub, models.User{ID: uuid.New()}, 0)

	body, contentType := messageBody(t,
		map[string][]string{"text": {"hi"}, "recipients": {"broken"}}, nil,
	)
	rec := sendMessage(t, engine, uuid.New().String(), body, contentType)

	require.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Contains(t, rec.Body.String(), "BR001")
	assert.False(t, stub.called, "некорректный получатель не доходит до сервиса")
}

func TestSendMattermostMessage_TooManyFiles(t *testing.T) {
	stub := &stubBroadcastMattermost{}
	engine := broadcastHandler(t, stub, models.User{ID: uuid.New()}, 0)

	files := map[string]string{}
	for i := 0; i < mattermost.BroadcastMaxFiles+1; i++ {
		files[string(rune('a'+i))+".txt"] = "x"
	}
	body, contentType := messageBody(t, map[string][]string{"text": {"hi"}, "all": {"true"}}, files)
	rec := sendMessage(t, engine, uuid.New().String(), body, contentType)

	require.Equal(t, http.StatusBadRequest, rec.Code)
	assert.False(t, stub.called)
}

func TestSendMattermostMessage_FileTooLarge(t *testing.T) {
	stub := &stubBroadcastMattermost{}
	engine := broadcastHandler(t, stub, models.User{ID: uuid.New()}, 4)

	body, contentType := messageBody(t,
		map[string][]string{"text": {"hi"}, "all": {"true"}},
		map[string]string{"big.txt": "0123456789"},
	)
	rec := sendMessage(t, engine, uuid.New().String(), body, contentType)

	require.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Contains(t, rec.Body.String(), "UP001", "слишком большое вложение — доменная ошибка")
	assert.False(t, stub.called)
}

func TestSendMattermostMessage_PropagatesPermissionError(t *testing.T) {
	stub := &stubBroadcastMattermost{err: models.ErrPermissionDenied}
	engine := broadcastHandler(t, stub, models.User{ID: uuid.New()}, 0)

	body, contentType := messageBody(t, map[string][]string{"text": {"hi"}, "all": {"true"}}, nil)
	rec := sendMessage(t, engine, uuid.New().String(), body, contentType)

	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Contains(t, rec.Body.String(), "AU002")
}

func TestSendMattermostMessage_RequiresActor(t *testing.T) {
	stub := &stubBroadcastMattermost{}
	engine := broadcastHandler(t, stub, models.User{}, 0)

	body, contentType := messageBody(t, map[string][]string{"text": {"hi"}, "all": {"true"}}, nil)
	rec := sendMessage(t, engine, uuid.New().String(), body, contentType)

	assert.NotEqual(t, http.StatusOK, rec.Code)
	assert.False(t, stub.called, "без пользователя в контексте рассылка не запускается")
}

func TestGetMattermostRecipients_ReturnsList(t *testing.T) {
	realmID := uuid.New()
	stub := &stubBroadcastMattermost{recipients: []*models.BroadcastRecipient{
		{ID: uuid.New(), Name: "Иванов Иван", Username: "ivanov"},
	}}
	engine := broadcastHandler(t, stub, models.User{ID: uuid.New()}, 0)

	req := httptest.NewRequest(http.MethodGet, "/realms/"+realmID.String()+"/mattermost/recipients", nil)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	var resp struct {
		Data  []models.BroadcastRecipient `json:"data"`
		Total int                         `json:"total"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	require.Len(t, resp.Data, 1)
	assert.Equal(t, "ivanov", resp.Data[0].Username)
	assert.Equal(t, 1, resp.Total)
}

func TestGetMattermostRecipients_EmptyIsArray(t *testing.T) {
	stub := &stubBroadcastMattermost{}
	engine := broadcastHandler(t, stub, models.User{ID: uuid.New()}, 0)

	req := httptest.NewRequest(http.MethodGet, "/realms/"+uuid.New().String()+"/mattermost/recipients", nil)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), `"data":[]`, "пустой список — массив, а не null")
}
