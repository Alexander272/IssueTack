package postgres

import (
	"context"
	"fmt"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type userRepo struct {
	db *pgxpool.Pool
	Transaction
}

func NewUserRepo(db *pgxpool.Pool, tr Transaction) *userRepo {
	return &userRepo{
		db:          db,
		Transaction: tr,
	}
}

type Users interface {
	LoadPolicy(ctx context.Context) ([]*models.UserRole, error)
	GetByID(ctx context.Context, id uuid.UUID) (*models.UserData, error)
	GetByLogin(ctx context.Context, login string) (*models.UserData, error)
	GetByMattermostID(ctx context.Context, mattermostID string) (*models.UserData, error)
	GetAll(ctx context.Context, realmID *uuid.UUID) ([]*models.UserData, error)
	GetByMembership(ctx context.Context, realmID uuid.UUID, membership models.MembershipFilter) ([]*models.UserData, error)
	// GetIDsWithTickets возвращает подмножество переданных id, у которых есть
	// хотя бы одна заявка (в качестве создателя или владельца). Нужно защите
	// Keycloak-синхронизации: удаление такого пользователя унесёт его заявки
	// (tickets.creator_id/owner_id объявлены ON DELETE CASCADE).
	GetIDsWithTickets(ctx context.Context, ids []uuid.UUID) ([]uuid.UUID, error)
	CreateSeveral(ctx context.Context, tx Tx, dto []*models.UserDataDTO) error
	Update(ctx context.Context, tx Tx, dto *models.UserDataDTO) error
	UpdateSeveral(ctx context.Context, tx Tx, dto []*models.UserDataDTO) error
	UpdateAccount(ctx context.Context, tx Tx, dto *models.UpdateAccountDTO) error
	UpdateMMAndSite(ctx context.Context, tx Tx, dto *models.UserDataDTO) error
	SetDepartmentForIDs(ctx context.Context, ids []uuid.UUID, departmentID *uuid.UUID) (int, error)
	// SetDepartment назначает (или сбрасывает при nil) отдел пользователя.
	SetDepartment(ctx context.Context, dto *models.SetUserDepartmentDTO) error
	DeleteSeveral(ctx context.Context, tx Tx, ids []uuid.UUID) error
}

func (r *userRepo) LoadPolicy(ctx context.Context) ([]*models.UserRole, error) {
	query := fmt.Sprintf(`SELECT u.id, r.slug, rl.id
		FROM %s u
		JOIN %s ur ON u.id = ur.user_id
		JOIN %s r ON ur.role_id = r.id
		JOIN %s rl ON ur.realm_id = rl.id
		WHERE u.is_active = true AND rl.is_active = true`,
		Tables.Users, Tables.UserRealms, Tables.Roles, Tables.Realms,
	)

	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	defer rows.Close()

	data := make([]*models.UserRole, 0, 50)
	for rows.Next() {
		item := &models.UserRole{}
		if err := rows.Scan(&item.UserID, &item.RoleName, &item.Realm); err != nil {
			return nil, MapError(fmt.Errorf("scan row error: %w", err))
		}
		data = append(data, item)
	}
	if err := rows.Err(); err != nil {
		return nil, MapError(fmt.Errorf("rows iteration error: %w", err))
	}

	return data, nil
}

func (r *userRepo) GetByID(ctx context.Context, id uuid.UUID) (*models.UserData, error) {
	query := fmt.Sprintf(`SELECT u.id, u.username, u.email, u.first_name, u.last_name, u.created_at,
			u.mattermost_id,
			u.is_active AS user_is_active,
			u.is_system AS user_is_system,
			u.source AS user_source,
			u.site_id AS user_site_id,
			u.department_id AS user_department_id,
			COALESCE((SELECT d.name FROM %s d WHERE d.id = u.department_id), '') AS department_name,
			COALESCE((SELECT d.abbreviation FROM %s d WHERE d.id = u.department_id), '') AS department_abbreviation,
			u.internal_number AS internal_number,
			ur.id AS ur_id, ur.is_active,
			r.id AS role_id, r.name AS role_name, r.description AS role_description, r.level AS role_level,
			r.is_active AS role_is_active, r.is_editable AS role_is_editable, r.slug AS role_slug,
			rl.id AS realm_id, rl.name AS realm_name, rl.description AS realm_description,
			rl.is_active AS realm_is_active,
			ur.created_at AS realm_created_at
		FROM %s u
		LEFT JOIN %s ur ON u.id = ur.user_id
		LEFT JOIN %s r ON ur.role_id = r.id
		LEFT JOIN %s rl ON ur.realm_id = rl.id
		WHERE u.id = $1`,
		Tables.Departments, Tables.Departments, Tables.Users, Tables.UserRealms, Tables.Roles, Tables.Realms,
	)

	rows, err := r.db.Query(ctx, query, id)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to get user by id: %w", err))
	}
	defer rows.Close()

	userRows, err := scanUserRows(rows)
	if err != nil {
		return nil, err
	}
	if len(userRows) == 0 {
		return nil, models.ErrNotFound
	}

	data, err := mapUsersData(userRows)
	if err != nil {
		return nil, err
	}
	return data[0], nil
}

