package realms

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/Alexander272/IssueTrack/backend/internal/access"
	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/models/response"
	"github.com/Alexander272/IssueTrack/backend/internal/services/authz"
	"github.com/Alexander272/IssueTrack/backend/internal/services/licenses"
	"github.com/Alexander272/IssueTrack/backend/internal/services/mattermost"
	"github.com/Alexander272/IssueTrack/backend/internal/services/notifications"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/http/utils"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/middleware"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type Handler struct {
	service       authz.Realms
	mattermost    mattermost.Mattermost
	notifications notifications.Notifications
	licenses      licenses.Licenses
	// maxSize — предел размера одного вложения произвольного сообщения от бота.
	// Тело запроса ограничивается до разбора multipart (см. mattermost_broadcast.go).
	maxSize int64
}

// Deps — зависимости обработчиков областей.
type Deps struct {
	Service       authz.Realms
	Mattermost    mattermost.Mattermost
	Notifications notifications.Notifications
	Licenses      licenses.Licenses
	MaxSize       int64
	Middleware    *middleware.Middleware
}

func NewHandler(deps Deps) *Handler {
	return &Handler{
		service:       deps.Service,
		mattermost:    deps.Mattermost,
		notifications: deps.Notifications,
		licenses:      deps.Licenses,
		maxSize:       deps.MaxSize,
	}
}

func Register(api *gin.RouterGroup, deps Deps) {
	handlers := NewHandler(deps)

	realms := api.Group("/realms", deps.Middleware.CheckPermissions(access.Reg.R(access.ResourceRealm).Read()))
	{
		realms.GET("", handlers.getAll)
		realms.GET("/:id", handlers.getByID)

		realms.GET("/:id/mattermost", handlers.getMattermostSettings)

		realms.Use(deps.Middleware.CheckPermissions(access.Reg.R(access.ResourceRealm).Write()))
		realms.POST("", handlers.create)
		realms.PUT("/:id", handlers.update)

		realms.PUT("/:id/mattermost", handlers.saveMattermostSettings)
		realms.DELETE("/:id/mattermost", handlers.deleteMattermostSettings)
		realms.POST("/:id/mattermost/sync", handlers.syncMattermostUsers)

		realms.Use(deps.Middleware.CheckPermissions(access.Reg.R(access.ResourceRealm).Delete()))
		realms.DELETE("/:id", handlers.delete)
	}

	// Рассылка от бота и настройки напоминаний по приоритету живут вне
	// Casbin-группы областей: их делает начальник области, у которого
	// realm:read/write может отсутствовать, а решение принимает сервис
	// (isRealmSupervisor). Маршруты остаются под VerifyToken, как у checklists.
	broadcast := api.Group("/realms")
	{
		broadcast.GET("/:id/mattermost/recipients", handlers.getMattermostRecipients)
		broadcast.POST("/:id/mattermost/message", handlers.sendMattermostMessage)
		broadcast.GET("/:id/mattermost/message/:jobId", handlers.getMattermostMessage)
		broadcast.GET("/:id/notifications/priority-reminders", handlers.getPriorityReminderSettings)
		broadcast.PUT("/:id/notifications/priority-reminders", handlers.savePriorityReminderSettings)
		broadcast.GET("/:id/notifications/overdue-reminders", handlers.getOverdueReminderSettings)
		broadcast.PUT("/:id/notifications/overdue-reminders", handlers.saveOverdueReminderSettings)
		// Комбинированные настройки вкладки «Напоминания» — одним PUT без
		// промежуточного состояния «активные сохранились, просроченные нет».
		broadcast.GET("/:id/notifications/reminder-settings", handlers.getReminderSettings)
		broadcast.PUT("/:id/notifications/reminder-settings", handlers.saveReminderSettings)
		// Настройки авто-задачи на продление лицензии — тем же паттерном:
		// право (начальник области) проверяет сервис лицензий.
		broadcast.GET("/:id/notifications/license-task-settings", handlers.getLicenseTaskSettings)
		broadcast.PUT("/:id/notifications/license-task-settings", handlers.saveLicenseTaskSettings)
	}
}

