package licenses

import (
	"fmt"
	"net/http"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/models/response"
	licenseSvc "github.com/Alexander272/IssueTrack/backend/internal/services/licenses"
	"github.com/Alexander272/IssueTrack/backend/internal/services/tickets"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/http/utils"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type Handler struct {
	service     licenseSvc.Licenses
	importer    LicenseImporter
	attachments tickets.Attachments
	maxSize     int64
	timezone    string
}

func NewHandler(deps Deps) *Handler {
	return &Handler{service: deps.Service, importer: deps.Importer, attachments: deps.Attachments, maxSize: deps.MaxSize, timezone: deps.Timezone}
}

func parseID(c *gin.Context, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param(name))
	if err != nil {
		response.SendError(c, fmt.Errorf("%w: %v", models.ErrInvalidInput, err))
		return uuid.Nil, false
	}
	return id, true
}

func (h *Handler) getAll(c *gin.Context) {
	realmID, ok := utils.RequireRealmUUID(c)
	if !ok {
		return
	}
	actor := utils.GetActor(c)
	if actor == nil {
		return
	}
	filter := &models.LicenseFilter{}
	if err := c.ShouldBindQuery(filter); err != nil {
		response.SendError(c, err)
		return
	}
	filter.RealmID = realmID

	data, total, err := h.service.Get(c, actor.ID, filter)
	if err != nil {
		response.SendError(c, err)
		return
	}
	response.SendData(c, data, total)
}

func (h *Handler) getByID(c *gin.Context) {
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
	data, err := h.service.GetByID(c, actor.ID, &models.GetLicenseByIdDTO{ID: id, RealmID: realmID})
	if err != nil {
		response.SendError(c, err)
		return
	}
	response.SendData(c, data)
}

func (h *Handler) getHolders(c *gin.Context) {
	realmID, ok := utils.RequireRealmUUID(c)
	if !ok {
		return
	}
	actor := utils.GetActor(c)
	data, err := h.service.GetHolders(c, actor.ID, realmID)
	if err != nil {
		response.SendError(c, err)
		return
	}
	response.SendData(c, data)
}

func (h *Handler) getHints(c *gin.Context) {
	realmID, ok := utils.RequireRealmUUID(c)
	if !ok {
		return
	}
	data, err := h.service.GetHints(c, realmID)
	if err != nil {
		response.SendError(c, err)
		return
	}
	response.SendData(c, data)
}

func (h *Handler) getStats(c *gin.Context) {
	realmID, ok := utils.RequireRealmUUID(c)
	if !ok {
		return
	}
	actor := utils.GetActor(c)
	if actor == nil {
		return
	}
	// Фасетные счётчики: фильтр из query (search/siteId/vendor), сам фасет
	// (status/свободные места) здесь игнорируется — его сбрасывает репозиторий.
	filter := &models.LicenseFilter{}
	if err := c.ShouldBindQuery(filter); err != nil {
		response.SendError(c, err)
		return
	}
	filter.RealmID = realmID
	data, err := h.service.GetStats(c, actor.ID, filter)
	if err != nil {
		response.SendError(c, err)
		return
	}
	response.SendData(c, data)
}

func (h *Handler) create(c *gin.Context) {
	realmID, ok := utils.RequireRealmUUID(c)
	if !ok {
		return
	}
	dto := &models.LicenseDTO{}
	if err := c.BindJSON(dto); err != nil {
		response.SendError(c, err)
		return
	}
	actor := utils.GetActor(c)
	if actor == nil {
		return
	}
	dto.RealmID = realmID
	dto.CreatedBy = &actor.ID
	dto.Actor = actor

	data, err := h.service.Create(c, dto)
	if err != nil {
		response.SendError(c, err, dto)
		return
	}
	c.JSON(http.StatusCreated, response.IdResponse{Id: data.ID, Message: "Лицензия создана"})
}

func (h *Handler) update(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	realmID, ok := utils.RequireRealmUUID(c)
	if !ok {
		return
	}
	dto := &models.LicenseDTO{}
	if err := c.BindJSON(dto); err != nil {
		response.SendError(c, err)
		return
	}
	if dto.ID == nil || id != *dto.ID {
		response.SendError(c, fmt.Errorf("%w: %s", models.ErrInvalidInput, "id is not equal to dto.ID"))
		return
	}
	actor := utils.GetActor(c)
	if actor == nil {
		return
	}
	dto.ID = &id
	dto.RealmID = realmID
	dto.Actor = actor

	if _, err := h.service.Update(c, dto); err != nil {
		response.SendError(c, err, dto)
		return
	}
	c.JSON(http.StatusOK, response.IdResponse{Id: id, Message: "Лицензия обновлена"})
}

