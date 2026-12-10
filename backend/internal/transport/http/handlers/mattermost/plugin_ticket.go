package mattermost

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/models/response"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func (h *Handler) handlePluginGetTicket(c *gin.Context) {
	scope := pluginScope(c)
	if scope.ChannelID == "" || scope.MmUserID == "" {
		response.SendError(c, models.ErrInvalidInput)
		return
	}
	ticketID := c.Param("id")
	if ticketID == "" {
		response.SendError(c, models.ErrInvalidInput)
		return
	}

	detail, err := h.service.PluginGetTicket(c, scope, ticketID)
	if err != nil {
		response.SendError(c, err)
		return
	}

	response.SendData(c, detail)
}

// handlePluginGetTicketLinkContext отдаёт заявку для страницы, открытой по
// deep-link ссылке /plug/issuetrack/ticket/<uuid>. В отличие от
// handlePluginGetTicket канал не принимается: после перехода на маршрут плагина
// текущего канала в клиенте нет, поэтому реалм определяется по самой заявке,
// а нужный для остальных запросов channelId возвращается в ответе.
func (h *Handler) handlePluginGetTicketLinkContext(c *gin.Context) {
	userID := c.Query("userId")
	ticketID := c.Param("id")
	if userID == "" || ticketID == "" {
		response.SendError(c, models.ErrInvalidInput)
		return
	}

	linkContext, err := h.service.PluginGetTicketLinkContext(c, userID, ticketID)
	if err != nil {
		response.SendError(c, err)
		return
	}

	response.SendData(c, linkContext)
}

// handlePluginCreateTicket создаёт заявку из multipart-формы плагина MM
// (поля + files[]). Возвращает id, номер, заголовок и ссылку.
func (h *Handler) handlePluginCreateTicket(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxPluginBodyBytes)

	if err := c.Request.ParseMultipartForm(32 << 20); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			response.SendError(c, models.ErrFileTooLarge)
			return
		}
		response.SendError(c, models.ErrInvalidInput)
		return
	}

	input := &models.PluginCreateTicketInput{
		PluginScope: models.PluginScope{
			ChannelID: c.Request.FormValue("channelId"),
			MmUserID:  c.Request.FormValue("userId"),
			BotUserID: c.Request.FormValue("botUserId"),
		},
		Title:       strings.TrimSpace(c.Request.FormValue("title")),
		Description: strings.TrimSpace(c.Request.FormValue("description")),
	}

	if input.ChannelID == "" || input.MmUserID == "" {
		response.SendError(c, models.ErrInvalidInput)
		return
	}
	if input.Title == "" {
		response.SendError(c, models.ErrInvalidInput)
		return
	}

	if raw := c.Request.FormValue("categoryId"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			response.SendError(c, models.ErrInvalidInput)
			return
		}
		input.CategoryID = id
	}
	if raw := c.Request.FormValue("siteId"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			response.SendError(c, models.ErrInvalidInput)
			return
		}
		input.SiteID = id
	}

	// Поля доп. секций формы (менеджер/исполнитель). Ролевые ограничения
	// применяет TicketService.Create, здесь — только валидация формата.
	if input.Priority = strings.TrimSpace(c.Request.FormValue("priority")); input.Priority != "" {
		if !isValidPriority(input.Priority) {
			response.SendError(c, models.ErrInvalidInput)
			return
		}
	}
	for _, f := range []struct {
		field string
		set   func(uuid.UUID)
	}{
		{field: "categoryModifierId", set: func(id uuid.UUID) { input.CategoryModifierID = id }},
		{field: "groupId", set: func(id uuid.UUID) { input.GroupID = id }},
		{field: "assigneeId", set: func(id uuid.UUID) { input.AssigneeID = id }},
		{field: "ownerId", set: func(id uuid.UUID) { input.OwnerID = id }},
	} {
		if raw := c.Request.FormValue(f.field); raw != "" {
			id, err := uuid.Parse(raw)
			if err != nil {
				response.SendError(c, models.ErrInvalidInput)
				return
			}
			f.set(id)
		}
	}

	if raw := strings.TrimSpace(c.Request.FormValue("dueDate")); raw != "" {
		dueDate, err := parsePluginDueDate(raw)
		if err != nil {
			response.SendError(c, models.ErrInvalidInput)
			return
		}
		input.DueDate = dueDate
	}

	// Наблюдатели передаются повторяющимся полем notifierIds (как files[]).
	// Пустое значение не считается ошибкой — это «никого не выбрали».
	for _, raw := range c.PostFormArray("notifierIds") {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		id, err := uuid.Parse(raw)
		if err != nil {
			response.SendError(c, models.ErrInvalidInput)
			return
		}
		input.NotifierIDs = append(input.NotifierIDs, id)
	}

	switch strings.ToLower(strings.TrimSpace(c.Request.FormValue("ownerMuted"))) {
	case "1", "true", "yes", "on":
		input.OwnerMuted = true
	}

	files := c.Request.MultipartForm.File["files"]
	if len(files) > maxPluginFiles {
		response.SendError(c, models.ErrInvalidInput)
		return
	}
	for _, fh := range files {
		file, err := fh.Open()
		if err != nil {
			response.SendError(c, models.ErrInvalidInput)
			return
		}
		data, err := io.ReadAll(file)
		file.Close()
		if err != nil {
			response.SendError(c, models.ErrInvalidInput)
			return
		}
		input.Files = append(input.Files, models.PluginFile{
			FileName: fh.Filename,
			FileSize: int64(len(data)),
			MimeType: fh.Header.Get("Content-Type"),
			Content:  bytes.NewReader(data),
		})
	}

	dto, err := h.service.PluginCreateTicket(c, input)
	if err != nil {
		response.SendError(c, err)
		return
	}

	response.SendData(c, dto)
}
