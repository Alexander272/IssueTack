package handlers

import (
	"github.com/Alexander272/IssueTrack/backend/internal/config"
	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/services"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/http/handlers/activity_log"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/http/handlers/attachments"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/http/handlers/audit_log"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/http/handlers/auth"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/http/handlers/calendar"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/http/handlers/categories"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/http/handlers/category_groups"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/http/handlers/checklists"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/http/handlers/comments"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/http/handlers/departments"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/http/handlers/equipment"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/http/handlers/favorites"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/http/handlers/groups"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/http/handlers/licenses"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/http/handlers/mattermost"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/http/handlers/notifications"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/http/handlers/permissions"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/http/handlers/realms"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/http/handlers/roles"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/http/handlers/search"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/http/handlers/sites"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/http/handlers/statistics"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/http/handlers/subtasks"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/http/handlers/tickets"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/http/handlers/users"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/middleware"
	"github.com/Alexander272/IssueTrack/backend/pkg/logger"
	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"
)

type Handler struct {
	services   *services.Services
	conf       *config.Config
	middleware *middleware.Middleware
}

type Deps struct {
	Services   *services.Services
	Conf       *config.Config
	Middleware *middleware.Middleware
}

func NewHandler(deps *Deps) *Handler {
	return &Handler{
		services:   deps.Services,
		conf:       deps.Conf,
		middleware: deps.Middleware,
	}
}

func (h *Handler) Init(group *gin.RouterGroup) {
	v1 := group.Group("/v1")

	if v, ok := binding.Validator.Engine().(*validator.Validate); ok {
		err := v.RegisterValidation("enum", models.UniversalEnumValidator)
		if err != nil {
			logger.Error("register enum validator", logger.ErrAttr(err))
		}
	}

	auth.Register(v1, auth.Deps{Service: h.services.Session, Middleware: h.middleware, Auth: h.conf.Auth})
	secure := v1.Group("", h.middleware.VerifyToken)

	tickets.Register(secure, h.services.Tickets, h.middleware)
	statistics.Register(secure, h.services.Statistics, h.services.EntityStats, h.middleware)
	subtasks.Register(secure, h.services.Subtasks, h.middleware)
	attachments.Register(secure, h.services.Attachments, h.services.Tickets, h.conf.FileServer.MaxSize, h.middleware)
	checklists.Register(secure, h.services.Checklists)
	search.Register(secure, h.services.GlobalSearch)
	comments.Register(secure, h.services.Comments, h.conf.FileServer.MaxSize, h.middleware)

	groups.Register(secure, h.services.Groups, h.middleware)
	categories.Register(secure, h.services.Categories, h.services.CategoryModifiers, h.middleware)
	category_groups.Register(secure, h.services.CategoryGroups, h.middleware)
	sites.Register(secure, h.services.Sites, h.middleware)
	departments.Register(secure, h.services.Departments, h.middleware)
	equipment.Register(secure, equipment.Deps{
		Service:        h.services.Equipment,
		Importer:       h.services.EquipmentImport,
		MaxSize:        h.conf.FileServer.MaxSize,
		Middleware:     h.middleware,
		PeriodicTasks:  h.services.EquipmentPeriodicTasks,
		OperationTasks: h.services.EquipmentOperationTasks,
		Attachments:    h.services.Attachments,
	})
	licenses.Register(secure, licenses.Deps{
		Service:     h.services.Licenses,
		Importer:    h.services.LicenseImport,
		Attachments: h.services.Attachments,
		MaxSize:     h.conf.FileServer.MaxSize,
		Middleware:  h.middleware,
		Timezone:    h.conf.Tickets.WorkingHours.Timezone,
	})

	permissions.Register(secure, h.services.Permissions, h.middleware)
	roles.Register(secure, h.services.Roles, h.middleware)
	realms.Register(secure, realms.Deps{
		Service:       h.services.Realms,
		Mattermost:    h.services.Mattermost,
		Notifications: h.services.Notifications,
		Licenses:      h.services.Licenses,
		MaxSize:       h.conf.FileServer.MaxSize,
		Middleware:    h.middleware,
	})
	users.Register(secure, h.services.Users, h.services.Session, h.middleware)

	notifications.Register(secure, h.services.Notifications, h.middleware)
	favorites.Register(secure, h.services.TicketFavorites, h.middleware)
	activity_log.Register(secure, h.services.ActivityLog, h.middleware)
	audit_log.Register(secure, h.services.AuditLogs, h.middleware)
	calendar.Register(secure, h.services.Calendar, h.middleware)

	mattermost.Register(v1, h.services.Mattermost, h.conf.Mattermost)
}
