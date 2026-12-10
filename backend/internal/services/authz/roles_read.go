package authz

import (
	"context"
	"fmt"

	"github.com/Alexander272/IssueTrack/backend/internal/access"
	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/pkg/logger"
	"github.com/google/uuid"
	"golang.org/x/sync/errgroup"
)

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
