package services

import (
	"context"
	"errors"
	"fmt"

	"github.com/Alexander272/IssueTrack/backend/internal/events"
	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository/postgres"
	"github.com/Alexander272/IssueTrack/backend/pkg/error_bot"
	"github.com/google/uuid"
)

// CreateSeveral создаёт несколько пользователей пакетно.
func (s *userService) CreateSeveral(ctx context.Context, tx postgres.Tx, dto []*models.UserDataDTO) error {
	if len(dto) == 0 {
		return nil
	}
	if err := s.repo.CreateSeveral(ctx, tx, dto); err != nil {
		return fmt.Errorf("failed to create few users. error: %w", err)
	}
	return nil
}

// ensureRealmMembership требует, чтобы пользователь состоял в авторизованном реалме.
//
// Пользователь — глобальная сущность (учётная запись общая для реалмов), поэтому
// users:write в «своём» realm не должен давать правку учётки сотрудника другой области:
// иначе запрос вида «realm=A + чужой uuid» менял ФИО, email и активность чужого
// пользователя. Пустой realm допускается только для внутренних вызовов без контекста.
func (s *userService) ensureRealmMembership(ctx context.Context, userID, realmID uuid.UUID) error {
	if realmID == uuid.Nil {
		return nil
	}
	if _, err := s.userRealm.GetByUserAndRealm(ctx, userID, realmID); err != nil {
		if errors.Is(err, models.ErrNotFound) {
			return models.ErrNotFound
		}
		return fmt.Errorf("failed to check user realm membership: %w", err)
	}
	return nil
}

// UpdateAccount обновляет учётную запись пользователя и его привязки к realm'ам, публикуя событие аудита.
func (s *userService) UpdateAccount(ctx context.Context, dto *models.UpdateAccountDTO) error {
	// Защита от кросс-реалмовой эскалации: users:write проверяется Casbin по домену
	// запроса (заголовок realm), поэтому менять привязки ролей можно только внутри
	// этого же realm. Попытка выставить/изменить/удалить привязку в другом realm
	// (включая пустой RealmID запроса) отклоняется.
	if len(dto.Realms) > 0 {
		if dto.RealmID == uuid.Nil {
			return fmt.Errorf("%w: привязки ролей задаются в рамках realm запроса", models.ErrPermissionDenied)
		}
		for _, r := range dto.Realms {
			if r.RealmID != dto.RealmID {
				return fmt.Errorf("%w: привязки ролей в другом realm изменять запрещено", models.ErrPermissionDenied)
			}
		}
	}

	candidate, err := s.GetByID(ctx, dto.ID)
	if err != nil {
		return err
	}

	var oldRealms []*models.UserRealm
	err = s.tm.WithinTransaction(ctx, func(tx postgres.Tx) error {
		var err error
		oldRealms, err = s.userRealm.GetByUserID(ctx, dto.ID)
		if err != nil {
			return fmt.Errorf("failed to get user realms: %w", err)
		}

		if err := s.repo.UpdateAccount(ctx, tx, dto); err != nil {
			return fmt.Errorf("failed to update user account: %w", err)
		}

		if len(dto.Realms) > 0 {
			created := []*models.UserRealmDTO{}
			updated := []*models.UserRealmDTO{}
			deleted := []*models.UserRealmDTO{}
			for _, r := range dto.Realms {
				if r.CreatedAt == "" {
					created = append(created, r)
				} else if r.RoleID != nil && *r.RoleID != uuid.Nil {
					updated = append(updated, r)
				} else {
					deleted = append(deleted, r)
				}
			}

			if err := s.userRealm.CreateSeveral(ctx, tx, created); err != nil {
				return fmt.Errorf("failed to create user realms: %w", err)
			}
			if err := s.userRealm.UpdateSeveral(ctx, tx, updated); err != nil {
				return fmt.Errorf("failed to update user realms: %w", err)
			}
			if err := s.userRealm.DeleteSeveral(ctx, tx, deleted); err != nil {
				return fmt.Errorf("failed to delete user realms: %w", err)
			}
		}

		return nil
	})

	if err != nil {
		return err
	}

	event := events.PolicyEvent{
		ChangedBy:     dto.Actor.ID,
		ChangedByName: dto.Actor.Name,
		Action:        "update_user",
		EntityType:    "users",
		Entity:        &candidate.Username,
		EntityID:      &dto.ID,
	}

	if err := event.SetOldValues(map[string]any{
		"isActive":       candidate.IsActive,
		"mattermostId":   candidate.MattermostID,
		"internalNumber": candidate.InternalNumber,
		"realms":         oldRealms,
	}); err != nil {
		error_bot.BestEffort("failed to set audit old values after update account", err, map[string]string{"user_id": dto.ID.String()})
	}

	if err := event.SetNewValues(map[string]any{
		"isActive":       dto.IsActive,
		"mattermostId":   dto.MattermostID,
		"internalNumber": dto.InternalNumber,
		"realms":         dto.Realms,
	}); err != nil {
		error_bot.BestEffort("failed to set audit new values after update account", err, map[string]string{"user_id": dto.ID.String()})
	}

	s.eventBus.Notify(event)

	return nil
}

// UpdateSeveral обновляет несколько пользователей пакетно.
func (s *userService) UpdateSeveral(ctx context.Context, tx postgres.Tx, dto []*models.UserDataDTO) error {
	if len(dto) == 0 {
		return nil
	}
	if err := s.repo.UpdateSeveral(ctx, tx, dto); err != nil {
		return fmt.Errorf("failed to update few users. error: %w", err)
	}
	return nil
}

// DeleteSeveral удаляет несколько пользователей по их идентификаторам.
func (s *userService) DeleteSeveral(ctx context.Context, tx postgres.Tx, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	if err := s.repo.DeleteSeveral(ctx, tx, ids); err != nil {
		return fmt.Errorf("failed to delete few users. error: %w", err)
	}
	return nil
}
