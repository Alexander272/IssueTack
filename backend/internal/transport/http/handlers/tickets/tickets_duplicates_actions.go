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

// linkDuplicate помечает заявку из URL дублом основной, id которой пришёл в теле.
func (h *Handler) linkDuplicate(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.SendError(c, fmt.Errorf("%w: %v", models.ErrInvalidInput, err))
		return
	}

	dto := &models.LinkDuplicateDTO{}
	if err := c.ShouldBindJSON(dto); err != nil {
		response.SendError(c, err)
		return
	}
	dto.ID = id
	if dto.PrimaryID == uuid.Nil {
		response.SendError(c, models.ErrInvalidInput)
		return
	}
	dto.RealmID = utils.GetRealmString(c)

	actor := utils.GetActor(c)
	if actor == nil {
		return
	}
	dto.Actor = actor

	data, err := h.service.LinkDuplicate(c, dto)
	if err != nil {
		response.SendError(c, err, dto)
		return
	}
	response.SendData(c, data)
}

// unlinkDuplicate снимает пометку дубля с заявки из URL.
func (h *Handler) unlinkDuplicate(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.SendError(c, fmt.Errorf("%w: %v", models.ErrInvalidInput, err))
		return
	}

	actor := utils.GetActor(c)
	if actor == nil {
		return
	}

	dto := &models.UnlinkDuplicateDTO{
		ID:      id,
		Actor:   actor,
		RealmID: utils.GetRealmString(c),
	}
	data, err := h.service.UnlinkDuplicate(c, dto)
	if err != nil {
		response.SendError(c, err, dto)
		return
	}
	response.SendData(c, data)
}

// previewModifier — предпросмотр авто-подбора подкатегории для формы создания.
// Реалм только из заголовка: подбор идёт в границах реалма заявки, а не по
// значению из тела. Пустой результат — легальный ответ (null в data).
func (h *Handler) previewModifier(c *gin.Context) {
	dto := &models.ModifierPreviewDTO{}
	if err := c.ShouldBindJSON(dto); err != nil {
		response.SendError(c, fmt.Errorf("%w: %v", models.ErrInvalidInput, err))
		return
	}

	realmID, ok := utils.RequireRealmUUID(c)
	if !ok {
		return
	}
	dto.RealmID = realmID

	modifier, err := h.service.PreviewModifierByKeywords(c, dto)
	if err != nil {
		response.SendError(c, err, dto)
		return
	}
	response.SendData(c, modifier)
}

func (h *Handler) create(c *gin.Context) {
	dto := &models.TicketDTO{}
	if err := c.BindJSON(dto); err != nil {
		response.SendError(c, err)
		return
	}

	realmID, ok := utils.RequireRealmUUID(c)
	if !ok {
		return
	}
	dto.RealmID = &realmID

	actor := utils.GetActor(c)
	if actor == nil {
		return
	}
	dto.Actor = actor

	if err := h.service.Create(c, dto); err != nil {
		response.SendError(c, err, dto)
		return
	}
	c.JSON(http.StatusCreated, response.IdResponse{Id: dto.ID, Message: "Заявка создана"})
}

func (h *Handler) update(c *gin.Context) {
	strId := c.Param("id")
	id, err := uuid.Parse(strId)
	if err != nil {
		response.SendError(c, fmt.Errorf("%w: %v", models.ErrInvalidInput, err))
		return
	}

	dto := &models.TicketDTO{}
	if err := c.BindJSON(dto); err != nil {
		response.SendError(c, err)
		return
	}
	if dto.ID == nil || id != *dto.ID {
		response.SendError(c, fmt.Errorf("%w: %s", models.ErrInvalidInput, "id is not equal to dto.ID"))
		return
	}

	realmID, ok := utils.RequireRealmUUID(c)
	if !ok {
		return
	}
	dto.RealmID = &realmID

	actor := utils.GetActor(c)
	if actor == nil {
		return
	}
	dto.Actor = actor

	if err := h.service.Update(c, dto); err != nil {
		response.SendError(c, err, dto)
		return
	}
	c.JSON(http.StatusOK, response.IdResponse{Id: dto.ID, Message: "Заявка обновлена"})
}

func (h *Handler) delete(c *gin.Context) {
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

	if err := h.service.Delete(c, &models.DeleteTicketDTO{ID: id, Actor: actor, RealmID: realmIdStr}); err != nil {
		response.SendError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