func (r *userRepo) GetByLogin(ctx context.Context, login string) (*models.UserData, error) {
	query := fmt.Sprintf(`SELECT u.id, u.username, u.email, u.first_name, u.last_name, u.created_at,
			u.mattermost_id,
			u.is_active AS user_is_active,
			u.is_system AS user_is_system,
			u.source AS user_source,
			u.site_id AS user_site_id,
			u.department_id AS user_department_id,
			COALESCE((SELECT d.name FROM %s d WHERE d.id = u.department_id), '') AS department_name,
			COALESCE((SELECT d.abbreviation FROM %s d WHERE d.id = u.department_id), '') AS department_abbreviation,
			u.internal_number AS internal_number,
			ur.id AS ur_id, ur.is_active,
			r.id AS role_id, r.name AS role_name, r.description AS role_description, r.level AS role_level,
			r.is_active AS role_is_active, r.is_editable AS role_is_editable, r.slug AS role_slug,
			rl.id AS realm_id, rl.name AS realm_name, rl.description AS realm_description,
			rl.is_active AS realm_is_active,
			ur.created_at AS realm_created_at
		FROM %s u
		LEFT JOIN %s ur ON u.id = ur.user_id
		LEFT JOIN %s r ON ur.role_id = r.id
		LEFT JOIN %s rl ON ur.realm_id = rl.id
		WHERE u.username = $1 OR u.email = $1`,
		Tables.Departments, Tables.Departments, Tables.Users, Tables.UserRealms, Tables.Roles, Tables.Realms,
	)

	rows, err := r.db.Query(ctx, query, login)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to get user by login: %w", err))
	}
	defer rows.Close()

	userRows, err := scanUserRows(rows)
	if err != nil {
		return nil, err
	}
	if len(userRows) == 0 {
		return nil, models.ErrNotFound
	}

	data, err := mapUsersData(userRows)
	if err != nil {
		return nil, err
	}
	return data[0], nil
}

func (r *userRepo) GetByMattermostID(ctx context.Context, mattermostID string) (*models.UserData, error) {
	query := fmt.Sprintf(`SELECT u.id, u.username, u.email, u.first_name, u.last_name, u.created_at,
			u.mattermost_id,
			u.is_active AS user_is_active,
			u.is_system AS user_is_system,
			u.source AS user_source,
			u.site_id AS user_site_id,
			u.department_id AS user_department_id,
			COALESCE((SELECT d.name FROM %s d WHERE d.id = u.department_id), '') AS department_name,
			COALESCE((SELECT d.abbreviation FROM %s d WHERE d.id = u.department_id), '') AS department_abbreviation,
			u.internal_number AS internal_number,
			ur.id AS ur_id, ur.is_active,
			r.id AS role_id, r.name AS role_name, r.description AS role_description, r.level AS role_level,
			r.is_active AS role_is_active, r.is_editable AS role_is_editable, r.slug AS role_slug,
			rl.id AS realm_id, rl.name AS realm_name, rl.description AS realm_description,
			rl.is_active AS realm_is_active,
			ur.created_at AS realm_created_at
		FROM %s u
		LEFT JOIN %s ur ON u.id = ur.user_id
		LEFT JOIN %s r ON ur.role_id = r.id
		LEFT JOIN %s rl ON ur.realm_id = rl.id
		WHERE u.mattermost_id = $1 AND u.mattermost_id <> ''`,
		Tables.Departments, Tables.Departments, Tables.Users, Tables.UserRealms, Tables.Roles, Tables.Realms,
	)

	rows, err := r.db.Query(ctx, query, mattermostID)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to get user by mattermost id: %w", err))
	}
	defer rows.Close()

	userRows, err := scanUserRows(rows)
	if err != nil {
		return nil, err
	}
	if len(userRows) == 0 {
		return nil, models.ErrNotFound
	}

	data, err := mapUsersData(userRows)
	if err != nil {
		return nil, err
	}
	return data[0], nil
}

