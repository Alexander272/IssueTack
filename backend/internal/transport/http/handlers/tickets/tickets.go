package tickets

import (
	"github.com/Alexander272/IssueTrack/backend/internal/access"
	tickets "github.com/Alexander272/IssueTrack/backend/internal/services/tickets"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/middleware"
	"github.com/gin-gonic/gin"
)

type Handler struct {
	service tickets.Tickets
}

func NewHandler(service tickets.Tickets) *Handler {
	return &Handler{
		service: service,
	}
}

func Register(api *gin.RouterGroup, service tickets.Tickets, middleware *middleware.Middleware) {
	handlers := NewHandler(service)

	tickets := api.Group("/tickets", middleware.CheckPermissions(access.Reg.R(access.ResourceTicket).Read()))
	{
		tickets.GET("", handlers.getAll)
		tickets.GET("/:id", handlers.getByID)
		tickets.GET("/:id/duplicates", handlers.getDuplicates)
		tickets.POST("/:id/take", handlers.take)
		tickets.POST("/:id/transfer", handlers.transfer)
		tickets.GET("/:id/due-date-requests", handlers.getDueDateRequests)
		tickets.POST("/:id/due-date-requests", handlers.createDueDateRequest)
		// Предпросмотр подкатегории — read-only, доступен всем создателям заявки
		// (в т.ч. безгрупповым, которые не могут выбрать подкатегорию вручную).
		tickets.POST("/modifier/preview", handlers.previewModifier)

		tickets.Use(middleware.CheckPermissions(access.Reg.R(access.ResourceTicket).Write()))
		tickets.POST("", handlers.create)
		tickets.PUT("/:id", handlers.update)
		tickets.POST("/:id/due-date-requests/:requestId/decide", handlers.decideDueDateRequest)
		tickets.POST("/:id/duplicate", handlers.linkDuplicate)
		tickets.POST("/:id/unlink-duplicate", handlers.unlinkDuplicate)

		tickets.Use(middleware.CheckPermissions(access.Reg.R(access.ResourceTicket).Delete()))
		tickets.DELETE("/:id", handlers.delete)
	}
}
