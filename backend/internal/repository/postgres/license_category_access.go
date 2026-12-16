package postgres

import (
	"context"
	"fmt"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
)

const licenseCategoryAccessSelect = `id, realm_id, category_id, subject_type, subject_id, can_read, can_write, created_at, updated_at`

func scanCategoryAccess(row interface{ Scan(dest ...any) error }) (*models.LicenseCategoryAccess, error) {
	item := &models.LicenseCategoryAccess{}
	if err := row.Scan(
		&item.ID, &item.RealmID, &item.CategoryID, &item.SubjectType, &item.SubjectID,
		&item.CanRead, &item.CanWrite, &item.CreatedAt, &item.UpdatedAt,
	); err != nil {
		return nil, err
	}
	return item, nil
}

// GetCategoryAccessScope возвращает id категорий, доступных актору (read):
// публичные категории (нет ни одного гранта) + категории с грантом актора
// (user или группа в том же реалме) с can_read. Никогда не nil.
func (r *LicenseRepo) GetCategoryAccessScope(ctx context.Context, realmID, userID uuid.UUID) ([]uuid.UUID, error) {
	query := fmt.Sprintf(`SELECT c.id
		FROM %s c
		LEFT JOIN %s a ON a.category_id = c.id AND a.realm_id = c.realm_id
		LEFT JOIN %s gm ON gm.group_id = a.subject_id AND gm.user_id = $2
			AND a.subject_type = '%s'
		LEFT JOIN %s g ON g.id = gm.group_id AND g.realm_id = $1
		WHERE c.realm_id = $1
		GROUP BY c.id
		HAVING COUNT(a.id) = 0
			OR bool_or(
				(a.subject_type = '%s' AND a.subject_id = $2 AND a.can_read)
				OR (a.subject_type = '%s' AND g.id IS NOT NULL AND a.can_read)
			)`,
		Tables.LicenseCategories, Tables.LicenseCategoryAccess, Tables.GroupMembers, models.LicenseAccessSubjectGroup,
		Tables.Groups, models.LicenseAccessSubjectUser, models.LicenseAccessSubjectGroup)

	rows, err := r.db.Query(ctx, query, realmID, userID)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	defer rows.Close()

	out := make([]uuid.UUID, 0)
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, MapError(fmt.Errorf("scan row error: %w", err))
		}
		out = append(out, id)
	}
	if err := rows.Err(); err != nil {
		return nil, MapError(fmt.Errorf("rows iteration error: %w", err))
	}
	return out, nil
}

// CanAccessLicenseCategory — категория публичная (нет грантов) или у актора
// есть грант с нужным флагом (canWrite=false → can_read). Fail-closed: категория
// вне реалма/несуществующая → false.
func (r *LicenseRepo) CanAccessLicenseCategory(ctx context.Context, realmID, userID, categoryID uuid.UUID, canWrite bool) (bool, error) {
	flag := "a.can_read"
	if canWrite {
		flag = "a.can_write"
	}
	query := fmt.Sprintf(`SELECT
		EXISTS (SELECT 1 FROM %s c WHERE c.id = $1 AND c.realm_id = $2)
		AND (
			NOT EXISTS (SELECT 1 FROM %s a WHERE a.category_id = $1 AND a.realm_id = $2)
			OR EXISTS (
				SELECT 1 FROM %s a
				LEFT JOIN %s gm ON gm.group_id = a.subject_id AND gm.user_id = $3
					AND a.subject_type = '%s'
				LEFT JOIN %s g ON g.id = gm.group_id AND g.realm_id = $2
				WHERE a.category_id = $1 AND a.realm_id = $2
					AND (
						(a.subject_type = '%s' AND a.subject_id = $3 AND %s)
						OR (a.subject_type = '%s' AND g.id IS NOT NULL AND %s)
					)
			)
		)`,
		Tables.LicenseCategories, Tables.LicenseCategoryAccess, Tables.LicenseCategoryAccess,
		Tables.GroupMembers, models.LicenseAccessSubjectGroup, Tables.Groups,
		models.LicenseAccessSubjectUser, flag, models.LicenseAccessSubjectGroup, flag)

	var ok bool
	if err := r.db.QueryRow(ctx, query, categoryID, realmID, userID).Scan(&ok); err != nil {
		return false, MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	return ok, nil
}

func (r *LicenseRepo) ListCategoryAccess(ctx context.Context, realmID uuid.UUID) ([]*models.LicenseCategoryAccess, error) {
	query := fmt.Sprintf(`SELECT %s FROM %s WHERE realm_id = $1 ORDER BY category_id, subject_type, subject_id, created_at`,
		licenseCategoryAccessSelect, Tables.LicenseCategoryAccess)
	rows, err := r.db.Query(ctx, query, realmID)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	defer rows.Close()

	data := make([]*models.LicenseCategoryAccess, 0)
	for rows.Next() {
		item, err := scanCategoryAccess(rows)
		if err != nil {
			return nil, MapError(fmt.Errorf("scan row error: %w", err))
		}
		data = append(data, item)
	}
	if err := rows.Err(); err != nil {
		return nil, MapError(fmt.Errorf("rows iteration error: %w", err))
	}
	return data, nil
}

func (r *LicenseRepo) UpsertCategoryAccess(ctx context.Context, dto *models.LicenseCategoryAccessDTO) (*models.LicenseCategoryAccess, error) {
	query := fmt.Sprintf(`INSERT INTO %s (realm_id, category_id, subject_type, subject_id, can_read, can_write)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (realm_id, category_id, subject_type, subject_id)
		DO UPDATE SET can_read = EXCLUDED.can_read, can_write = EXCLUDED.can_write, updated_at = NOW()
		RETURNING %s`, Tables.LicenseCategoryAccess, licenseCategoryAccessSelect)
	row := r.db.QueryRow(ctx, query, dto.RealmID, dto.CategoryID, dto.SubjectType, dto.SubjectID, dto.CanRead, dto.CanWrite)
	item, err := scanCategoryAccess(row)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to upsert category access: %w", err))
	}
	return item, nil
}

func (r *LicenseRepo) DeleteCategoryAccess(ctx context.Context, id uuid.UUID) error {
	query := fmt.Sprintf(`DELETE FROM %s WHERE id = $1`, Tables.LicenseCategoryAccess)
	res, err := r.db.Exec(ctx, query, id)
	if err != nil {
		return MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	if res.RowsAffected() == 0 {
		return models.ErrNotFound
	}
	return nil
}

// DeleteCategoryAccessBySubject удаляет грант по субъекту и категории.
// Использует уникальное ограничение (realm_id, category_id, subject_type, subject_id).
func (r *LicenseRepo) DeleteCategoryAccessBySubject(ctx context.Context, realmID, categoryID, subjectID uuid.UUID, subjectType string) error {
	query := fmt.Sprintf(`DELETE FROM %s WHERE realm_id = $1 AND category_id = $2 AND subject_type = $3 AND subject_id = $4`, Tables.LicenseCategoryAccess)
	res, err := r.db.Exec(ctx, query, realmID, categoryID, subjectType, subjectID)
	if err != nil {
		return MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	if res.RowsAffected() == 0 {
		// Записи не найдено — это не ошибка, категория и так публична
		return nil
	}
	return nil
}