// GetAll возвращает пользователей (вне realm — всех, с realm — только его
// активных участников). Realm-выборка питает селекты заказчика/исполнителя,
// поэтому неактивные учётные записи и неактивное членство в realm в неё не
// попадают. Глобальный список (realmID == nil) остаётся полным: он нужен
// администратору, чтобы видеть и включать отключённых пользователей.
// Порядок — по фамилии, затем имени и username, как в GetByMembership.
func (r *userRepo) GetAll(ctx context.Context, realmID *uuid.UUID) ([]*models.UserData, error) {
	baseQuery := fmt.Sprintf(`SELECT u.id, u.username, u.email, u.first_name, u.last_name, u.created_at,
			u.mattermost_id,
			u.is_active AS user_is_active,
			u.is_system AS user_is_system,
			u.source AS user_source,
			u.site_id AS user_site_id,
			u.department_id AS user_department_id,
			COALESCE((SELECT d.name FROM %s d WHERE d.id = u.department_id), '') AS department_name,
			COALESCE((SELECT d.abbreviation FROM %s d WHERE d.id = u.department_id), '') AS department_abbreviation,
			u.internal_number AS internal_number,
			ur.id AS ur_id, ur.is_active,
			r.id AS role_id, r.name AS role_name, r.description AS role_description, r.level AS role_level,
			r.is_active AS role_is_active, r.is_editable AS role_is_editable, r.slug AS role_slug,
			rl.id AS realm_id, rl.name AS realm_name, rl.description AS realm_description,
			rl.is_active AS realm_is_active,
			ur.created_at AS realm_created_at
		FROM %s u
		LEFT JOIN %s ur ON u.id = ur.user_id
		LEFT JOIN %s r ON ur.role_id = r.id
		LEFT JOIN %s rl ON ur.realm_id = rl.id`,
		Tables.Departments, Tables.Departments, Tables.Users, Tables.UserRealms, Tables.Roles, Tables.Realms,
	)

	var query string
	var args []any

	if realmID != nil {
		query = baseQuery + ` WHERE ur.realm_id = $1 AND u.is_active = true AND ur.is_active = true ORDER BY NULLIF(u.last_name, ''), u.first_name, u.username, rl.name`
		args = []any{*realmID}
	} else {
		query = baseQuery + ` ORDER BY NULLIF(u.last_name, ''), u.first_name, u.username, rl.name`
	}

	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to get all users: %w", err))
	}
	defer rows.Close()

	userRows, err := scanUserRows(rows)
	if err != nil {
		return nil, err
	}

	data, err := mapUsersData(userRows)
	if err != nil {
		return nil, err
	}
	return data, nil
}

// GetByMembership возвращает активных пользователей realm, отфильтрованных по
// членству в группах: MembershipCustomers — пользователи вне всех групп
// («заказчики»), MembershipExecutors — пользователи хотя бы в одной группе
// («исполнители»). Как и realm-ветка GetAll, список питает селекты и потому
// исключает отключённые учётные записи и неактивное членство в realm.
// Оба списка селектов («Заявитель»/«Заказчик»/«Исполнитель») идут по порядку SQL:
// по фамилии, затем имени и username; пользователь без фамилии — в конец списка.
func (r *userRepo) GetByMembership(ctx context.Context, realmID uuid.UUID, membership models.MembershipFilter) ([]*models.UserData, error) {
	// 1. Динамически формируем условие фильтрации по группам
	var groupCondition string
	switch membership {
	case models.MembershipCustomers:
		groupCondition = fmt.Sprintf("AND NOT EXISTS (SELECT 1 FROM %s gm JOIN %s g ON gm.group_id = g.id WHERE gm.user_id = u.id AND g.realm_id = $1)", Tables.GroupMembers, Tables.Groups)
	case models.MembershipExecutors:
		groupCondition = fmt.Sprintf("AND EXISTS (SELECT 1 FROM %s gm JOIN %s g ON gm.group_id = g.id WHERE gm.user_id = u.id AND g.realm_id = $1)", Tables.GroupMembers, Tables.Groups)
	default:
		groupCondition = ""
	}

	// 2. Вставляем сформированное условие в запрос
	query := fmt.Sprintf(`SELECT u.id, u.username, u.email, u.first_name, u.last_name, u.created_at,
			u.mattermost_id,
			u.is_active AS user_is_active,
			u.is_system AS user_is_system,
			u.source AS user_source,
			u.site_id AS user_site_id,
			u.department_id AS user_department_id,
			COALESCE((SELECT d.name FROM %s d WHERE d.id = u.department_id), '') AS department_name,
			COALESCE((SELECT d.abbreviation FROM %s d WHERE d.id = u.department_id), '') AS department_abbreviation,
			u.internal_number AS internal_number,
			ur.id AS ur_id, ur.is_active,
			r.id AS role_id, r.name AS role_name, r.description AS role_description, r.level AS role_level,
			r.is_active AS role_is_active, r.is_editable AS role_is_editable, r.slug AS role_slug,
			rl.id AS realm_id, rl.name AS realm_name, rl.description AS realm_description,
			rl.is_active AS realm_is_active,
			ur.created_at AS realm_created_at
		FROM %s u
		LEFT JOIN %s ur ON u.id = ur.user_id
		LEFT JOIN %s r ON ur.role_id = r.id
		LEFT JOIN %s rl ON ur.realm_id = rl.id
		WHERE ur.realm_id = $1 AND u.is_active = true AND ur.is_active = true
		%s
		ORDER BY NULLIF(u.last_name, ''), u.first_name, u.username`,
		Tables.Departments, Tables.Departments, Tables.Users, Tables.UserRealms, Tables.Roles, Tables.Realms, groupCondition,
	)

	rows, err := r.db.Query(ctx, query, realmID)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to get users by membership: %w", err))
	}
	defer rows.Close()

	userRows, err := scanUserRows(rows)
	if err != nil {
		return nil, err
	}
	return mapUsersData(userRows)
}
