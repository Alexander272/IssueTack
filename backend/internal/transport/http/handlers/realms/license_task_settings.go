package realms

import (
	"fmt"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/models/response"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/http/utils"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// Настройки авто-задачи на продление лицензии: живут рядом с остальными
// настройками уведомлений реалма (вкладка «Напоминания»), право проверяет
// сервис лицензий (начальник области) — маршруты вне Casbin-группы областей.

func (h *Handler) getLicenseTaskSettings(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.SendError(c, fmt.Errorf("%w: %v", models.ErrInvalidInput, err))
		return
	}
	actor := utils.GetActor(c)
	if actor == nil {
		return
	}
	data, err := h.licenses.GetTaskSettings(c, actor.ID, id)
	if err != nil {
		response.SendError(c, err)
		return
	}
	response.SendData(c, data)
}

func (h *Handler) saveLicenseTaskSettings(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.SendError(c, fmt.Errorf("%w: %v", models.ErrInvalidInput, err))
		return
	}
	actor := utils.GetActor(c)
	if actor == nil {
		return
	}
	dto := &models.LicenseTaskSettingsDTO{}
	if err := c.BindJSON(dto); err != nil {
		response.SendError(c, err)
		return
	}
	dto.Actor = actor
	data, err := h.licenses.SaveTaskSettings(c, actor.ID, id, dto)
	if err != nil {
		response.SendError(c, err, dto)
		return
	}
	response.SendData(c, data)
}
