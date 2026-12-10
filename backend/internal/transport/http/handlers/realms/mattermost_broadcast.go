package realms

import (
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/models/response"
	"github.com/Alexander272/IssueTrack/backend/internal/services/mattermost"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/http/utils"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// getMattermostRecipients возвращает пользователей области, которым можно
// отправить произвольное сообщение от бота. Список берётся по id из пути, а не
// по realm-заголовку: настройки области открываются и для неактивной области.
func (h *Handler) getMattermostRecipients(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.SendError(c, fmt.Errorf("%w: %v", models.ErrInvalidInput, err))
		return
	}

	actor := utils.GetActor(c)
	if actor == nil {
		return
	}

	data, err := h.mattermost.ListMessageRecipients(c, id, actor)
	if err != nil {
		response.SendError(c, err)
		return
	}
	// nil-слайс маршалится как null, а фронт ждёт массив даже на пустом списке.
	if data == nil {
		data = []*models.BroadcastRecipient{}
	}
	response.SendData(c, data, len(data))
}

// sendMattermostMessage принимает произвольное сообщение и вложения администратора
// области и запускает фоновую рассылку от бота в личные диалоги. Ответ — задача,
// состояние которой клиент опрашивает через getMattermostMessage.
func (h *Handler) sendMattermostMessage(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.SendError(c, fmt.Errorf("%w: %v", models.ErrInvalidInput, err))
		return
	}

	actor := utils.GetActor(c)
	if actor == nil {
		return
	}

	// Права проверяем до разбора тела: иначе любой вошедший пользователь мог бы
	// загрузить десятки мегабайт в память и получить отказ уже после чтения.
	if err := h.mattermost.CheckBroadcastAccess(c, id, actor); err != nil {
		response.SendError(c, err)
		return
	}

	// Ограничиваем тело до разбора multipart: иначе файл сверх лимита успел бы
	// лечь в память/на диск. Запас — на служебные поля формы.
	if h.maxSize > 0 {
		limit := h.maxSize*int64(mattermost.BroadcastMaxFiles) + (1 << 20)
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
	}
	if err := c.Request.ParseMultipartForm(32 << 20); err != nil {
		response.SendError(c, fmt.Errorf("%w: не удалось прочитать форму: %v", models.ErrInvalidInput, err))
		return
	}
	if c.Request.MultipartForm != nil {
		defer c.Request.MultipartForm.RemoveAll()
	}

	recipients, err := parseRecipientIDs(c.PostFormArray("recipients"))
	if err != nil {
		response.SendError(c, err)
		return
	}

	files, err := h.readBroadcastFiles(c)
	if err != nil {
		response.SendError(c, err)
		return
	}

	job, err := h.mattermost.BroadcastMessage(c, &models.BroadcastMessageDTO{
		RealmID:    id,
		Actor:      actor,
		Text:       c.PostForm("text"),
		All:        c.PostForm("all") == "true",
		Recipients: recipients,
		Files:      files,
	})
	if err != nil {
		response.SendError(c, err)
		return
	}
	response.SendData(c, job)
}

// getMattermostMessage отдаёт состояние фоновой рассылки. Запустивший её
// администратор опрашивает задачу, пока статус не станет done.
func (h *Handler) getMattermostMessage(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.SendError(c, fmt.Errorf("%w: %v", models.ErrInvalidInput, err))
		return
	}

	actor := utils.GetActor(c)
	if actor == nil {
		return
	}

	job, err := h.mattermost.GetBroadcastJob(c, id, c.Param("jobId"), actor)
	if err != nil {
		response.SendError(c, err)
		return
	}
	response.SendData(c, job)
}

func parseRecipientIDs(values []string) ([]uuid.UUID, error) {
	ids := make([]uuid.UUID, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		id, err := uuid.Parse(value)
		if err != nil {
			return nil, fmt.Errorf("%w: некорректный получатель %q", models.ErrInvalidInput, value)
		}
		ids = append(ids, id)
	}
	return ids, nil
}

// readBroadcastFiles читает вложения в память: файлы не сохраняются на диск, а
// сразу уходят в Mattermost. Размер каждого сверяется с UPLOAD_MAX_SIZE.
func (h *Handler) readBroadcastFiles(c *gin.Context) ([]models.BroadcastMessageFile, error) {
	if c.Request.MultipartForm == nil {
		return nil, nil
	}

	headers := c.Request.MultipartForm.File["files"]
	if len(headers) == 0 {
		return nil, nil
	}
	if len(headers) > mattermost.BroadcastMaxFiles {
		return nil, fmt.Errorf("%w: не больше %d вложений", models.ErrInvalidInput, mattermost.BroadcastMaxFiles)
	}

	files := make([]models.BroadcastMessageFile, 0, len(headers))
	for _, header := range headers {
		file, err := header.Open()
		if err != nil {
			return nil, fmt.Errorf("%w: не удалось открыть вложение: %v", models.ErrInvalidInput, err)
		}

		var data []byte
		if h.maxSize > 0 {
			data, err = io.ReadAll(io.LimitReader(file, h.maxSize+1))
		} else {
			data, err = io.ReadAll(file)
		}
		_ = file.Close()
		if err != nil {
			return nil, fmt.Errorf("%w: не удалось прочитать вложение: %v", models.ErrInvalidInput, err)
		}
		if h.maxSize > 0 && int64(len(data)) > h.maxSize {
			return nil, models.ErrFileTooLarge
		}

		files = append(files, models.BroadcastMessageFile{Name: header.Filename, Data: data})
	}
	return files, nil
}
