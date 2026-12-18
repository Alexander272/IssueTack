package users

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/Alexander272/IssueTrack/backend/internal/access"
	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/models/response"
	"github.com/Alexander272/IssueTrack/backend/internal/services/authz"
	"github.com/Alexander272/IssueTrack/backend/internal/services/users"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/http/utils"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/middleware"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type Handler struct {
	service users.Users
	session authz.Session
}

func NewHandler(service users.Users, session authz.Session) *Handler {
	return &Handler{
		service: service,
		session: session,
	}
}

func Register(api *gin.RouterGroup, svc users.Users, session authz.Session, middleware *middleware.Middleware) {
	handler := NewHandler(svc, session)

	users := api.Group("/users", middleware.CheckPermissions(access.Reg.R(access.ResourceUser).Read()))
	{
		users.GET("/by-realm", handler.getByRealm)
		users.GET("/me/capabilities", handler.getCapabilities)
		users.GET("/department/import/template", handler.importUserDepartmentsTemplate)
		users.GET("/:id", handler.getByID)

		users.Use(middleware.CheckPermissions(access.Reg.R(access.ResourceUser).Write()))
		users.GET("", handler.getAll)
		users.POST("/sync", handler.sync)
		// Статический сегмент /department обязан быть раньше PUT /:id, иначе Gin
		// разберёт его как идентификатор пользователя.
		users.POST("/department/import", handler.importUserDepartments)
		users.PUT("/department", handler.setDepartmentBulk)
		users.PUT("/:id", handler.updateAccount)
		users.PUT("/:id/department", handler.setDepartment)
	}
}

func (h *Handler) getAll(c *gin.Context) {
	// Глобальный список всех пользователей (ФИО, email, табельный номер) независимо
	// от realm: доступен только носителю users:write, а он выдаётся системному
	// администратору/root. Realm-скоуп — отдельная ручка GET /users/by-realm.
	data, err := h.service.GetAll(c, nil)
	if err != nil {
		response.SendError(c, err)
		return
	}
	response.SendData(c, data, len(data))
}

func (h *Handler) getByRealm(c *gin.Context) {
	membership := models.MembershipFilter(c.Query("membership"))

	realmID, ok := utils.RequireRealmUUID(c)
	if !ok {
		return
	}

	if membership == models.MembershipCustomers || membership == models.MembershipExecutors {
		data, err := h.service.GetByMembership(c, realmID, membership)
		if err != nil {
			response.SendError(c, err)
			return
		}
		response.SendData(c, data, len(data))
		return
	}

	data, err := h.service.GetAll(c, &realmID)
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

	data, err := h.service.GetByID(c, id)
	if err != nil {
		response.SendError(c, err)
		return
	}
	response.SendData(c, data)
}

func (h *Handler) sync(c *gin.Context) {
	actor := utils.GetActor(c)
	if actor == nil {
		return
	}

	// force снимает защиту от удаления пользователей, связанных с Mattermost: такие
	// удаления уносят их заявки (tickets.creator_id/owner_id — ON DELETE CASCADE),
	// поэтому по умолчанию синхронизация на них останавливается с SY001.
	if err := h.service.Sync(c, actor, syncForceRequested(c)); err != nil {
		response.SendError(c, err)
		return
	}
	c.JSON(http.StatusOK, response.IdResponse{Message: "Пользователи синхронизированы"})
}

// syncForceRequested разбирает query-параметр force: «1» и «true» (в любом регистре).
func syncForceRequested(c *gin.Context) bool {
	switch strings.ToLower(strings.TrimSpace(c.Query("force"))) {
	case "1", "true":
		return true
	default:
		return false
	}
}

