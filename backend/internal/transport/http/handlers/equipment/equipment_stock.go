package equipment

import (
	"fmt"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/models/response"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/http/utils"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// Количественный учёт: создание/слитие позиции, приход, списание с причиной и
// журнал движений. Все операции требуют обычного права equipment:write —
// проверки начальника области здесь намеренно нет.

func registerStock(read, write *gin.RouterGroup, h *Handler) {
	read.GET("/:id/stock", h.getStock)

	write.POST("/quantity", h.createQuantity)
	write.POST("/:id/stock/add", h.addQuantity)
	write.POST("/:id/stock/write-off", h.writeOffQuantity)
}

func (h *Handler) createQuantity(c *gin.Context) {
	realmID, ok := utils.RequireRealmUUID(c)
	if !ok {
		return
	}
	dto := &models.CreateQuantityEquipmentDTO{}
	if err := c.BindJSON(dto); err != nil {
		response.SendError(c, err)
		return
	}
	actor := utils.GetActor(c)
	if actor == nil {
		return
	}
	dto.RealmID = realmID
	dto.Actor = actor

	data, err := h.service.CreateQuantity(c, dto)
	if err != nil {
		response.SendError(c, err, dto)
		return
	}
	response.SendData(c, data)
}

func (h *Handler) addQuantity(c *gin.Context) {
	id, ok := parseEquipmentID(c)
	if !ok {
		return
	}
	realmID, realmOK := utils.RequireRealmUUID(c)
	if !realmOK {
		return
	}
	dto := &models.AddQuantityDTO{}
	if err := c.BindJSON(dto); err != nil {
		response.SendError(c, err)
		return
	}
	actor := utils.GetActor(c)
	if actor == nil {
		return
	}
	dto.ID, dto.RealmID, dto.Actor = id, realmID, actor

	data, err := h.service.AddQuantity(c, dto)
	if err != nil {
		response.SendError(c, err, dto)
		return
	}
	response.SendData(c, data)
}

func (h *Handler) writeOffQuantity(c *gin.Context) {
	id, ok := parseEquipmentID(c)
	if !ok {
		return
	}
	realmID, realmOK := utils.RequireRealmUUID(c)
	if !realmOK {
		return
	}
	dto := &models.WriteOffQuantityDTO{}
	if err := c.BindJSON(dto); err != nil {
		response.SendError(c, err)
		return
	}
	actor := utils.GetActor(c)
	if actor == nil {
		return
	}
	dto.ID, dto.RealmID, dto.Actor = id, realmID, actor

	data, err := h.service.WriteOffQuantity(c, dto)
	if err != nil {
		response.SendError(c, err, dto)
		return
	}
	response.SendData(c, data)
}

func (h *Handler) getStock(c *gin.Context) {
	id, ok := parseEquipmentID(c)
	if !ok {
		return
	}
	realmID, realmOK := utils.RequireRealmUUID(c)
	if !realmOK {
		return
	}
	data, err := h.service.GetStock(c, realmID, id)
	if err != nil {
		response.SendError(c, err)
		return
	}
	response.SendData(c, data)
}

func parseEquipmentID(c *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.SendError(c, fmt.Errorf("%w: %v", models.ErrInvalidInput, err))
		return uuid.Nil, false
	}
	return id, true
}
