package authz

import (
	"context"
	"fmt"
	"strings"

	"github.com/Alexander272/IssueTrack/backend/internal/access"
	"github.com/Alexander272/IssueTrack/backend/internal/events"
	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/Alexander272/IssueTrack/backend/internal/repository/postgres"
	"github.com/Alexander272/IssueTrack/backend/internal/services/txmanager"
	"github.com/Alexander272/IssueTrack/backend/pkg/error_bot"
	"github.com/Alexander272/IssueTrack/backend/pkg/logger"
	"github.com/goccy/go-json"
	"github.com/google/uuid"
	"golang.org/x/sync/errgroup"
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

// Roles описывает сервис управления ролями.
type Roles interface {
	GetOne(ctx context.Context, req *models.GetRoleDTO) (*models.Role, error)
	GetAll(ctx context.Context, realmID *uuid.UUID) ([]*models.Role, error)
	GetIDBySlug(ctx context.Context, realmID uuid.UUID, slug string) (uuid.UUID, error)
	GetOneWithPermissions(ctx context.Context, req *models.GetRoleDTO) (*models.RoleWithPerms, error)
	GetWithStats(ctx context.Context, realmID *uuid.UUID) ([]*models.RoleWithStats, error)
	GetPermissionsGrouped(ctx context.Context, req *models.GetRoleDTO) ([]*models.RolePermissionsGrouped, error)
	IsExists(ctx context.Context, realmID uuid.UUID, roleName string) (bool, error)
	Create(ctx context.Context, dto *models.RoleDTO) error
	Update(ctx context.Context, dto *models.RoleDTO) error
	Delete(ctx context.Context, dto *models.DeleteRoleDTO) error
	AssignPermission(ctx context.Context, dto *models.RolePermissionDTO) error
	DeletePermission(ctx context.Context, dto *models.RolePermissionDTO) error
	SetPermissions(ctx context.Context, dto *models.SetPermissionsDTO) error
}

// GetOne возвращает роль по заданным параметрам запроса.
func (s *RoleService) GetOne(ctx context.Context, req *models.GetRoleDTO) (*models.Role, error) {
	data, err := s.repo.GetOne(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("failed to get role: %w", err)
	}
	return data, nil
}

// GetAll возвращает список ролей realm'а. realmID обязателен для вызовов из
// HTTP: без него отдавались роли всех областей.
func (s *RoleService) GetAll(ctx context.Context, realmID *uuid.UUID) ([]*models.Role, error) {
	data, err := s.repo.GetAll(ctx, realmID)
	if err != nil {
		return nil, fmt.Errorf("failed to get all roles: %w", err)
	}
	return data, nil
}

// GetIDBySlug возвращает идентификатор роли по её slug внутри realm'а.
func (s *RoleService) GetIDBySlug(ctx context.Context, realmID uuid.UUID, slug string) (uuid.UUID, error) {
	id, err := s.repo.GetIDBySlug(ctx, realmID, slug)
	if err != nil {
		return uuid.Nil, fmt.Errorf("failed to get role id by slug: %w", err)
	}
	return id, nil
}

// GetOneWithPermissions возвращает роль вместе с её наследуемыми ролями (прямыми потомками
// по иерархии: родитель включает потомка) и назначенными правами.
func (s *RoleService) GetOneWithPermissions(ctx context.Context, req *models.GetRoleDTO) (*models.RoleWithPerms, error) {
	data, err := s.GetOne(ctx, req)
	if err != nil {
		return nil, err
	}

	children, err := s.hierarchy.GetDirectChildren(ctx, &models.GetRolesInheritance{Roles: []string{data.Slug}})
	if err != nil {
		return nil, err
	}

	perms, err := s.GetPermissionsGrouped(ctx, req)
	if err != nil {
		return nil, err
	}

	res := &models.RoleWithPerms{
		Role:     *data,
		Inherits: children[data.Slug],
		Perms:    perms,
	}
	return res, nil
}

// GetWithStats возвращает все роли со статистикой: число потомков, назначенных пользователей и прав.
func (s *RoleService) GetWithStats(ctx context.Context, realmID *uuid.UUID) ([]*models.RoleWithStats, error) {
	roles, err := s.GetAll(ctx, realmID)
	if err != nil {
		return nil, err
	}

	roleIDs := make([]string, 0, len(roles))
	slugs := make([]string, 0, len(roles))
	for _, role := range roles {
		roleIDs = append(roleIDs, role.ID.String())
		slugs = append(slugs, role.Slug)
	}

	var (
		userCounts  map[string]int
		permsCounts map[string]models.PermsWithCount
		children    map[string][]string
		descendants map[string][]string
	)

	g, asyncCtx := errgroup.WithContext(ctx)

	g.Go(func() error {
		var err error
		children, err = s.hierarchy.GetDirectChildren(asyncCtx, &models.GetRolesInheritance{Roles: slugs})
		return err
	})
	g.Go(func() error {
		var err error
		descendants, err = s.hierarchy.GetRoleDescendants(asyncCtx, &models.GetRolesInheritance{Roles: slugs})
		return err
	})
	g.Go(func() error {
		var err error
		userCounts, err = s.repo.GetUserCount(asyncCtx, roleIDs)
		if err != nil {
			return fmt.Errorf("failed to get user count: %w", err)
		}
		return nil
	})

	if err := g.Wait(); err != nil {
		return nil, err
	}

	if len(descendants) > 0 {
		permsCounts, err = s.perms.CountForAll(ctx, descendants)
		if err != nil {
			return nil, err
		}
	}

	result := make([]*models.RoleWithStats, 0, len(roles))
	for _, r := range roles {
		result = append(result, &models.RoleWithStats{
			Role:       *r,
			Children:   children[r.Slug],
			UserCount:  userCounts[r.ID.String()],
			PermsCount: permsCounts[r.Slug],
		})
	}

	return result, nil
}

// GetPermissionsGrouped возвращает все права с отметками назначения и наследования для указанной роли, сгруппированные по ресурсам.
func (s *RoleService) GetPermissionsGrouped(ctx context.Context, req *models.GetRoleDTO) ([]*models.RolePermissionsGrouped, error) {
	allPerms, err := s.perms.GetAll(ctx)
	if err != nil {
		return nil, err
	}

	assigned, err := s.perms.GetRolePermissions(ctx, nil, req.ID)
	if err != nil {
		return nil, err
	}

	inherited, err := s.perms.GetInherited(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	logger.Debug("permissions", logger.IntAttr("assigned", len(assigned)), logger.IntAttr("inherited", len(inherited)))

	grouped := make(map[string][]*models.RolePermissionItem)
	for _, p := range allPerms {
		item := &models.RolePermissionItem{
			PermissionID: p.ID,
			Object:       p.Object,
			Action:       p.Action,
			IsAssigned:   assigned[p.ID],
			IsInherited:  inherited[p.ID],
		}
		grouped[p.Object] = append(grouped[p.Object], item)
	}

	result := make([]*models.RolePermissionsGrouped, 0, len(grouped))
	for group, resources := range grouped {
		res, _ := access.Reg.GetBySlug(access.ResourceSlug(group))
		result = append(result, &models.RolePermissionsGrouped{
			Group:     group,
			Title:     res.Name,
			Resources: resources,
		})
	}

	return result, nil
}

// IsExists проверяет, существует ли роль с указанным именем в realm'е.
func (s *RoleService) IsExists(ctx context.Context, realmID uuid.UUID, roleName string) (bool, error) {
	data, err := s.repo.IsExists(ctx, realmID, roleName)
	if err != nil {
		return false, fmt.Errorf("failed to check if role exists: %w", err)
	}
	return data, nil
}

// realmName возвращает имя realm по его ID для записи в аудит; при ошибке (например, realm уже удалён)
// без падения падает на строковое представление самого ID, чтобы событие аудита всё равно сформировалось.
func (s *RoleService) realmName(ctx context.Context, id uuid.UUID) string {
	realm, err := s.realms.GetByID(ctx, &models.GetRealmByIdDTO{ID: id})
	if err != nil {
		logger.Warn("failed to get realm name for audit", logger.StringAttr("realm_id", id.String()), logger.ErrAttr(err))
		return id.String()
	}
	return realm.Name
}

// Create создаёт роль с назначенными правами и наследованиями и публикует событие аудита.
func (s *RoleService) Create(ctx context.Context, dto *models.RoleDTO) error {
	if len(dto.Permissions) == 0 {
		return models.ErrInvalidInput
	}

	permIDs, err := parseUUIDs(dto.Permissions)
	if err != nil {
		return err
	}

	err = s.tm.WithinTransaction(ctx, func(tx postgres.Tx) error {
		err := s.repo.Create(ctx, tx, dto)
		if err != nil {
			return fmt.Errorf("failed to create role: %w", err)
		}

		inheritIDs := make([]uuid.UUID, 0, len(dto.Inherits))
		if len(dto.Inherits) > 0 {
			roleIDs, err := s.repo.GetIDsBySlugs(ctx, dto.RealmID, dto.Inherits)
			if err != nil {
				return fmt.Errorf("failed to get role IDs: %w", err)
			}
			for _, slug := range dto.Inherits {
				if id, ok := roleIDs[slug]; ok {
					inheritIDs = append(inheritIDs, id)
				} else {
					return fmt.Errorf("inherited role not found: %s", slug)
				}
			}

			if err := s.hierarchy.AddInheritances(ctx, tx, dto.RealmID, dto.ID, inheritIDs); err != nil {
				return fmt.Errorf("failed to add inheritances: %w", err)
			}
		}

		if err := s.repo.AssignPermissions(ctx, tx, dto.ID, permIDs); err != nil {
			return fmt.Errorf("failed to assign permissions: %w", err)
		}

		return nil
	})
	if err != nil {
		return err
	}

	entity := dto.Name
	newValues, marshalErr := json.Marshal(dto)
	if marshalErr != nil {
		error_bot.BestEffort("failed to marshal role new values after create", marshalErr,
			map[string]string{"role_id": dto.ID.String(), "role": entity})
	}
	s.eventBus.Notify(events.PolicyEvent{
		ChangedBy:     dto.Actor.ID,
		ChangedByName: dto.Actor.Name,
		Action:        "CREATE",
		EntityType:    "role",
		Entity:        &entity,
		EntityID:      &dto.ID,
		RealmID:       &dto.RealmID,
		RealmName:     s.realmName(ctx, dto.RealmID),
		NewValues:     newValues,
	})

	return nil
}

// Update обновляет данные роли, её наследования и права и публикует событие аудита.
func (s *RoleService) Update(ctx context.Context, dto *models.RoleDTO) error {
	// Загрузка ограничена realm'ом из dto: он подставлен хендлером из значения,
	// под которым Casbin разрешил запись. Роль чужого реалма даст ErrNotFound.
	realmID := dto.RealmID
	oldRole, err := s.GetOne(ctx, &models.GetRoleDTO{ID: dto.ID, RealmID: &realmID})
	if err != nil {
		return fmt.Errorf("failed to get role: %w", err)
	}

	if !oldRole.IsEditable {
		return fmt.Errorf("error while updating role %s: %w", dto.Name, models.ErrRoleNotEditable)
	}

	roleChange := false
	inheritChange := false
	permChange := false
	fieldsChanged := oldRole.Name != dto.Name || oldRole.Slug != dto.Slug || oldRole.Level != dto.Level || oldRole.Description != dto.Description
	if fieldsChanged {
		roleChange = true
	}

	var assigned map[uuid.UUID]bool
	var oldValues, newValues []byte

	err = s.tm.WithinTransaction(ctx, func(tx postgres.Tx) error {
		if err := s.repo.Update(ctx, tx, dto); err != nil {
			return fmt.Errorf("failed to update role: %w", err)
		}

		// Сравниваем с прямыми детьми (как их возвращает GetOneWithPermissions и отправляет форма),
		// а не со всеми потомками: диф по транзитивным элементам давал бы тихие no-op в
		// RemoveInheritances, который снимает только прямые связи.
		var currentInherits map[string][]string
		currentInherits, err = s.hierarchy.GetDirectChildren(ctx, &models.GetRolesInheritance{Roles: []string{dto.Slug}})
		if err != nil {
			return fmt.Errorf("failed to get current inherits: %w", err)
		}

		currentSlugs := currentInherits[dto.Slug]
		toAdd := make([]string, 0, len(dto.Inherits))
		toRemove := make([]string, 0, len(currentSlugs))

		currentMap := make(map[string]bool)
		for _, s := range currentSlugs {
			currentMap[s] = true
		}

		newMap := make(map[string]bool)
		for _, s := range dto.Inherits {
			newMap[s] = true
		}

		for _, s := range dto.Inherits {
			if !currentMap[s] {
				toAdd = append(toAdd, s)
			}
		}
		for _, s := range currentSlugs {
			if !newMap[s] {
				toRemove = append(toRemove, s)
			}
		}

		if len(toAdd) > 0 || len(toRemove) > 0 {
			inheritChange = true
		}

		// Пустой dto.Inherits (сняли все наследования в форме) обязан удалять текущих детей —
		// поэтому блок не гейтится по len(Inherits), иначе очистка молча не применялась бы.
		if len(toAdd) > 0 {
			addIDs, err := s.repo.GetIDsBySlugs(ctx, dto.RealmID, toAdd)
			if err != nil {
				return fmt.Errorf("failed to get role IDs: %w", err)
			}
			inheritIDs := make([]uuid.UUID, 0, len(toAdd))
			for _, s := range toAdd {
				id, ok := addIDs[s]
				if !ok {
					return fmt.Errorf("inherited role not found: %s", s)
				}
				inheritIDs = append(inheritIDs, id)
			}

			logger.Debug("inheritances",
				logger.IntAttr("count", len(inheritIDs)),
				logger.StringAttr("role", dto.ID.String()),
				logger.StringAttr("parents", strings.Join(dto.Inherits, ", ")))

			if err := s.hierarchy.AddInheritances(ctx, tx, dto.RealmID, dto.ID, inheritIDs); err != nil {
				return err
			}
		}

		if len(toRemove) > 0 {
			removeIDs, err := s.repo.GetIDsBySlugs(ctx, dto.RealmID, toRemove)
			if err != nil {
				return fmt.Errorf("failed to get role IDs: %w", err)
			}
			childIDs := make([]uuid.UUID, 0, len(toRemove))
			for _, s := range toRemove {
				id, ok := removeIDs[s]
				if !ok {
					return fmt.Errorf("inherited role not found for removal: %s", s)
				}
				childIDs = append(childIDs, id)
			}
			if err := s.hierarchy.RemoveInheritances(ctx, tx, dto.ID, childIDs); err != nil {
				return err
			}
		}

		if dto.Permissions != nil { // nil = не менять, пустой слайс = очистить
			permChange = true

			assigned, err = s.perms.GetRolePermissions(ctx, tx, dto.ID)
			if err != nil {
				return err
			}

			permIDs, err := parseUUIDs(dto.Permissions)
			if err != nil {
				return err
			}
			if err := s.perms.ReplacePermissions(ctx, tx, dto.ID, permIDs); err != nil {
				return err
			}
		}

		oldMap := make(map[string]any)
		newM := make(map[string]any)
		if roleChange {
			oldMap["name"] = oldRole.Name
			oldMap["slug"] = oldRole.Slug
			oldMap["level"] = oldRole.Level
			oldMap["description"] = oldRole.Description

			newM["name"] = dto.Name
			newM["slug"] = dto.Slug
			newM["level"] = dto.Level
			newM["description"] = dto.Description
		}
		if inheritChange {
			oldMap["inherits"] = currentInherits
			newM["inherits"] = dto.Inherits
		}
		if permChange {
			perms := make([]string, 0, len(assigned))
			for p := range assigned {
				perms = append(perms, p.String())
			}
			oldMap["permissions"] = perms
			newM["permissions"] = dto.Permissions
		}

		oldValues, err = json.Marshal(oldMap)
		if err != nil {
			return fmt.Errorf("failed to marshal old values: %w", err)
		}
		newValues, err = json.Marshal(newM)
		if err != nil {
			return fmt.Errorf("failed to marshal new values: %w", err)
		}

		return nil
	})
	if err != nil {
		return err
	}

	entity := dto.Name
	s.eventBus.Notify(events.PolicyEvent{
		ChangedBy:     dto.Actor.ID,
		ChangedByName: dto.Actor.Name,
		Action:        "UPDATE",
		EntityType:    "role",
		Entity:        &entity,
		EntityID:      &dto.ID,
		RealmID:       &dto.RealmID,
		RealmName:     s.realmName(ctx, dto.RealmID),
		OldValues:     oldValues,
		NewValues:     newValues,
	})

	return nil
}

// Delete удаляет роль, если она не системная и не защищена от редактирования, и публикует событие аудита.
func (s *RoleService) Delete(ctx context.Context, dto *models.DeleteRoleDTO) error {
	role, err := s.repo.GetOne(ctx, &models.GetRoleDTO{ID: dto.ID, RealmID: dto.RealmID})
	if err != nil {
		return fmt.Errorf("failed to get role: %w", err)
	}

	if role.IsSystem || !role.IsEditable {
		return models.ErrReservedRole
	}

	oldValues, err := json.Marshal(role)
	if err != nil {
		return fmt.Errorf("failed to marshal old values: %w", err)
	}

	err = s.tm.WithinTransaction(ctx, func(tx postgres.Tx) error {
		return s.repo.Delete(ctx, tx, dto)
	})
	if err != nil {
		return fmt.Errorf("failed to delete role: %w", err)
	}

	entity := role.Name
	realmID, parseErr := uuid.Parse(role.Realm)
	if parseErr != nil {
		error_bot.BestEffort("failed to parse realm id after role delete", parseErr,
			map[string]string{"role_id": role.ID.String(), "role": entity, "realm": role.Realm})
	}
	s.eventBus.Notify(events.PolicyEvent{
		ChangedBy:     dto.Actor.ID,
		ChangedByName: dto.Actor.Name,
		Action:        "DELETE",
		EntityType:    "role",
		Entity:        &entity,
		EntityID:      &dto.ID,
		RealmID:       &realmID,
		RealmName:     s.realmName(ctx, realmID),
		OldValues:     oldValues,
	})

	return nil
}

// AssignPermission назначает право роли.
func (s *RoleService) AssignPermission(ctx context.Context, dto *models.RolePermissionDTO) error {
	return s.tm.WithinTransaction(ctx, func(tx postgres.Tx) error {
		err := s.repo.AssignPermission(ctx, tx, dto)
		if err != nil {
			return fmt.Errorf("failed to assign permission: %w", err)
		}
		return nil
	})
}

// DeletePermission отзывает право у роли.
func (s *RoleService) DeletePermission(ctx context.Context, dto *models.RolePermissionDTO) error {
	return s.tm.WithinTransaction(ctx, func(tx postgres.Tx) error {
		err := s.repo.DeletePermission(ctx, tx, dto)
		if err != nil {
			return fmt.Errorf("failed to delete permission: %w", err)
		}
		return nil
	})
}

// SetPermissions заменяет набор прав роли, указанной по идентификатору, новым списком.
//
// Роль обязана принадлежать realm'у, под которым запрос авторизован: без этой
// проверки можно было бы выдать права роли чужого реалма (в т.ч. своей — realm-wide
// category:write превращает в начальника области).
//
// Права неприкасаемой роли менять нельзя, но это НЕ то же, что системная роль:
// is_system запрещает удаление (проверка живёт и здесь, и в Delete), а
// is_editable=false — любую правку, и такой флаг имеет только root. Системные, но
// редактируемые роли (chief/admin/user) правятся как обычные.
func (s *RoleService) SetPermissions(ctx context.Context, dto *models.SetPermissionsDTO) error {
	role, err := s.repo.GetOne(ctx, &models.GetRoleDTO{ID: dto.RoleID, RealmID: dto.RealmID})
	if err != nil {
		return fmt.Errorf("failed to get role: %w", err)
	}

	if !role.IsEditable {
		return models.ErrRoleNotEditable
	}

	perms, err := parseUUIDs(dto.PermissionIDs)
	if err != nil {
		return err
	}

	return s.tm.WithinTransaction(ctx, func(tx postgres.Tx) error {
		if err := s.perms.ReplacePermissions(ctx, tx, dto.RoleID, perms); err != nil {
			return fmt.Errorf("failed to replace permissions: %w", err)
		}
		return nil
	})
}
