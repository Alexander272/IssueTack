package licenses

import (
	"net/http"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/models/response"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/http/utils"
	"github.com/gin-gonic/gin"
)

func (h *Handler) listCategoryAccess(c *gin.Context) {
	realmID, ok := utils.RequireRealmUUID(c)
	if !ok {
		return
	}
	actor := utils.GetActor(c)
	if actor == nil {
		return
	}
	data, err := h.service.ListCategoryAccess(c, actor.ID, realmID)
	if err != nil {
		response.SendError(c, err)
		return
	}
	response.SendData(c, data)
}

func (h *Handler) setCategoryAccess(c *gin.Context) {
	realmID, ok := utils.RequireRealmUUID(c)
	if !ok {
		return
	}
	actor := utils.GetActor(c)
	if actor == nil {
		return
	}
	dto := &models.LicenseCategoryAccessDTO{}
	if err := c.BindJSON(dto); err != nil {
		response.SendError(c, err)
		return
	}
	dto.RealmID = realmID
	dto.Actor = actor

	item, err := h.service.SetCategoryAccess(c, actor.ID, dto)
	if err != nil {
		response.SendError(c, err, dto)
		return
	}
	response.SendData(c, item)
}

func (h *Handler) deleteCategoryAccess(c *gin.Context) {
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
	if err := h.service.DeleteCategoryAccess(c, actor.ID, realmID, id); err != nil {
		response.SendError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
