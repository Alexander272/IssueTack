package licenses

import (
	"context"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/Alexander272/IssueTrack/backend/internal/services/txmanager"
	"github.com/google/uuid"
)

// LicenseAttachments — срез AttachmentService для каскадной чистки вложений
// при удалении лицензии (DeleteByEntity внутри транзакции, файлы — после коммита).
type LicenseAttachments interface {
	DeleteByEntity(ctx context.Context, tx repository.Tx, entityType string, entityID uuid.UUID) error
	RemoveEntityDir(entityType string, entityID uuid.UUID)
}

// LicenseService — сервис учёта лицензий: сами лицензии, выдачи мест,
// настройки авто-задачи на продление и её запуск.
type LicenseService struct {
	repo        repository.Licenses
	tm          txmanager.Manager
	tickets     TicketCreator
	categories  LicenseCategories
	users       LicenseUsers
	equipment   LicenseEquipment
	access      LicenseAccessChecker
	policies    LicensePolicyChecker
	logs        LicenseActivityLog
	attachments LicenseAttachments
}

// LicenseDeps — зависимости сервиса лицензий.
type LicenseDeps struct {
	Repo        repository.Licenses
	TxManager   txmanager.Manager
	Tickets     TicketCreator
	Categories  LicenseCategories
	Users       LicenseUsers
	Equipment   LicenseEquipment
	Access      LicenseAccessChecker
	Policies    LicensePolicyChecker
	Logs        LicenseActivityLog
	Attachments LicenseAttachments
}

func NewLicenseService(deps *LicenseDeps) *LicenseService {
	return &LicenseService{
		repo:        deps.Repo,
		tm:          deps.TxManager,
		tickets:     deps.Tickets,
		categories:  deps.Categories,
		users:       deps.Users,
		equipment:   deps.Equipment,
		access:      deps.Access,
		policies:    deps.Policies,
		logs:        deps.Logs,
		attachments: deps.Attachments,
	}
}

// TicketCreator — минимальный интерфейс создания заявки: задачу на продление
// создаёт сам TicketService (проверка прав, журнал, уведомления).
type TicketCreator interface {
	Create(ctx context.Context, dto *models.TicketDTO) error
}

// LicenseCategories — узкий срез каталога для валидации категории настроек
// и сборки заявки на продление.
type LicenseCategories interface {
	GetByID(ctx context.Context, req *models.GetCategoryByIdDTO) (*models.Category, error)
}

// LicenseUsers — узкий срез пользователей: проверка держателя выдачи и
// человекочитаемое имя автора заявки.
type LicenseUsers interface {
	GetByID(ctx context.Context, id uuid.UUID) (*models.UserData, error)
}

// LicenseEquipment — узкий срез оборудования для привязки выдачи к единице.
type LicenseEquipment interface {
	GetByID(ctx context.Context, req *models.GetEquipmentByIdDTO) (*models.Equipment, error)
}

// LicenseAccessChecker — начальник области (настройки задач меняет supervisor).
type LicenseAccessChecker interface {
	IsRealmSupervisor(ctx context.Context, userID uuid.UUID, realm string) (bool, error)
}

// LicensePolicyChecker — проверка license:write для видимости ключа лицензии.
type LicensePolicyChecker interface {
	Enforce(sub, dom, obj, act string) (bool, error)
}

// LicenseActivityLog — журнал активности (записи в той же транзакции).
type LicenseActivityLog interface {
	Create(ctx context.Context, tx repository.Tx, dto []*models.ActivityLogDTO) error
}

