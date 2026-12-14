package search

import (
	"github.com/Alexander272/IssueTrack/backend/internal/models/response"
	searchsvc "github.com/Alexander272/IssueTrack/backend/internal/services/search"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/http/utils"
	"github.com/gin-gonic/gin"
)

// Handler — глобальный поиск (Ctrl+K). Маршрут живёт под VerifyToken без
// Casbin-группы: разделы открываются правами внутри сервиса поиска
// (ticket/equipment/user:read в реалме запроса), как у чек-листов.
type Handler struct {
	service *searchsvc.Service
}

func NewHandler(service *searchsvc.Service) *Handler {
	return &Handler{service: service}
}

func Register(api *gin.RouterGroup, service *searchsvc.Service) {
	h := NewHandler(service)
	api.GET("/search", h.search)
}

func (h *Handler) search(c *gin.Context) {
	realmID, ok := utils.RequireRealmUUID(c)
	if !ok {
		return
	}
	actor := utils.GetActor(c)
	if actor == nil {
		return
	}

	data, err := h.service.Search(c, actor.ID, realmID, c.Query("q"))
	if err != nil {
		response.SendError(c, err)
		return
	}
	response.SendData(c, data)
}
