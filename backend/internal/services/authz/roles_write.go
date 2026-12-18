package authz

import (
	"context"
	"fmt"
	"strings"

	"github.com/Alexander272/IssueTrack/backend/internal/events"
	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/Alexander272/IssueTrack/backend/pkg/error_bot"
	"github.com/Alexander272/IssueTrack/backend/pkg/logger"
	"github.com/goccy/go-json"
	"github.com/google/uuid"
)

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
	// Пустые permissions допустимы, если заданы наследования: права наследуются от родителей.
	if len(dto.Permissions) == 0 && len(dto.Inherits) == 0 {
		return models.ErrRoleRequiresPermissionOrInheritance
	}

	permIDs, err := parseUUIDs(dto.Permissions)
	if err != nil {
		return err
	}

	err = s.tm.WithinTransaction(ctx, func(tx repository.Tx) error {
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

	err = s.tm.WithinTransaction(ctx, func(tx repository.Tx) error {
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
