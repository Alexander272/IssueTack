package postgres

import (
	"database/sql"
	"fmt"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository/postgres/pq_models"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func scanUserRows(rows pgx.Rows) ([]*pq_models.User, error) {
	var result []*pq_models.User
	for rows.Next() {
		item := &pq_models.User{}
		if err := rows.Scan(
			&item.Id, &item.Username, &item.Email, &item.FirstName, &item.LastName, &item.CreatedAt,
			&item.MattermostID,
			&item.UserIsActive, &item.UserIsSystem, &item.UserSource,
			&item.SiteId,
			&item.DepartmentId,
			&item.DepartmentName,
			&item.DepartmentAbbreviation,
			&item.InternalNumber,
			&item.UserRealmId, &item.IsActive,
			&item.RoleId, &item.RoleName, &item.RoleDescription, &item.RoleLevel,
			&item.RoleIsActive, &item.RoleIsEditable, &item.RoleSlug,
			&item.RealmId, &item.RealmName, &item.RealmDescription, &item.RealmIsActive,
			&item.RealmCreatedAt,
		); err != nil {
			return nil, MapError(fmt.Errorf("scan row error: %w", err))
		}
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		return nil, MapError(fmt.Errorf("rows iteration error: %w", err))
	}
	return result, nil
}

// mapMattermostID превращает nullable-колонку mattermost_id в *string, нормализуя пустое
// значение к nil (пустая строка и отсутствие значения считаются «нет привязки»).
func mapMattermostID(id sql.NullString) *string {
	if !id.Valid || id.String == "" {
		return nil
	}
	value := id.String
	return &value
}

// mapUserSource нормализует колонку source: пустое и NULL-значение (строки,
// созданные до миграции) считаются каноническим источником 'keycloak'.
// Любое другое неизвестное значение тоже схлопывается в 'keycloak' — при
// отключённом CHECK это единственный безопасный вариант: неизвестное значение
// не равно 'mattermost', а значит пользователь остался бы удаляемым вместе
// со своими заявками.
func mapUserSource(source sql.NullString) models.UserSource {
	switch {
	case !source.Valid || source.String == "":
		return models.UserSourceKeycloak
	case source.String == string(models.UserSourceMattermost):
		return models.UserSourceMattermost
	default:
		return models.UserSourceKeycloak
	}
}

func mapUsersData(rows []*pq_models.User) ([]*models.UserData, error) {
	result := make([]*models.UserData, 0, 10)
	userIndex := make(map[string]int)

	for _, u := range rows {
		if !u.UserRealmId.Valid {
			if _, ok := userIndex[u.Id]; !ok {
				id, err := uuid.Parse(u.Id)
				if err != nil {
					return nil, fmt.Errorf("invalid user id %q: %w", u.Id, err)
				}
				result = append(result, &models.UserData{
					ID:                     id,
					Username:               u.Username,
					Email:                  u.Email,
					FirstName:              u.FirstName,
					LastName:               u.LastName,
					IsActive:               u.UserIsActive.Bool,
					IsSystem:               u.UserIsSystem.Bool,
					Source:                 mapUserSource(u.UserSource),
					SiteID:                 mapMattermostID(u.SiteId),
					DepartmentID:           mapMattermostID(u.DepartmentId),
					DepartmentName:         u.DepartmentName.String,
					DepartmentAbbreviation: u.DepartmentAbbreviation.String,
					InternalNumber:         u.InternalNumber.String,
					CreatedAt:              u.CreatedAt,
					MattermostID:           mapMattermostID(u.MattermostID),
					Realms:                 []*models.UserRealm{},
				})
				userIndex[u.Id] = len(result) - 1
			}
			continue
		}

		var role *models.Role
		if u.RoleId.Valid {
			roleID, err := uuid.Parse(u.RoleId.String)
			if err != nil {
				return nil, fmt.Errorf("invalid role id %q: %w", u.RoleId.String, err)
			}
			role = &models.Role{
				ID:          roleID,
				Slug:        u.RoleSlug.String,
				Name:        u.RoleName.String,
				Description: u.RoleDescription.String,
				Level:       int(u.RoleLevel.Int64),
				IsActive:    u.RoleIsActive.Bool,
				IsEditable:  u.RoleIsEditable.Bool,
			}
		}

		var realm *models.Realm
		var realmID uuid.UUID
		if u.RealmId.Valid {
			var err error
			realmID, err = uuid.Parse(u.RealmId.String)
			if err != nil {
				return nil, fmt.Errorf("invalid realm id %q: %w", u.RealmId.String, err)
			}
			realm = &models.Realm{
				ID:          realmID,
				Name:        u.RealmName.String,
				Description: u.RealmDescription.String,
				IsActive:    u.RealmIsActive.Bool,
			}
		}

		userRealmID, err := uuid.Parse(u.UserRealmId.String)
		if err != nil {
			return nil, fmt.Errorf("invalid user realm id %q: %w", u.UserRealmId.String, err)
		}
		userRealm := &models.UserRealm{
			ID:        userRealmID,
			IsActive:  u.IsActive.Bool,
			CreatedAt: u.RealmCreatedAt.Time,
			Realm:     realm,
			Role:      role,
		}
		if u.RealmId.Valid {
			userRealm.RealmID = realmID
		}
		if u.RoleId.Valid {
			roleID, err := uuid.Parse(u.RoleId.String)
			if err != nil {
				return nil, fmt.Errorf("invalid role id %q: %w", u.RoleId.String, err)
			}
			userRealm.RoleID = roleID
		}

		if idx, ok := userIndex[u.Id]; ok {
			result[idx].Realms = append(result[idx].Realms, userRealm)
		} else {
			id, err := uuid.Parse(u.Id)
			if err != nil {
				return nil, fmt.Errorf("invalid user id %q: %w", u.Id, err)
			}
			result = append(result, &models.UserData{
				ID:                     id,
				Username:               u.Username,
				Email:                  u.Email,
				FirstName:              u.FirstName,
				LastName:               u.LastName,
				IsActive:               u.UserIsActive.Bool,
				IsSystem:               u.UserIsSystem.Bool,
				Source:                 mapUserSource(u.UserSource),
				SiteID:                 mapMattermostID(u.SiteId),
				DepartmentID:           mapMattermostID(u.DepartmentId),
				DepartmentName:         u.DepartmentName.String,
				DepartmentAbbreviation: u.DepartmentAbbreviation.String,
				InternalNumber:         u.InternalNumber.String,
				CreatedAt:              u.CreatedAt,
				MattermostID:           mapMattermostID(u.MattermostID),
				Realms:                 []*models.UserRealm{userRealm},
			})
			userIndex[u.Id] = len(result) - 1
		}
	}

	return result, nil
}

// normalizeUserSource подставляет канонический источник, если поле не задано:
// строка без source (синхронизация с Keycloak, ручное создание) считается keycloak.
func normalizeUserSource(source models.UserSource) models.UserSource {
	if source == "" {
		return models.UserSourceKeycloak
	}
	return source
}
