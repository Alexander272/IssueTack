package comments

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Alexander272/IssueTrack/backend/internal/constants"
	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/Alexander272/IssueTrack/backend/internal/services/tickets"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeCommentService перехватывает только Create: остальной интерфейс
// встраивается, чтобы тест не зависел от его эволюции.
type fakeCommentService struct {
	tickets.Comments

	dto    *models.CreateCommentDTO
	called bool
}

func (f *fakeCommentService) Create(_ context.Context, _ repository.Tx, dto *models.CreateCommentDTO) (*models.Comment, error) {
	f.called = true
	f.dto = dto
	return &models.Comment{ID: uuid.New()}, nil
}

func commentRouter(service *fakeCommentService, maxSize int64) *gin.Engine {
	gin.SetMode(gin.TestMode)
	h := NewHandler(service, maxSize)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set(constants.CtxUser, models.User{ID: uuid.MustParse("d4e5f6a7-2222-4333-8444-555566667777")})
		c.Next()
	})
	router.POST("/tickets/:id/comments", h.create)
	return router
}

func commentMultipartRequest(t *testing.T, ticketID uuid.UUID, files []string) *http.Request {
	t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	require.NoError(t, w.WriteField("text", "комментарий"))
	for i, content := range files {
		part, err := w.CreateFormFile("files", strings.Repeat("f", i+1)+".txt")
		require.NoError(t, err)
		_, err = part.Write([]byte(content))
		require.NoError(t, err)
	}
	require.NoError(t, w.Close())

	req := httptest.NewRequest(http.MethodPost, "/tickets/"+ticketID.String()+"/comments", &body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("realm", "c3d4e5f6-1111-4222-8333-444455556666")
	return req
}

// Тело сверх maxSize × кап файлов (+запас) режется MaxBytesReader до разбора:
// сервис не вызывается, тело не уходит во временные файлы без лимита.
func TestCommentCreate_OversizedBodyRejected(t *testing.T) {
	service := &fakeCommentService{}
	// Один файл > 1 МБ запаса: лимит тела = 1024×10 + 1 МБ.
	oversized := strings.Repeat("x", (1<<20)+64*1024)
	req := commentMultipartRequest(t, uuid.New(), []string{oversized})

	w := httptest.NewRecorder()
	commentRouter(service, 1024).ServeHTTP(w, req)

	require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
	assert.False(t, service.called, "сервис не должен вызываться при превышении лимита тела")
}

// Число файлов сверх капа отклоняется до сервиса, даже если каждый файл мал.
func TestCommentCreate_TooManyFilesRejected(t *testing.T) {
	service := &fakeCommentService{}
	files := make([]string, maxCommentFiles+1)
	for i := range files {
		files[i] = "x"
	}
	req := commentMultipartRequest(t, uuid.New(), files)

	w := httptest.NewRecorder()
	commentRouter(service, 10<<20).ServeHTTP(w, req)

	require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
	assert.False(t, service.called)
}

// Обычный комментарий с файлами проходит: текст и файлы доходят до сервиса.
func TestCommentCreate_WithFilesSucceeds(t *testing.T) {
	service := &fakeCommentService{}
	req := commentMultipartRequest(t, uuid.New(), []string{"one", "two"})

	w := httptest.NewRecorder()
	commentRouter(service, 10<<20).ServeHTTP(w, req)

	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	require.True(t, service.called)
	assert.Equal(t, "комментарий", service.dto.Text)
	assert.Len(t, service.dto.Files, 2)
}
