package groups

import (
	"fmt"
	"net/http"

	"github.com/Alexander272/IssueTrack/backend/internal/access"
	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/models/response"
	catalog "github.com/Alexander272/IssueTrack/backend/internal/services/catalog"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/http/utils"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/middleware"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type Handler struct {
	service catalog.Groups
}

func NewHandler(service catalog.Groups) *Handler {
	return &Handler{
		service: service,
	}
}

func Register(api *gin.RouterGroup, service catalog.Groups, middleware *middleware.Middleware) {
	handlers := NewHandler(service)

	groups := api.Group("/groups", middleware.CheckPermissions(access.Reg.R(access.ResourceGroup).Read()))
	{
		groups.GET("", handlers.getAll)
		groups.GET("/:id", handlers.getByID)

		groups.Use(middleware.CheckPermissions(access.Reg.R(access.ResourceGroup).Write()))
		groups.POST("", handlers.create)
		groups.PUT("/:id", handlers.update)
		groups.POST("/members/add", handlers.addMember)
		groups.POST("/members/remove", handlers.removeMember)

		groups.Use(middleware.CheckPermissions(access.Reg.R(access.ResourceGroup).Delete()))
		groups.DELETE("/:id", handlers.delete)
	}
}

func (h *Handler) getAll(c *gin.Context) {
	realmID, ok := utils.RequireRealmUUID(c)
	if !ok {
		return
	}

	data, err := h.service.Get(c, &models.GetGroupsDTO{RealmID: &realmID})
	if err != nil {
		response.SendError(c, err)
		return
	}
	response.SendData(c, data, len(data))
}

func (h *Handler) getByID(c *gin.Context) {
	realmID, ok := utils.RequireRealmUUID(c)
	if !ok {
		return
	}

	strId := c.Param("id")
	id, err := uuid.Parse(strId)
	if err != nil {
		response.SendError(c, fmt.Errorf("%w: %v", models.ErrInvalidInput, err))
		return
	}

	data, err := h.service.GetByID(c, &models.GetGroupDTO{ID: id, RealmID: &realmID})
	if err != nil {
		response.SendError(c, err)
		return
	}
	response.SendData(c, data)
}

func (h *Handler) create(c *gin.Context) {
	realmId, ok := utils.RequireRealmUUID(c)
	if !ok {
		return
	}

	dto := &models.GroupDTO{}
	if err := c.BindJSON(dto); err != nil {
		response.SendError(c, err)
		return
	}
	dto.RealmID = realmId

	if err := h.service.Create(c, dto); err != nil {
		response.SendError(c, err, dto)
		return
	}
	c.JSON(http.StatusCreated, response.IdResponse{Message: "Группа создана"})
}

func (h *Handler) update(c *gin.Context) {
	realmID, ok := utils.RequireRealmUUID(c)
	if !ok {
		return
	}

	strId := c.Param("id")
	id, err := uuid.Parse(strId)
	if err != nil {
		response.SendError(c, fmt.Errorf("%w: %v", models.ErrInvalidInput, err))
		return
	}

	dto := &models.GroupDTO{}
	if err := c.BindJSON(dto); err != nil {
		response.SendError(c, err)
		return
	}
	if id != dto.ID {
		response.SendError(c, fmt.Errorf("%w: %s", models.ErrInvalidInput, "id is not equal to dto.ID"))
		return
	}
	dto.ID = id
	// realm из тела игнорируем: группу нельзя перенести в другой realm, а предикт
	// в SQL должен опираться на realm, под которым Casbin уже разрешил запись.
	dto.RealmID = realmID

	if err := h.service.Update(c, dto); err != nil {
		response.SendError(c, err, dto)
		return
	}
	c.JSON(http.StatusOK, response.IdResponse{Message: "Группа обновлена"})
}

func (h *Handler) addMember(c *gin.Context) {
	realmID, ok := utils.RequireRealmUUID(c)
	if !ok {
		return
	}

	dto := &models.GroupMemberDTO{}
	if err := c.BindJSON(dto); err != nil {
		response.SendError(c, err)
		return
	}
	dto.RealmID = &realmID

	if err := h.service.AddMember(c, dto); err != nil {
		response.SendError(c, err)
		return
	}
	c.JSON(http.StatusCreated, response.IdResponse{Message: "Участник добавлен"})
}

func (h *Handler) removeMember(c *gin.Context) {
	realmID, ok := utils.RequireRealmUUID(c)
	if !ok {
		return
	}

	dto := &models.GroupMemberDTO{}
	if err := c.BindJSON(dto); err != nil {
		response.SendError(c, err)
		return
	}
	dto.RealmID = &realmID

	if err := h.service.RemoveMember(c, dto); err != nil {
		response.SendError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) delete(c *gin.Context) {
	realmID, ok := utils.RequireRealmUUID(c)
	if !ok {
		return
	}

	strId := c.Param("id")
	id, err := uuid.Parse(strId)
	if err != nil {
		response.SendError(c, fmt.Errorf("%w: %v", models.ErrInvalidInput, err))
		return
	}

	if err := h.service.Delete(c, &models.DelGroupDTO{ID: id, RealmID: &realmID}); err != nil {
		response.SendError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