func (h *Handler) updateAccount(c *gin.Context) {
	dto := &models.UpdateAccountDTO{}
	if err := utils.BindJSON(c, dto); err != nil {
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

	// Realm обязателен: Casbin подтвердил users:write в этой области, и именно по
	// ней сервис проверяет членство целевого пользователя и правит привязки ролей.
	// Без realm правка учётки была бы глобальной (любой пользователь системы).
	realmID, ok := utils.RequireRealmUUID(c)
	if !ok {
		response.SendError(c, err)
		return
	}
	dto.RealmID = realmID

	actor := utils.GetActor(c)
	if actor == nil {
		return
	}
	dto.Actor = actor

	if err := h.service.UpdateAccount(c, dto); err != nil {
		response.SendError(c, err, dto)
		return
	}
	c.JSON(http.StatusOK, response.IdResponse{Message: "Пользователь обновлен"})
}

// importUserDepartmentsTemplate отдаёт шаблон файла импорта (csv с примером строки).
func (h *Handler) importUserDepartmentsTemplate(c *gin.Context) {
	var buf bytes.Buffer
	// BOM — без него русский Excel открывает csv в кракозябрах.
	buf.Write([]byte{0xEF, 0xBB, 0xBF})
	writer := csv.NewWriter(&buf)
	writer.Comma = ';'
	if err := writer.Write([]string{"Email", "Отдел", "Площадка"}); err != nil {
		response.SendError(c, err)
		return
	}
	if err := writer.Write([]string{"ivanov@corp.local", "Бухгалтерия", "Главный офис"}); err != nil {
		response.SendError(c, err)
		return
	}
	if err := writer.Write([]string{"petrov@corp.local", "Бухгалтерия", "Главный офис"}); err != nil {
		response.SendError(c, err)
		return
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		response.SendError(c, err)
		return
	}
	c.Header("Content-Disposition", `attachment; filename="departments-import-template.csv"`)
	c.Data(http.StatusOK, "text/csv; charset=utf-8", buf.Bytes())
}

// importUserDepartments — импорт отделов из файла: отделы создаются при
// необходимости, сотрудники (email/логин/ФИО) назначаются в отделы.
func (h *Handler) importUserDepartments(c *gin.Context) {
	if c.Request.Body != nil {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, (5<<20)+(64<<10))
	}
	file, _, err := c.Request.FormFile("file")
	if err != nil {
		response.SendError(c, fmt.Errorf("%w: не удалось прочитать файл: %v", models.ErrInvalidInput, err))
		return
	}
	defer file.Close()

	data, err := io.ReadAll(file)
	if err != nil {
		response.SendError(c, fmt.Errorf("%w: не удалось прочитать файл: %v", models.ErrInvalidInput, err))
		return
	}
	result, err := h.service.ImportUserDepartments(c.Request.Context(), data)
	if err != nil {
		response.SendError(c, err)
		return
	}
	response.SendData(c, result)
}

// setDepartmentBulk массово назначает (или сбрасывает) отдел пользователям.
// Тело: {"userIds": ["<uuid>", ...], "departmentId": "<uuid|null>"}.
func (h *Handler) setDepartmentBulk(c *gin.Context) {
	dto := &models.BulkSetUserDepartmentDTO{}
	if err := utils.BindJSON(c, dto); err != nil {
		response.SendError(c, err)
		return
	}
	result, err := h.service.SetDepartmentForUsers(c.Request.Context(), dto)
	if err != nil {
		response.SendError(c, err, dto)
		return
	}
	response.SendData(c, result)
}

// setDepartment назначает (или сбрасывает) отдел пользователя.
// Тело: {"departmentId": "<uuid|null>"}.
func (h *Handler) setDepartment(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.SendError(c, fmt.Errorf("%w: %v", models.ErrInvalidInput, err))
		return
	}
	dto := &models.SetUserDepartmentDTO{UserID: id}
	if err := utils.BindJSON(c, dto); err != nil {
		response.SendError(c, err)
		return
	}
	if err := h.service.SetDepartment(c.Request.Context(), dto); err != nil {
		response.SendError(c, err, dto)
		return
	}
	c.JSON(http.StatusOK, response.IdResponse{Message: "Отдел пользователя обновлен"})
}

func (h *Handler) getCapabilities(c *gin.Context) {
	user := utils.GetUser(c)
	if user == nil {
		return
	}

	caps, err := h.session.GetAllCapabilities(c, user.ID)
	if err != nil {
		response.SendError(c, err)
		return
	}
	response.SendData(c, caps)
}
