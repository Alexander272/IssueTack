package mattermost

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/config"
	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/models/response"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/http/utils"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/middleware"
	"github.com/gin-gonic/gin"
)

// registerPluginRoutes монтирует /plugin/* под guard-ом источника и Bearer-токеном.
func (h *Handler) registerPluginRoutes(r *gin.RouterGroup, cfg config.MattermostConfig) {
	plugin := r.Group("/plugin")
	plugin.Use(middleware.SourceGuard(cfg))
	plugin.Use(middleware.PluginTokenGuard(cfg.PluginToken))
	{
		plugin.POST("/context", h.handlePluginContext)
		plugin.POST("/greeting", h.handlePluginGreeting)
		plugin.GET("/dm", h.handlePluginDM)
		plugin.POST("/modifier/preview", h.handlePluginModifierPreview)
		plugin.GET("/tickets", h.handlePluginListMine)
		plugin.POST("/tickets", h.handlePluginCreateTicket)
		plugin.GET("/tickets/:id", h.handlePluginGetTicket)
		plugin.GET("/tickets/:id/link-context", h.handlePluginGetTicketLinkContext)
		plugin.POST("/tickets/:id/status", h.handlePluginChangeStatus)
		plugin.GET("/tickets/:id/comments", h.handlePluginGetComments)
		plugin.POST("/tickets/:id/comments", h.handlePluginCreateComment)
		plugin.GET("/attachments/:id", h.handlePluginAttachmentContent)
	}
}

// pluginContextRequest — запрос /plugin/context.
type pluginContextRequest struct {
	ChannelID string `json:"channelId" binding:"required"`
	UserID    string `json:"userId" binding:"required"`
	BotUserID string `json:"botUserId"`
}

// pluginScope собирает контекст запроса плагина из query. botUserId приходит
// только для личного диалога с ботом реалма: такие каналы не привязаны к реалму,
// и он определяется по собеседнику. Значение проверяется сервисом по составу
// участников канала.
func pluginScope(c *gin.Context) models.PluginScope {
	return models.PluginScope{
		ChannelID: c.Query("channelId"),
		MmUserID:  c.Query("userId"),
		BotUserID: c.Query("botUserId"),
	}
}

// isValidPriority проверяет значение поля приоритета из формы плагина.
func isValidPriority(v string) bool {
	switch models.Priority(v) {
	case models.PriorityLow, models.PriorityMedium, models.PriorityHigh, models.PriorityUrgent:
		return true
	}
	return false
}

// parsePluginDueDate разбирает срок из формы плагина: нативный datetime-local
// ("2006-01-02T15:04", локальное время) либо RFC3339 (ISO-строка веб-формы).
func parsePluginDueDate(raw string) (*time.Time, error) {
	for _, layout := range []string{"2006-01-02T15:04", time.RFC3339} {
		if t, err := time.Parse(layout, raw); err == nil {
			return &t, nil
		}
	}
	return nil, fmt.Errorf("invalid dueDate format")
}

// handlePluginContext возвращает контекст канала (реалм, справочники,
// пользователь). Используется webapp-плагином для решения, показывать ли иконку,
// и для наполнения формы создания заявки.
func (h *Handler) handlePluginContext(c *gin.Context) {
	var req pluginContextRequest
	if err := utils.BindJSON(c, &req); err != nil {
		response.SendError(c, err)
		return
	}

	ctx, err := h.service.PluginContext(c, models.PluginScope{
		ChannelID: req.ChannelID,
		MmUserID:  req.UserID,
		BotUserID: req.BotUserID,
	})
	if err != nil {
		response.SendError(c, err)
		return
	}

	response.SendData(c, ctx)
}

// handlePluginGreeting отправляет приветствие пользователю, открывшему личный
// диалог с ботом реалма. Вызывается webapp-плагином при монтировании иконки в
// шапке DM. Идемпотентно: повторные вызовы ничего не шлют.
func (h *Handler) handlePluginGreeting(c *gin.Context) {
	var req pluginContextRequest
	if err := utils.BindJSON(c, &req); err != nil {
		response.SendError(c, err)
		return
	}

	err := h.service.PluginGreeting(c, models.PluginScope{
		ChannelID: req.ChannelID,
		MmUserID:  req.UserID,
		BotUserID: req.BotUserID,
	})
	if err != nil {
		response.SendError(c, err)
		return
	}

	response.SendData(c, gin.H{"ok": true})
}

// handlePluginModifierPreview — предпросмотр авто-подбора подкатегории для формы
// создания в плагине. Реалм берётся из scope (канал или DM с ботом), а не из тела:
// серверный подбор при сохранении работает так же, как в веб-форме.
func (h *Handler) handlePluginModifierPreview(c *gin.Context) {
	dto := &models.ModifierPreviewDTO{}
	if err := utils.BindJSON(c, dto); err != nil {
		response.SendError(c, err)
		return
	}

	modifier, err := h.service.PluginPreviewModifier(c, pluginScope(c), dto)
	if err != nil {
		response.SendError(c, err)
		return
	}
	response.SendData(c, modifier)
}

// handlePluginDM отдаёт личный диалог пользователя с ботом реалма. По нему
// иконка в App Bar открывает модалку из любого канала: клиент не знает id бота
// реалма, а DM-канал создаётся идемпотентно. Реалм определяется по боту, поэтому
// системной учётки у пользователя может ещё не быть.
func (h *Handler) handlePluginDM(c *gin.Context) {
	userID := c.Query("userId")
	if userID == "" {
		response.SendError(c, models.ErrInvalidInput)
		return
	}

	dm, err := h.service.PluginDM(c, userID)
	if err != nil {
		response.SendError(c, err)
		return
	}

	response.SendData(c, dm)
}

func (h *Handler) handlePluginListMine(c *gin.Context) {
	scope := pluginScope(c)
	if scope.ChannelID == "" || scope.MmUserID == "" {
		response.SendError(c, models.ErrInvalidInput)
		return
	}

	query := &models.PluginTicketListQuery{
		PluginScope: scope,
		Archived:    pluginBoolQuery(c.Query("archived")),
		Search:      strings.TrimSpace(c.Query("search")),
	}

	if raw := strings.TrimSpace(c.Query("limit")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil {
			response.SendError(c, models.ErrInvalidInput)
			return
		}
		query.Limit = n
	}
	if raw := strings.TrimSpace(c.Query("offset")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil {
			response.SendError(c, models.ErrInvalidInput)
			return
		}
		query.Offset = n
	}
	if raw := strings.TrimSpace(c.Query("closedAtFrom")); raw != "" {
		from, err := parsePluginDate(raw, false)
		if err != nil {
			response.SendError(c, models.ErrInvalidInput)
			return
		}
		query.ClosedAtFrom = from
	}
	if raw := strings.TrimSpace(c.Query("closedAtTo")); raw != "" {
		to, err := parsePluginDate(raw, true)
		if err != nil {
			response.SendError(c, models.ErrInvalidInput)
			return
		}
		query.ClosedAtTo = to
	}

	result, err := h.service.PluginListMine(c, query)
	if err != nil {
		response.SendError(c, err)
		return
	}

	response.SendData(c, result)
}
