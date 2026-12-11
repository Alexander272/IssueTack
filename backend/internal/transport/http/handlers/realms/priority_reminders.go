package realms

import (
	"fmt"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/models/response"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/http/utils"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// getPriorityReminderSettings возвращает настройки периодических напоминаний
// по приоритету области (эффективные: сохранённые либо дефолты конфига).
// Доступ — только начальнику области, проверяет сервис.
func (h *Handler) getPriorityReminderSettings(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.SendError(c, fmt.Errorf("%w: %v", models.ErrInvalidInput, err))
		return
	}

	actor := utils.GetActor(c)
	if actor == nil {
		return
	}

	data, err := h.notifications.GetPriorityReminderSettings(c, actor.ID, id)
	if err != nil {
		response.SendError(c, err)
		return
	}
	if data == nil {
		data = []*models.PriorityReminderSettingDTO{}
	}
	response.SendData(c, data)
}

// getReminderSettings возвращает обе группы настроек напоминаний области
// (активные и просроченные) одним объектом. Доступ — только начальнику области.
func (h *Handler) getReminderSettings(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.SendError(c, fmt.Errorf("%w: %v", models.ErrInvalidInput, err))
		return
	}

	actor := utils.GetActor(c)
	if actor == nil {
		return
	}

	data, err := h.notifications.GetReminderSettings(c, actor.ID, id)
	if err != nil {
		response.SendError(c, err)
		return
	}
	response.SendData(c, data)
}

// saveReminderSettings сохраняет обе группы настроек одной транзакцией БД
// и перепланирует все джобы области. Доступ — только начальнику области.
func (h *Handler) saveReminderSettings(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.SendError(c, fmt.Errorf("%w: %v", models.ErrInvalidInput, err))
		return
	}

	actor := utils.GetActor(c)
	if actor == nil {
		return
	}

	dto := &models.SaveReminderSettingsDTO{}
	if err := c.BindJSON(dto); err != nil {
		response.SendError(c, err)
		return
	}

	data, err := h.notifications.SaveReminderSettings(c, actor.ID, id, dto)
	if err != nil {
		response.SendError(c, err)
		return
	}
	response.SendData(c, data)
}

// savePriorityReminderSettings сохраняет настройки напоминаний области и
// перепланирует её джобы. Доступ — только начальнику области, проверяет сервис.
func (h *Handler) savePriorityReminderSettings(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.SendError(c, fmt.Errorf("%w: %v", models.ErrInvalidInput, err))
		return
	}

	actor := utils.GetActor(c)
	if actor == nil {
		return
	}

	dto := &models.SavePriorityReminderSettingsDTO{}
	if err := c.BindJSON(dto); err != nil {
		response.SendError(c, err)
		return
	}

	data, err := h.notifications.SavePriorityReminderSettings(c, actor.ID, id, dto)
	if err != nil {
		response.SendError(c, err)
		return
	}
	response.SendData(c, data)
}
