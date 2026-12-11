package postgres

import (
	"context"
	"fmt"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// GetPeriodicTaskTemplates возвращает шаблоны периодических задач реалма.
// Если equipmentTypeID != nil, фильтрует по типу.
func (r *EquipmentRepo) GetPeriodicTaskTemplates(ctx context.Context, realmID uuid.UUID, equipmentTypeID *uuid.UUID) ([]*models.EquipmentTypePeriodicTask, error) {
	query := fmt.Sprintf(`SELECT 
		pt.id, pt.realm_id, pt.equipment_type_id, pt.title, pt.description,
		pt.period_years, pt.period_months, pt.period_days,
		pt.category_id, pt.site_id,
		pt.priority, pt.base_mode, pt.create_ahead_days,
		pt.auto_start_on_first_assign, pt.auto_start_on_install, pt.due_days, pt.sum_ahead_and_due, pt.enabled,
		pt.created_at, pt.updated_at, pt.created_by,
		COALESCE(et.name, '') AS type_name,
		COALESCE(c.name, '') AS category_name,
		COALESCE(s.name, '') AS site_name
	FROM %s pt
	LEFT JOIN %s et ON et.id = pt.equipment_type_id
	LEFT JOIN %s c ON c.id = pt.category_id
	LEFT JOIN %s s ON s.id = pt.site_id
	WHERE pt.realm_id = $1`,
		Tables.EquipmentTypePeriodicTasks, Tables.EquipmentTypes, Tables.Categories, Tables.Sites)

	args := []any{realmID}
	if equipmentTypeID != nil {
		query += " AND pt.equipment_type_id = $2"
		args = append(args, *equipmentTypeID)
	}
	query += " ORDER BY pt.equipment_type_id, pt.title"

	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to query periodic task templates: %w", err))
	}
	defer rows.Close()

	var templates []*models.EquipmentTypePeriodicTask
	for rows.Next() {
		var t models.EquipmentTypePeriodicTask
		if err := rows.Scan(
			&t.ID, &t.RealmID, &t.EquipmentTypeID, &t.Title, &t.Description,
			&t.PeriodYears, &t.PeriodMonths, &t.PeriodDays,
			&t.CategoryID, &t.SiteID,
			&t.Priority, &t.BaseMode, &t.CreateAheadDays,
			&t.AutoStartOnFirstAssign, &t.AutoStartOnInstall, &t.DueDays, &t.SumAheadAndDue, &t.Enabled,
			&t.CreatedAt, &t.UpdatedAt, &t.CreatedBy,
			&t.EquipmentTypeName, &t.CategoryName, &t.SiteName,
		); err != nil {
			return nil, MapError(fmt.Errorf("failed to scan periodic task template: %w", err))
		}
		templates = append(templates, &t)
	}
	return templates, nil
}

