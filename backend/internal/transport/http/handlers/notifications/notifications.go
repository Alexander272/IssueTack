package notifications

import (
	"fmt"
	"net/http"

	"github.com/Alexander272/IssueTrack/backend/internal/access"
	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/models/response"
	notifications "github.com/Alexander272/IssueTrack/backend/internal/services/notifications"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/http/utils"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/middleware"
	"github.com/gin-gonic/gin"
)

type Handler struct {
	service notifications.Notifications
}

func NewHandler(service notifications.Notifications) *Handler {
	return &Handler{
		service: service,
	}
}

func Register(api *gin.RouterGroup, service notifications.Notifications, middleware *middleware.Middleware) {
	h := NewHandler(service)

	notifications := api.Group("/notifications", middleware.CheckPermissions(access.Reg.R(access.ResourceTicket).Read()))
	{
		notifications.GET("", h.getSettings)
		notifications.PUT("/settings", h.updateSettings)
		notifications.GET("/deadline-reminders", h.getDeadlineReminders)
		notifications.PUT("/deadline-reminders", h.updateDeadlineReminders)
		notifications.PUT("/:id/read", h.markRead)
	}
}

// getSettings возвращает персональные настройки уведомлений текущего пользователя.
func (h *Handler) getSettings(c *gin.Context) {
	user := utils.GetUser(c)
	if user == nil {
		return
	}

	settings, err := h.service.GetSettingsPayload(c.Request.Context(), user.ID)
	if err != nil {
		response.SendError(c, err)
		return
	}

	response.SendData(c, settings)
}

// updateSettings сохраняет персональные настройки уведомлений текущего пользователя.
func (h *Handler) updateSettings(c *gin.Context) {
	user := utils.GetUser(c)
	if user == nil {
		return
	}

	var body models.NotificationSettingsPayload
	if err := utils.BindJSON(c, &body); err != nil {
		response.SendError(c, fmt.Errorf("%w: %v", models.ErrInvalidInput, err))
		return
	}

	if err := h.service.SaveSettingsPayload(c.Request.Context(), user.ID, &body); err != nil {
		response.SendError(c, err)
		return
	}

	response.SendData(c, response.IdResponse{Message: "Настройки сохранены"})
}

// getDeadlineReminders возвращает пороги напоминаний «скоро срок» текущего пользователя.
// Гейт «только участники групп реалма» выполняется в сервисе.
func (h *Handler) getDeadlineReminders(c *gin.Context) {
	user := utils.GetUser(c)
	if user == nil {
		return
	}
	realmID, ok := utils.GetRealmUUID(c)
	if !ok {
		return
	}

	reminders, err := h.service.GetDeadlineReminders(c.Request.Context(), user.ID, realmID)
	if err != nil {
		response.SendError(c, err)
		return
	}

	response.SendData(c, models.DeadlineRemindersDTO{Reminders: reminders})
}

// updateDeadlineReminders сохраняет пороги напоминаний «скоро срок» текущего пользователя.
func (h *Handler) updateDeadlineReminders(c *gin.Context) {
	user := utils.GetUser(c)
	if user == nil {
		return
	}
	realmID, ok := utils.GetRealmUUID(c)
	if !ok {
		return
	}

	var body models.DeadlineRemindersDTO
	if err := utils.BindJSON(c, &body); err != nil {
		response.SendError(c, fmt.Errorf("%w: %v", models.ErrInvalidInput, err))
		return
	}

	if err := h.service.SaveDeadlineReminders(c.Request.Context(), user.ID, realmID, body.Reminders); err != nil {
		response.SendError(c, err)
		return
	}

	response.SendData(c, response.IdResponse{Message: "Настройки сохранены"})
}

func (h *Handler) markRead(c *gin.Context) {
	c.Status(http.StatusNoContent)
}
