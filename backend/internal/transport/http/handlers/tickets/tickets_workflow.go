package tickets

import (
	"fmt"
	"net/http"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/models/response"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/http/utils"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func (h *Handler) take(c *gin.Context) {
	strId := c.Param("id")
	id, err := uuid.Parse(strId)
	if err != nil {
		response.SendError(c, fmt.Errorf("%w: %v", models.ErrInvalidInput, err))
		return
	}

	actor := utils.GetActor(c)
	if actor == nil {
		return
	}

	// Реалм берём из контекста (middleware проверил членство и права): строка
	// заголовка здесь — не авторизованное значение.
	realmIdStr := utils.GetRealmString(c)

	if err := h.service.Take(c, &models.TakeTicketDTO{ID: id, Actor: actor, RealmID: realmIdStr}); err != nil {
		response.SendError(c, err)
		return
	}
	c.JSON(http.StatusOK, response.IdResponse{Id: id, Message: "Заявка взята в работу"})
}

func (h *Handler) transfer(c *gin.Context) {
	strId := c.Param("id")
	id, err := uuid.Parse(strId)
	if err != nil {
		response.SendError(c, fmt.Errorf("%w: %v", models.ErrInvalidInput, err))
		return
	}

	dto := &models.TransferTicketDTO{}
	if err := c.BindJSON(dto); err != nil {
		response.SendError(c, err)
		return
	}
	dto.ID = &id
	if dto.AssigneeID == nil || *dto.AssigneeID == uuid.Nil {
		response.SendError(c, models.ErrInvalidInput)
		return
	}

	// Реалм берём из контекста (middleware проверил членство и права): строка
	// заголовка здесь — не авторизованное значение.
	realmIdStr := utils.GetRealmString(c)
	dto.RealmID = realmIdStr

	actor := utils.GetActor(c)
	if actor == nil {
		return
	}
	dto.Actor = actor

	if err := h.service.Transfer(c, dto); err != nil {
		response.SendError(c, err, dto)
		return
	}
	c.JSON(http.StatusOK, response.IdResponse{Id: id, Message: "Заявка передана"})
}

func (h *Handler) getDueDateRequests(c *gin.Context) {
	strId := c.Param("id")
	id, err := uuid.Parse(strId)
	if err != nil {
		response.SendError(c, fmt.Errorf("%w: %v", models.ErrInvalidInput, err))
		return
	}

	actor := utils.GetActor(c)
	if actor == nil {
		return
	}

	data, err := h.service.GetDueDateRequest(c, &models.GetDueDateRequestDTO{TicketID: id, Actor: actor})
	if err != nil {
		response.SendError(c, err)
		return
	}
	response.SendData(c, data)
}

func (h *Handler) createDueDateRequest(c *gin.Context) {
	strId := c.Param("id")
	id, err := uuid.Parse(strId)
	if err != nil {
		response.SendError(c, fmt.Errorf("%w: %v", models.ErrInvalidInput, err))
		return
	}

	dto := &models.CreateDueDateRequestDTO{}
	if err := c.BindJSON(dto); err != nil {
		response.SendError(c, err)
		return
	}
	dto.TicketID = id

	// Реалм берём из контекста (middleware проверил членство и права): строка
	// заголовка здесь — не авторизованное значение.
	realmIdStr := utils.GetRealmString(c)
	dto.RealmID = realmIdStr

	actor := utils.GetActor(c)
	if actor == nil {
		return
	}
	dto.Actor = actor

	data, err := h.service.CreateDueDateRequest(c, dto)
	if err != nil {
		response.SendError(c, err, dto)
		return
	}
	response.SendData(c, data)
}

func (h *Handler) decideDueDateRequest(c *gin.Context) {
	ticketID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.SendError(c, fmt.Errorf("%w: %v", models.ErrInvalidInput, err))
		return
	}

	requestId, err := uuid.Parse(c.Param("requestId"))
	if err != nil {
		response.SendError(c, fmt.Errorf("%w: %v", models.ErrInvalidInput, err))
		return
	}

	dto := &models.DecideDueDateRequestDTO{}
	if err := c.BindJSON(dto); err != nil {
		response.SendError(c, err)
		return
	}
	dto.RequestID = requestId
	// :id — заявка из адреса: решение принимается только по её запросу, иначе
	// можно было бы утвердить перенос по чужой заявке, подставив её requestId.
	dto.TicketID = ticketID

	// Реалм берём из контекста (middleware проверил членство и права): строка
	// заголовка здесь — не авторизованное значение.
	realmIdStr := utils.GetRealmString(c)
	dto.RealmID = realmIdStr

	actor := utils.GetActor(c)
	if actor == nil {
		return
	}
	dto.Actor = actor

	data, err := h.service.DecideDueDateRequest(c, dto)
	if err != nil {
		response.SendError(c, err, dto)
		return
	}
	response.SendData(c, data)
}
