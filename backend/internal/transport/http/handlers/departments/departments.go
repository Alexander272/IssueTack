package departments

import (
	"fmt"

	"github.com/Alexander272/IssueTrack/backend/internal/access"
	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/models/response"
	catalog "github.com/Alexander272/IssueTrack/backend/internal/services/catalog"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/middleware"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type Handler struct {
	service catalog.Departments
}

func NewHandler(service catalog.Departments) *Handler {
	return &Handler{service: service}
}

// Register — справочник отделов; права те же, что у площадок (отдел — реквизит
// площадки): site:read/write/delete.
func Register(api *gin.RouterGroup, service catalog.Departments, middleware *middleware.Middleware) {
	handlers := NewHandler(service)

	departments := api.Group("/departments", middleware.CheckPermissions(access.Reg.R(access.ResourceSite).Read()))
	{
		departments.GET("", handlers.getAll)
		departments.GET("/:id", handlers.getByID)

		departments.Use(middleware.CheckPermissions(access.Reg.R(access.ResourceSite).Write()))
		departments.POST("", handlers.create)
		departments.PUT("/:id", handlers.update)

		departments.Use(middleware.CheckPermissions(access.Reg.R(access.ResourceSite).Delete()))
		departments.DELETE("/:id", handlers.delete)
	}
}

func (h *Handler) getAll(c *gin.Context) {
	dto := &models.GetDepartmentsDTO{}
	if err := c.ShouldBindQuery(dto); err != nil {
		response.SendError(c, fmt.Errorf("%w: %v", models.ErrInvalidInput, err))
		return
	}
	data, err := h.service.Get(c.Request.Context(), dto)
	if err != nil {
		response.SendError(c, err)
		return
	}
	response.SendData(c, data, len(data))
}

func (h *Handler) getByID(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.SendError(c, fmt.Errorf("%w: invalid id", models.ErrInvalidInput))
		return
	}
	data, err := h.service.GetByID(c.Request.Context(), id)
	if err != nil {
		response.SendError(c, err)
		return
	}
	response.SendData(c, data)
}

func (h *Handler) create(c *gin.Context) {
	dto := &models.DepartmentDTO{}
	if err := c.ShouldBindJSON(dto); err != nil {
		response.SendError(c, fmt.Errorf("%w: %v", models.ErrInvalidInput, err))
		return
	}
	if err := h.service.Create(c.Request.Context(), dto); err != nil {
		response.SendError(c, err)
		return
	}
	response.SendData(c, dto.ID)
}

func (h *Handler) update(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.SendError(c, fmt.Errorf("%w: invalid id", models.ErrInvalidInput))
		return
	}
	dto := &models.DepartmentDTO{}
	if err := c.ShouldBindJSON(dto); err != nil {
		response.SendError(c, fmt.Errorf("%w: %v", models.ErrInvalidInput, err))
		return
	}
	dto.ID = &id
	if err := h.service.Update(c.Request.Context(), dto); err != nil {
		response.SendError(c, err)
		return
	}
	response.SendData(c, id)
}

func (h *Handler) delete(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.SendError(c, fmt.Errorf("%w: invalid id", models.ErrInvalidInput))
		return
	}
	if err := h.service.Delete(c.Request.Context(), &models.DelDepartmentDTO{ID: id}); err != nil {
		response.SendError(c, err)
		return
	}
	response.SendData(c, id)
}