// GetEnabledInstallPeriodicTaskTemplates возвращает включённые шаблоны с
// auto_start_on_install (и автором — без него заявкам некого создавать)
// по всем реалмам: вход для reconcile-джобы периодических задач.
func (r *EquipmentRepo) GetEnabledInstallPeriodicTaskTemplates(ctx context.Context) ([]*models.EquipmentTypePeriodicTask, error) {
	query := fmt.Sprintf(`SELECT 
		pt.id, pt.realm_id, pt.equipment_type_id, pt.title, pt.description,
		pt.period_years, pt.period_months, pt.period_days,
		pt.category_id, pt.site_id,
		pt.priority, pt.base_mode, pt.create_ahead_days,
		pt.auto_start_on_first_assign, pt.auto_start_on_install, pt.due_days, pt.sum_ahead_and_due, pt.enabled,
		pt.created_at, pt.updated_at, pt.created_by,
		COALESCE(et.name, '') AS type_name,
		COALESCE(c.name, '') AS category_name,
		COALESCE(s.name, '') AS site_name
	FROM %s pt
	LEFT JOIN %s et ON et.id = pt.equipment_type_id
	LEFT JOIN %s c ON c.id = pt.category_id
	LEFT JOIN %s s ON s.id = pt.site_id
	WHERE pt.enabled = true AND pt.auto_start_on_install = true AND pt.created_by IS NOT NULL
	ORDER BY pt.realm_id, pt.equipment_type_id, pt.title`,
		Tables.EquipmentTypePeriodicTasks, Tables.EquipmentTypes, Tables.Categories, Tables.Sites)

	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to query install periodic task templates: %w", err))
	}
	defer rows.Close()

	templates := []*models.EquipmentTypePeriodicTask{}
	for rows.Next() {
		var t models.EquipmentTypePeriodicTask
		if err := rows.Scan(
			&t.ID, &t.RealmID, &t.EquipmentTypeID, &t.Title, &t.Description,
			&t.PeriodYears, &t.PeriodMonths, &t.PeriodDays,
			&t.CategoryID, &t.SiteID,
			&t.Priority, &t.BaseMode, &t.CreateAheadDays,
			&t.AutoStartOnFirstAssign, &t.AutoStartOnInstall, &t.DueDays, &t.SumAheadAndDue, &t.Enabled,
			&t.CreatedAt, &t.UpdatedAt, &t.CreatedBy,
			&t.EquipmentTypeName, &t.CategoryName, &t.SiteName,
		); err != nil {
			return nil, MapError(fmt.Errorf("failed to scan install periodic task template: %w", err))
		}
		templates = append(templates, &t)
	}
	return templates, nil
}

// GetPeriodicTaskTemplateByID возвращает шаблон по ID.
func (r *EquipmentRepo) GetPeriodicTaskTemplateByID(ctx context.Context, tx Tx, id uuid.UUID, realmID uuid.UUID) (*models.EquipmentTypePeriodicTask, error) {
	query := fmt.Sprintf(`SELECT 
		pt.id, pt.realm_id, pt.equipment_type_id, pt.title, pt.description,
		pt.period_years, pt.period_months, pt.period_days,
		pt.category_id, pt.site_id,
		pt.priority, pt.base_mode, pt.create_ahead_days,
		pt.auto_start_on_first_assign, pt.auto_start_on_install, pt.due_days, pt.sum_ahead_and_due, pt.enabled,
		pt.created_at, pt.updated_at, pt.created_by,
		COALESCE(et.name, '') AS type_name,
		COALESCE(c.name, '') AS category_name,
		COALESCE(s.name, '') AS site_name
	FROM %s pt
	LEFT JOIN %s et ON et.id = pt.equipment_type_id
	LEFT JOIN %s c ON c.id = pt.category_id
	LEFT JOIN %s s ON s.id = pt.site_id
	WHERE pt.id = $1 AND pt.realm_id = $2`,
		Tables.EquipmentTypePeriodicTasks, Tables.EquipmentTypes, Tables.Categories, Tables.Sites)

	var t models.EquipmentTypePeriodicTask
	if err := r.getExec(tx).QueryRow(ctx, query, id, realmID).Scan(
		&t.ID, &t.RealmID, &t.EquipmentTypeID, &t.Title, &t.Description,
		&t.PeriodYears, &t.PeriodMonths, &t.PeriodDays,
		&t.CategoryID, &t.SiteID,
		&t.Priority, &t.BaseMode, &t.CreateAheadDays,
		&t.AutoStartOnFirstAssign, &t.AutoStartOnInstall, &t.DueDays, &t.SumAheadAndDue, &t.Enabled,
		&t.CreatedAt, &t.UpdatedAt, &t.CreatedBy,
		&t.EquipmentTypeName, &t.CategoryName, &t.SiteName,
	); err != nil {
		if err == pgx.ErrNoRows {
			return nil, models.ErrNotFound
		}
		return nil, MapError(fmt.Errorf("failed to query periodic task template: %w", err))
	}
	return &t, nil
}

