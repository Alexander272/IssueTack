package authz

import (
	"fmt"

	"github.com/Alexander272/IssueTrack/backend/internal/events"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/Alexander272/IssueTrack/backend/internal/services/txmanager"
	"github.com/google/uuid"
)

// parseUUIDs конвертирует список строковых идентификаторов из входящего DTO в UUID.
// Ошибка при разборе любого элемента прерывает всю операцию, поэтому идемпотентность
// входа гарантируется на уровне валидации ранее (значит, некорректный id — это ошибка данных).
func parseUUIDs(ids []string) ([]uuid.UUID, error) {
	result := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		parsed, err := uuid.Parse(id)
		if err != nil {
			return nil, fmt.Errorf("failed to parse id %s: %w", id, err)
		}
		result = append(result, parsed)
	}
	return result, nil
}

// RoleService управляет ролями: их CRUD, назначением прав и наследованием.
type RoleService struct {
	repo      repository.Roles
	realms    repository.Realms
	hierarchy RoleHierarchy
	perms     Permissions
	eventBus  *events.PolicyEventManager
	tm        txmanager.Manager
}

// RoleDeps содержит зависимости для создания сервиса ролей.
type RoleDeps struct {
	Repo        repository.Roles
	Realms      repository.Realms
	Hierarchy   RoleHierarchy
	Permissions Permissions
	EventBus    *events.PolicyEventManager
	TM          txmanager.Manager
}

// NewRolesService создаёт сервис управления ролями.
func NewRolesService(deps *RoleDeps) *RoleService {
	return &RoleService{
		repo:      deps.Repo,
		realms:    deps.Realms,
		hierarchy: deps.Hierarchy,
		perms:     deps.Permissions,
		eventBus:  deps.EventBus,
		tm:        deps.TM,
	}
}