func (h *Handler) getAll(c *gin.Context) {
	data, err := h.service.GetAll(c)
	if err != nil {
		response.SendError(c, err)
		return
	}
	response.SendData(c, data, len(data))
}

func (h *Handler) getByID(c *gin.Context) {
	strId := c.Param("id")
	id, err := uuid.Parse(strId)
	if err != nil {
		response.SendError(c, fmt.Errorf("%w: %v", models.ErrInvalidInput, err))
		return
	}

	data, err := h.service.GetByID(c, &models.GetRealmByIdDTO{ID: id})
	if err != nil {
		response.SendError(c, err)
		return
	}
	response.SendData(c, data)
}

func (h *Handler) create(c *gin.Context) {
	dto := &models.RealmDTO{}
	if err := c.BindJSON(dto); err != nil {
		response.SendError(c, err)
		return
	}

	if err := h.service.Create(c, dto); err != nil {
		response.SendError(c, err, dto)
		return
	}
	c.JSON(http.StatusCreated, response.IdResponse{Message: "Область создана"})
}

func (h *Handler) update(c *gin.Context) {
	dto := &models.RealmDTO{}
	if err := c.BindJSON(dto); err != nil {
		response.SendError(c, err)
		return
	}

	strId := c.Param("id")
	id, err := uuid.Parse(strId)
	if err != nil {
		response.SendError(c, fmt.Errorf("%w: %v", models.ErrInvalidInput, err))
		return
	}
	if id != dto.ID {
		response.SendError(c, fmt.Errorf("%w: %s", models.ErrInvalidInput, "id is not equal to dto.ID"))
		return
	}
	dto.ID = id

	if err := h.service.Update(c, dto); err != nil {
		response.SendError(c, err, dto)
		return
	}
	c.JSON(http.StatusOK, response.IdResponse{Message: "Область обновлена"})
}

func (h *Handler) delete(c *gin.Context) {
	strId := c.Param("id")
	id, err := uuid.Parse(strId)
	if err != nil {
		response.SendError(c, fmt.Errorf("%w: %v", models.ErrInvalidInput, err))
		return
	}

	if err := h.service.Delete(c, &models.DeleteRealmDTO{ID: id}); err != nil {
		response.SendError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) getMattermostSettings(c *gin.Context) {
	strId := c.Param("id")
	id, err := uuid.Parse(strId)
	if err != nil {
		response.SendError(c, fmt.Errorf("%w: %v", models.ErrInvalidInput, err))
		return
	}

	data, err := h.mattermost.GetSettings(c, id)
	if err != nil {
		if errors.Is(err, models.ErrNotFound) {
			response.SendData[*models.RealmMattermost](c, nil)
			return
		}
		response.SendError(c, err)
		return
	}
	response.SendData(c, data)
}

func (h *Handler) saveMattermostSettings(c *gin.Context) {
	strId := c.Param("id")
	id, err := uuid.Parse(strId)
	if err != nil {
		response.SendError(c, fmt.Errorf("%w: %v", models.ErrInvalidInput, err))
		return
	}

	dto := &models.RealmMattermostDTO{}
	if err := c.BindJSON(dto); err != nil {
		response.SendError(c, err)
		return
	}

	if err := h.mattermost.SaveSettings(c, id, dto); err != nil {
		response.SendError(c, err)
		return
	}
	c.JSON(http.StatusOK, response.IdResponse{Message: "Настройки Mattermost сохранены"})
}

func (h *Handler) deleteMattermostSettings(c *gin.Context) {
	strId := c.Param("id")
	id, err := uuid.Parse(strId)
	if err != nil {
		response.SendError(c, fmt.Errorf("%w: %v", models.ErrInvalidInput, err))
		return
	}

	if err := h.mattermost.DeleteSettings(c, id); err != nil {
		response.SendError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// syncMattermostUsers импортирует пользователей Mattermost в realm: сопоставляет их
// с системными и создаёт недостающих, чтобы их можно было выбирать заказчиками.
// Пустое тело означает синк всех пользователей сервера.
func (h *Handler) syncMattermostUsers(c *gin.Context) {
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

	result, err := h.mattermost.SyncRealmUsers(c, id, actor, nil)
	if err != nil {
		response.SendError(c, err)
		return
	}
	response.SendData(c, result)
}