// Licenses — интерфейс сервиса лицензий.
type Licenses interface {
	Get(ctx context.Context, actorID uuid.UUID, filter *models.LicenseFilter) ([]*models.License, int, error)
	GetByID(ctx context.Context, actorID uuid.UUID, req *models.GetLicenseByIdDTO) (*models.License, error)
	Create(ctx context.Context, dto *models.LicenseDTO) (*models.License, error)
	Update(ctx context.Context, dto *models.LicenseDTO) (*models.License, error)
	Delete(ctx context.Context, dto *models.DelLicenseDTO) error
	// GetStats — фасетные счётчики реестра по фильтру без самого фасета (с учётом скоупа актора).
	GetStats(ctx context.Context, actorID uuid.UUID, filter *models.LicenseFilter) (*models.LicenseStats, error)
	// GetHints — distinct вендоры/версии реалма для freeSolo-подсказок формы.
	GetHints(ctx context.Context, realmID uuid.UUID) (*models.LicenseHints, error)
	// GetHolders — держатели с открытыми выдачами лицензий (сотрудники и устройства) для фильтров реестра, со скоупом актора.
	GetHolders(ctx context.Context, actorID uuid.UUID, realmID uuid.UUID) (*models.LicenseHolders, error)

	// Категории лицензий: список — всем с license:read, мутации — только
	// начальнику реалма (supervisor, как настройки авто-задачи).
	GetCategories(ctx context.Context, realmID uuid.UUID) ([]*models.LicenseCategory, error)
	CreateCategory(ctx context.Context, actorID uuid.UUID, dto *models.LicenseCategoryDTO) (*models.LicenseCategory, error)
	UpdateCategory(ctx context.Context, actorID uuid.UUID, dto *models.LicenseCategoryDTO) (*models.LicenseCategory, error)
	DeleteCategory(ctx context.Context, actorID, realmID, id uuid.UUID) error

	// Доступ по категориям лицензий: список грантов и мутации грантов —
	// мутации только начальник реалма (supervisor, как категории).
	ListCategoryAccess(ctx context.Context, actorID uuid.UUID, realmID uuid.UUID) ([]*models.LicenseCategoryAccess, error)
	SetCategoryAccess(ctx context.Context, actorID uuid.UUID, dto *models.LicenseCategoryAccessDTO) (*models.LicenseCategoryAccess, error)
	DeleteCategoryAccess(ctx context.Context, actorID uuid.UUID, realmID uuid.UUID, id uuid.UUID) error

	Assign(ctx context.Context, dto *models.AssignLicenseDTO) ([]*models.LicenseAssignment, error)
	ReturnAssignment(ctx context.Context, dto *models.ReturnLicenseDTO) error
	// TransferAssignment переносит лицензию другому держателю: прежняя выдача
	// закрывается, новая ссылается на неё (transferred_from_id).
	TransferAssignment(ctx context.Context, dto *models.TransferLicenseDTO) (*models.LicenseAssignment, error)
	// LinkHolder привязывает свободную выдачу к сотруднику/оборудованию.
	LinkHolder(ctx context.Context, dto *models.LinkLicenseHolderDTO) error
	// SplitAssignment разбивает свободную выдачу на несколько частей.
	SplitAssignment(ctx context.Context, dto *models.SplitLicenseAssignmentDTO) ([]*models.LicenseAssignment, error)
	GetAssignments(ctx context.Context, realmID, licenseID uuid.UUID) ([]*models.LicenseAssignment, error)
	// GetKeyHistory — история смены ключа при продлении; без license:write
	// ключи маскируются сервисом.
	GetKeyHistory(ctx context.Context, actorID, realmID, licenseID uuid.UUID) ([]*models.LicenseKeyHistory, error)
	// LogKeyReveal фиксирует в журнале факт раскрытия секрета (ключ/пароль)
	// пользователем; само значение в журнал не попадает.
	LogKeyReveal(ctx context.Context, dto *models.LogKeyRevealDTO) error

	GetTaskSettings(ctx context.Context, actorID, realmID uuid.UUID) (*models.LicenseTaskSettings, error)
	SaveTaskSettings(ctx context.Context, actorID, realmID uuid.UUID, dto *models.LicenseTaskSettingsDTO) (*models.LicenseTaskSettings, error)

	// ProcessExpiring создаёт авто-задачи на продление по включённым настройкам реалмов.
	ProcessExpiring(ctx context.Context) error
	// ManualRun создаёт задачу на продление вручную из карточки лицензии.
	ManualRun(ctx context.Context, dto *models.ManualLicenseRenewalDTO) error
	GetRenewalTasks(ctx context.Context, realmID, licenseID uuid.UUID) ([]*models.LicenseRenewalTask, error)
}

var _ Licenses = (*LicenseService)(nil)
