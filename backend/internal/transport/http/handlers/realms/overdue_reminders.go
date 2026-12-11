package realms

import (
	"fmt"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/models/response"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/http/utils"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// getOverdueReminderSettings возвращает настройки периодических напоминаний
// о просрочке области (эффективные: сохранённые либо дефолты лестницы).
// Доступ — только начальнику области, проверяет сервис.
func (h *Handler) getOverdueReminderSettings(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.SendError(c, fmt.Errorf("%w: %v", models.ErrInvalidInput, err))
		return
	}

	actor := utils.GetActor(c)
	if actor == nil {
		return
	}

	data, err := h.notifications.GetOverdueReminderSettings(c, actor.ID, id)
	if err != nil {
		response.SendError(c, err)
		return
	}
	if data == nil {
		data = []*models.OverdueReminderSettingDTO{}
	}
	response.SendData(c, data)
}

// saveOverdueReminderSettings сохраняет настройки просрочки области и
// перепланирует её джобы. Доступ — только начальнику области, проверяет сервис.
func (h *Handler) saveOverdueReminderSettings(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.SendError(c, fmt.Errorf("%w: %v", models.ErrInvalidInput, err))
		return
	}

	actor := utils.GetActor(c)
	if actor == nil {
		return
	}

	dto := &models.SaveOverdueReminderSettingsDTO{}
	if err := c.BindJSON(dto); err != nil {
		response.SendError(c, err)
		return
	}

	data, err := h.notifications.SaveOverdueReminderSettings(c, actor.ID, id, dto)
	if err != nil {
		response.SendError(c, err)
		return
	}
	response.SendData(c, data)
}
