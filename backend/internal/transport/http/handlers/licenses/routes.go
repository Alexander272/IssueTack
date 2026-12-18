package licenses

import (
	"github.com/Alexander272/IssueTrack/backend/internal/access"
	licenseSvc "github.com/Alexander272/IssueTrack/backend/internal/services/licenses"
	"github.com/Alexander272/IssueTrack/backend/internal/services/tickets"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/middleware"
	"github.com/gin-gonic/gin"
)

// Deps — зависимости хендлеров лицензий.
type Deps struct {
	Service     licenseSvc.Licenses
	Importer    LicenseImporter
	Attachments tickets.Attachments
	MaxSize     int64
	Middleware  *middleware.Middleware
	// Timezone — часовой пояс организации (tickets.working_hours.timezone),
	// используется «сегодня» в экспорте лицензий.
	Timezone string
}

// Register собирает дерево маршрутов лицензий тремя явными группами прав
// (как оборудование): read — список/карточка/статистика/выдачи/задачи,
// write — CRUD, выдачи, ручной запуск задачи, delete — удаление.
func Register(api *gin.RouterGroup, deps Deps) {
	h := NewHandler(deps)

	read := api.Group("/licenses", deps.Middleware.CheckPermissions(access.Reg.R(access.ResourceLicense).Read()))
	write := read.Group("", deps.Middleware.CheckPermissions(access.Reg.R(access.ResourceLicense).Write()))
	del := write.Group("", deps.Middleware.CheckPermissions(access.Reg.R(access.ResourceLicense).Delete()))

	read.GET("", h.getAll)
	read.GET("/stats", h.getStats)
	read.GET("/hints", h.getHints)
	read.GET("/holders", h.getHolders)
	read.GET("/categories", h.getCategories)
	registerImport(read, write, h)
	registerAttachments(read, write, del, h)
	registerExport(read, h)
	read.GET("/:id", h.getByID)
	read.GET("/:id/assignments", h.getAssignments)
	read.GET("/:id/key-history", h.getKeyHistory)
	read.GET("/:id/renewal-tasks", h.getRenewalTasks)

	write.POST("/categories", h.createCategory)
	write.PUT("/categories/:id", h.updateCategory)
	write.DELETE("/categories/:id", h.deleteCategory)
	read.GET("/categories/access", h.listCategoryAccess)
	write.POST("/categories/access", h.setCategoryAccess)
	write.DELETE("/categories/access/:id", h.deleteCategoryAccess)
	write.POST("", h.create)
	write.PUT("/:id", h.update)
	write.POST("/:id/assign", h.assign)
	write.POST("/:id/assignments/:assignmentId/return", h.returnAssignment)
	write.POST("/:id/assignments/:assignmentId/transfer", h.transferAssignment)
	write.POST("/:id/assignments/:assignmentId/link-holder", h.linkHolder)
	write.POST("/:id/assignments/:assignmentId/split", h.splitAssignment)
	write.POST("/:id/renewal/run", h.manualRun)
	write.POST("/:id/key-reveal", h.logKeyReveal)

	del.DELETE("/:id", h.delete)
}