// CreatePeriodicTaskTemplate создаёт шаблон периодической задачи.
func (r *EquipmentRepo) CreatePeriodicTaskTemplate(ctx context.Context, tx Tx, dto *models.EquipmentTypePeriodicTaskDTO) (*models.EquipmentTypePeriodicTask, error) {
	query := fmt.Sprintf(`INSERT INTO %s (
		realm_id, equipment_type_id, title, description,
		period_years, period_months, period_days,
		category_id, site_id, priority, base_mode, create_ahead_days,
		auto_start_on_first_assign, auto_start_on_install, due_days, sum_ahead_and_due, enabled, created_by
	) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)
	RETURNING id, created_at, updated_at`,
		Tables.EquipmentTypePeriodicTasks)

	var t models.EquipmentTypePeriodicTask
	if err := r.getExec(tx).QueryRow(ctx, query,
		dto.RealmID, dto.EquipmentTypeID, dto.Title, dto.Description,
		dto.PeriodYears, dto.PeriodMonths, dto.PeriodDays,
		dto.CategoryID, dto.SiteID, dto.Priority, dto.BaseMode, dto.CreateAheadDays,
		dto.AutoStartOnFirstAssign, dto.AutoStartOnInstall, dto.DueDays, dto.SumAheadAndDue, dto.Enabled, dto.CreatedBy,
	).Scan(&t.ID, &t.CreatedAt, &t.UpdatedAt); err != nil {
		return nil, MapError(fmt.Errorf("failed to create periodic task template: %w", err))
	}
	return r.GetPeriodicTaskTemplateByID(ctx, tx, t.ID, dto.RealmID)
}

// UpdatePeriodicTaskTemplate обновляет шаблон периодической задачи.
// created_by = COALESCE(пришедший автор, существующий): при отсутствии автора
// (CreatedBy == nil, например обновление старого шаблона) сохраняется прежний.
func (r *EquipmentRepo) UpdatePeriodicTaskTemplate(ctx context.Context, tx Tx, dto *models.EquipmentTypePeriodicTaskDTO) (*models.EquipmentTypePeriodicTask, error) {
	query := fmt.Sprintf(`UPDATE %s SET
		equipment_type_id = $2, title = $3, description = $4,
		period_years = $5, period_months = $6, period_days = $7,
		category_id = $8, site_id = $9, priority = $10,
		base_mode = $11, create_ahead_days = $12,
		auto_start_on_first_assign = $13, auto_start_on_install = $14, due_days = $15, sum_ahead_and_due = $16, enabled = $17,
		created_by = COALESCE($18, created_by), updated_at = NOW()
		WHERE id = $1 AND realm_id = $19`,
		Tables.EquipmentTypePeriodicTasks)

	result, err := r.getExec(tx).Exec(ctx, query,
		*dto.ID, dto.EquipmentTypeID, dto.Title, dto.Description,
		dto.PeriodYears, dto.PeriodMonths, dto.PeriodDays,
		dto.CategoryID, dto.SiteID, dto.Priority, dto.BaseMode, dto.CreateAheadDays,
		dto.AutoStartOnFirstAssign, dto.AutoStartOnInstall, dto.DueDays, dto.SumAheadAndDue, dto.Enabled, dto.CreatedBy, dto.RealmID,
	)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to update periodic task template: %w", err))
	}
	if result.RowsAffected() == 0 {
		return nil, models.ErrNotFound
	}
	return r.GetPeriodicTaskTemplateByID(ctx, tx, *dto.ID, dto.RealmID)
}

// DeletePeriodicTaskTemplate удаляет шаблон периодической задачи.
func (r *EquipmentRepo) DeletePeriodicTaskTemplate(ctx context.Context, dto *models.DelEquipmentTypePeriodicTaskDTO) error {
	query := fmt.Sprintf(`DELETE FROM %s WHERE id = $1 AND realm_id = $2`,
		Tables.EquipmentTypePeriodicTasks)

	result, err := r.db.Exec(ctx, query, dto.ID, dto.RealmID)
	if err != nil {
		return MapError(fmt.Errorf("failed to delete periodic task template: %w", err))
	}
	if result.RowsAffected() == 0 {
		return models.ErrNotFound
	}
	return nil
}