func (h *Handler) delete(c *gin.Context) {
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
	if err := h.service.Delete(c, &models.DelLicenseDTO{ID: id, RealmID: realmID, Actor: actor}); err != nil {
		response.SendError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) assign(c *gin.Context) {
	licenseID, ok := parseID(c, "id")
	if !ok {
		return
	}
	realmID, ok := utils.RequireRealmUUID(c)
	if !ok {
		return
	}
	dto := &models.AssignLicenseDTO{}
	if err := c.BindJSON(dto); err != nil {
		response.SendError(c, err)
		return
	}
	actor := utils.GetActor(c)
	if actor == nil {
		return
	}
	dto.LicenseID = licenseID
	dto.RealmID = realmID
	dto.Actor = actor

	data, err := h.service.Assign(c, dto)
	if err != nil {
		response.SendError(c, err, dto)
		return
	}
	response.SendData(c, data)
}

func (h *Handler) returnAssignment(c *gin.Context) {
	assignmentID, ok := parseID(c, "assignmentId")
	if !ok {
		return
	}
	realmID, ok := utils.RequireRealmUUID(c)
	if !ok {
		return
	}
	dto := &models.ReturnLicenseDTO{}
	if err := c.BindJSON(dto); err != nil {
		response.SendError(c, err)
		return
	}
	actor := utils.GetActor(c)
	if actor == nil {
		return
	}
	dto.AssignmentID = assignmentID
	dto.RealmID = realmID
	dto.Actor = actor

	if err := h.service.ReturnAssignment(c, dto); err != nil {
		response.SendError(c, err, dto)
		return
	}
	c.JSON(http.StatusOK, response.IdResponse{Id: assignmentID, Message: "Выдача возвращена"})
}

func (h *Handler) transferAssignment(c *gin.Context) {
	assignmentID, ok := parseID(c, "assignmentId")
	if !ok {
		return
	}
	realmID, ok := utils.RequireRealmUUID(c)
	if !ok {
		return
	}
	dto := &models.TransferLicenseDTO{}
	if err := c.BindJSON(dto); err != nil {
		response.SendError(c, err)
		return
	}
	actor := utils.GetActor(c)
	if actor == nil {
		return
	}
	dto.AssignmentID = assignmentID
	dto.RealmID = realmID
	dto.Actor = actor

	data, err := h.service.TransferAssignment(c, dto)
	if err != nil {
		response.SendError(c, err, dto)
		return
	}
	response.SendData(c, data)
}

func (h *Handler) linkHolder(c *gin.Context) {
	licenseID, ok := parseID(c, "id")
	if !ok {
		return
	}
	assignmentID, ok := parseID(c, "assignmentId")
	if !ok {
		return
	}
	realmID, ok := utils.RequireRealmUUID(c)
	if !ok {
		return
	}
	dto := &models.LinkLicenseHolderDTO{}
	if err := c.BindJSON(dto); err != nil {
		response.SendError(c, err)
		return
	}
	actor := utils.GetActor(c)
	if actor == nil {
		return
	}
	dto.LicenseID = licenseID
	dto.RealmID = realmID
	dto.AssignmentID = assignmentID
	dto.Actor = actor

	if err := h.service.LinkHolder(c, dto); err != nil {
		response.SendError(c, err, dto)
		return
	}
	c.JSON(http.StatusOK, response.IdResponse{Id: assignmentID, Message: "Держатель привязан"})
}

func (h *Handler) splitAssignment(c *gin.Context) {
	licenseID, ok := parseID(c, "id")
	if !ok {
		return
	}
	assignmentID, ok := parseID(c, "assignmentId")
	if !ok {
		return
	}
	realmID, ok := utils.RequireRealmUUID(c)
	if !ok {
		return
	}
	dto := &models.SplitLicenseAssignmentDTO{}
	if err := c.BindJSON(dto); err != nil {
		response.SendError(c, err)
		return
	}
	actor := utils.GetActor(c)
	if actor == nil {
		return
	}
	dto.LicenseID = licenseID
	dto.RealmID = realmID
	dto.AssignmentID = assignmentID
	dto.Actor = actor

	data, err := h.service.SplitAssignment(c, dto)
	if err != nil {
		response.SendError(c, err, dto)
		return
	}
	response.SendData(c, data, len(data))
}

func (h *Handler) getKeyHistory(c *gin.Context) {
	licenseID, ok := parseID(c, "id")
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
	data, err := h.service.GetKeyHistory(c, actor.ID, realmID, licenseID)
	if err != nil {
		response.SendError(c, err)
		return
	}
	response.SendData(c, data, len(data))
}

func (h *Handler) logKeyReveal(c *gin.Context) {
	licenseID, ok := parseID(c, "id")
	if !ok {
		return
	}
	realmID, ok := utils.RequireRealmUUID(c)
	if !ok {
		return
	}
	dto := &models.LogKeyRevealDTO{}
	if err := c.BindJSON(dto); err != nil {
		response.SendError(c, err)
		return
	}
	actor := utils.GetActor(c)
	if actor == nil {
		return
	}
	dto.LicenseID = licenseID
	dto.RealmID = realmID
	dto.Actor = actor
	if err := h.service.LogKeyReveal(c, dto); err != nil {
		response.SendError(c, err)
		return
	}
	c.JSON(http.StatusOK, response.IdResponse{Id: licenseID, Message: "Показ секрета записан"})
}

func (h *Handler) getAssignments(c *gin.Context) {
	licenseID, ok := parseID(c, "id")
	if !ok {
		return
	}
	realmID, ok := utils.RequireRealmUUID(c)
	if !ok {
		return
	}
	data, err := h.service.GetAssignments(c, realmID, licenseID)
	if err != nil {
		response.SendError(c, err)
		return
	}
	response.SendData(c, data, len(data))
}

func (h *Handler) manualRun(c *gin.Context) {
	licenseID, ok := parseID(c, "id")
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
	dto := &models.ManualLicenseRenewalDTO{LicenseID: licenseID, RealmID: realmID, Actor: actor}
	if err := h.service.ManualRun(c, dto); err != nil {
		response.SendError(c, err)
		return
	}
	c.JSON(http.StatusOK, response.IdResponse{Id: licenseID, Message: "Задача на продление создана"})
}

func (h *Handler) getRenewalTasks(c *gin.Context) {
	licenseID, ok := parseID(c, "id")
	if !ok {
		return
	}
	realmID, ok := utils.RequireRealmUUID(c)
	if !ok {
		return
	}
	data, err := h.service.GetRenewalTasks(c, realmID, licenseID)
	if err != nil {
		response.SendError(c, err)
		return
	}
	response.SendData(c, data, len(data))
}
