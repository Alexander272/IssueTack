package postgres

import (
	"context"
	"fmt"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (r *userRepo) CreateSeveral(ctx context.Context, tx Tx, dto []*models.UserDataDTO) error {
	if len(dto) == 0 {
		return nil
	}

	rows := make([][]any, len(dto))

	for i, v := range dto {
		rows[i] = []any{
			v.ID,
			v.Username,
			v.FirstName,
			v.LastName,
			v.Email,
			v.MattermostID,
			v.SiteID,
			v.IsActive,
			v.IsSystem,
			v.InternalNumber,
			normalizeUserSource(v.Source),
		}
	}

	columns := []string{"id", "username", "first_name", "last_name", "email", "mattermost_id", "site_id", "is_active", "is_system", "internal_number", "source"}
	_, err := r.getExec(tx).CopyFrom(
		ctx,
		pgx.Identifier{Tables.Users},
		columns,
		pgx.CopyFromRows(rows),
	)

	if err != nil {
		return MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	return nil
}

// SetDepartment назначает (или сбрасывает при nil) отдел пользователя.
func (r *userRepo) SetDepartment(ctx context.Context, dto *models.SetUserDepartmentDTO) error {
	query := fmt.Sprintf(`UPDATE %s SET department_id = $2, updated_at = now() WHERE id = $1`, Tables.Users)

	res, err := r.db.Exec(ctx, query, dto.UserID, dto.DepartmentID)
	if err != nil {
		return MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	if res.RowsAffected() == 0 {
		return models.ErrNotFound
	}
	return nil
}

func (r *userRepo) Update(ctx context.Context, tx Tx, dto *models.UserDataDTO) error {
	query := fmt.Sprintf(`UPDATE %s SET username = $1, email = $2, first_name = $3, last_name = $4, is_active = $5, internal_number = $6, updated_at = now()
		WHERE id = $7`,
		Tables.Users,
	)

	_, err := r.getExec(tx).Exec(ctx, query, dto.Username, dto.Email, dto.FirstName, dto.LastName, dto.IsActive, dto.InternalNumber, dto.ID)
	if err != nil {
		return MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	return nil
}

func (r *userRepo) UpdateSeveral(ctx context.Context, tx Tx, dto []*models.UserDataDTO) error {
	if len(dto) == 0 {
		return nil
	}

	n := len(dto)
	ids := make([]uuid.UUID, n)
	usernames := make([]string, n)
	emails := make([]string, n)
	firstNames := make([]string, n)
	lastNames := make([]string, n)
	isActives := make([]bool, n)
	internalNumbers := make([]string, n)

	for i, v := range dto {
		ids[i] = v.ID
		usernames[i] = v.Username
		emails[i] = v.Email
		firstNames[i] = v.FirstName
		lastNames[i] = v.LastName
		isActives[i] = v.IsActive
		internalNumbers[i] = v.InternalNumber
	}

	query := fmt.Sprintf(`
		UPDATE %s AS t
		SET
			username = s.username,
			email = s.email,
			first_name = s.first_name,
			last_name = s.last_name,
			is_active = s.is_active,
			internal_number = s.internal_number
		FROM (
			SELECT * FROM UNNEST(
				$1::text[],
				$2::text[],
				$3::text[],
				$4::text[],
				$5::bool[],
				$6::text[],
				$7::text[]
			) AS s(username, email, first_name, last_name, is_active, id, internal_number)
		) AS s
		WHERE t.id = s.id`,
		Tables.Users,
	)

	_, err := r.getExec(tx).Exec(ctx, query, usernames, emails, firstNames, lastNames, isActives, ids, internalNumbers)
	if err != nil {
		return MapError(fmt.Errorf("failed to execute bulk update: %w", err))
	}
	return nil
}

func (r *userRepo) UpdateAccount(ctx context.Context, tx Tx, dto *models.UpdateAccountDTO) error {
	query := fmt.Sprintf(`
		UPDATE %s
		SET is_active = $1,
		    mattermost_id = NULLIF($2::text, ''),
		    internal_number = $3,
		    updated_at = now()
		WHERE id = $4`,
		Tables.Users,
	)

	// Передаем указатель напрямую. Драйвер сам преобразует nil в SQL NULL, а *string в text.
	_, err := r.getExec(tx).Exec(ctx, query, dto.IsActive, dto.MattermostID, dto.InternalNumber, dto.ID)
	if err != nil {
		return MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	return nil
}

// UpdateMMAndSite обновляет mattermost_id и site_id пользователя. Переданные
// nil-указатели не трогают соответствующие колонки (COALESCE к текущему значению).
func (r *userRepo) UpdateMMAndSite(ctx context.Context, tx Tx, dto *models.UserDataDTO) error {
	query := fmt.Sprintf(`
		UPDATE %s SET
			mattermost_id = COALESCE($2, mattermost_id),
			site_id = COALESCE($3, site_id),
			updated_at = now()
		WHERE id = $1`,
		Tables.Users,
	)
	_, err := r.getExec(tx).Exec(ctx, query, dto.ID, dto.MattermostID, dto.SiteID)
	if err != nil {
		return MapError(fmt.Errorf("failed to update mattermost id/site: %w", err))
	}
	return nil
}

func (r *userRepo) DeleteSeveral(ctx context.Context, tx Tx, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	query := fmt.Sprintf(`DELETE FROM %s WHERE id = ANY($1)`, Tables.Users)

	if _, err := r.getExec(tx).Exec(ctx, query, ids); err != nil {
		return MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	return nil
}

func (r *userRepo) GetIDsWithTickets(ctx context.Context, ids []uuid.UUID) ([]uuid.UUID, error) {
	if len(ids) == 0 {
		return nil, nil
	}

	query := fmt.Sprintf(`SELECT creator_id AS id FROM %s WHERE creator_id = ANY($1)
		UNION
		SELECT owner_id AS id FROM %s WHERE owner_id = ANY($1)`,
		Tables.Tickets, Tables.Tickets,
	)

	rows, err := r.db.Query(ctx, query, ids)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	defer rows.Close()

	result := make([]uuid.UUID, 0)
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, MapError(fmt.Errorf("scan row error: %w", err))
		}
		result = append(result, id)
	}
	if err := rows.Err(); err != nil {
		return nil, MapError(fmt.Errorf("rows iteration error: %w", err))
	}
	return result, nil
}

// SetDepartmentForIDs массово назначает (или сбрасывает) отдел пользователям одним UPDATE.
func (r *userRepo) SetDepartmentForIDs(ctx context.Context, ids []uuid.UUID, departmentID *uuid.UUID) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	query := fmt.Sprintf(`UPDATE %s SET department_id = $2, updated_at = now() WHERE id = ANY($1)`, Tables.Users)

	res, err := r.db.Exec(ctx, query, ids, departmentID)
	if err != nil {
		return 0, MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	return int(res.RowsAffected()), nil
}
