package licenses

import (
	"net/http"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/models/response"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/http/utils"
	"github.com/gin-gonic/gin"
)

// Категории лицензий: справочник читают все с license:read (форма, фильтр),
// ведут только начальники реалма — supervisor-гейт в сервисе, как у настроек.

func (h *Handler) getCategories(c *gin.Context) {
	realmID, ok := utils.RequireRealmUUID(c)
	if !ok {
		return
	}
	data, err := h.service.GetCategories(c, realmID)
	if err != nil {
		response.SendError(c, err)
		return
	}
	response.SendData(c, data)
}

func (h *Handler) createCategory(c *gin.Context) {
	realmID, ok := utils.RequireRealmUUID(c)
	if !ok {
		return
	}
	actor := utils.GetActor(c)
	if actor == nil {
		return
	}
	dto := &models.LicenseCategoryDTO{}
	if err := c.BindJSON(dto); err != nil {
		response.SendError(c, err)
		return
	}
	dto.RealmID = realmID
	dto.Actor = actor

	created, err := h.service.CreateCategory(c, actor.ID, dto)
	if err != nil {
		response.SendError(c, err, dto)
		return
	}
	response.SendData(c, created)
}

func (h *Handler) updateCategory(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	realmID, ok := utils.RequireRealmUUID(c)
	if !ok {
		return
	}
	actor := utils.GetActor(c)
	if actor == nil {
		return
	}
	dto := &models.LicenseCategoryDTO{}
	if err := c.BindJSON(dto); err != nil {
		response.SendError(c, err)
		return
	}
	dto.ID = &id
	dto.RealmID = realmID
	dto.Actor = actor

	updated, err := h.service.UpdateCategory(c, actor.ID, dto)
	if err != nil {
		response.SendError(c, err, dto)
		return
	}
	response.SendData(c, updated)
}

func (h *Handler) deleteCategory(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	realmID, ok := utils.RequireRealmUUID(c)
	if !ok {
		return
	}
	actor := utils.GetActor(c)
	if actor == nil {
		return
	}
	if err := h.service.DeleteCategory(c, actor.ID, realmID, id); err != nil {
		response.SendError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
