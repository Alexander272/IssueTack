package authz

import (
	"context"
	"fmt"

	"github.com/Alexander272/IssueTrack/backend/internal/events"
	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/Alexander272/IssueTrack/backend/pkg/error_bot"
	"github.com/goccy/go-json"
	"github.com/google/uuid"
)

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

	err = s.tm.WithinTransaction(ctx, func(tx repository.Tx) error {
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
	return s.tm.WithinTransaction(ctx, func(tx repository.Tx) error {
		err := s.repo.AssignPermission(ctx, tx, dto)
		if err != nil {
			return fmt.Errorf("failed to assign permission: %w", err)
		}
		return nil
	})
}

// DeletePermission отзывает право у роли.
func (s *RoleService) DeletePermission(ctx context.Context, dto *models.RolePermissionDTO) error {
	return s.tm.WithinTransaction(ctx, func(tx repository.Tx) error {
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

	return s.tm.WithinTransaction(ctx, func(tx repository.Tx) error {
		if err := s.perms.ReplacePermissions(ctx, tx, dto.RoleID, perms); err != nil {
			return fmt.Errorf("failed to replace permissions: %w", err)
		}
		return nil
	})
}
