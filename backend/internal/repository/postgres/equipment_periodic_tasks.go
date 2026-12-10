package postgres

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// EquipmentPeriodicTasks — шаблоны и экземпляры периодических задач.
type EquipmentPeriodicTasks interface {
	GetPeriodicTaskTemplates(ctx context.Context, realmID uuid.UUID, equipmentTypeID *uuid.UUID) ([]*models.EquipmentTypePeriodicTask, error)
	GetPeriodicTaskTemplateByID(ctx context.Context, tx Tx, id uuid.UUID, realmID uuid.UUID) (*models.EquipmentTypePeriodicTask, error)
	CreatePeriodicTaskTemplate(ctx context.Context, tx Tx, dto *models.EquipmentTypePeriodicTaskDTO) (*models.EquipmentTypePeriodicTask, error)
	UpdatePeriodicTaskTemplate(ctx context.Context, tx Tx, dto *models.EquipmentTypePeriodicTaskDTO) (*models.EquipmentTypePeriodicTask, error)
	DeletePeriodicTaskTemplate(ctx context.Context, dto *models.DelEquipmentTypePeriodicTaskDTO) error

	GetPeriodicTaskInstances(ctx context.Context, filter *models.GetEquipmentPeriodicTaskInstancesFilter) ([]*models.EquipmentPeriodicTaskInstance, int, error)
	// GetPendingPeriodicTasks возвращает задачи со статусом pending, по включённым
	// шаблонам (шаблон должен быть enabled). Экземпляр готов к запуску за
	// create_ahead_days до плановой даты (scheduled_at), то есть заявку можно
	// создать заранее.
	GetPendingPeriodicTasks(ctx context.Context, now time.Time, limit int) ([]*models.EquipmentPeriodicTaskInstance, error)
	CreatePeriodicTaskInstance(ctx context.Context, tx Tx, instance *models.EquipmentPeriodicTaskInstance) error
	UpdatePeriodicTaskInstance(ctx context.Context, tx Tx, instance *models.EquipmentPeriodicTaskInstance) error
	// ClaimPeriodicTaskInstance атомарно переводит pending-экземпляр в created
	// (claim сбрасывает ticket_id/created_at/next_scheduled_at — они проставляются
	// после фактического создания заявки; при сбое заявки claim откатывается).
	ClaimPeriodicTaskInstance(ctx context.Context, tx Tx, id uuid.UUID, realmID uuid.UUID) (bool, error)
	// RevertPeriodicTaskClaim возвращает экзаемпляр из created обратно в pending
	// (раскрывает claim после сбоя создания заявки): расписание и последняя выдача
	// восстанавливаются из снимка, взятого до claim.
	RevertPeriodicTaskClaim(ctx context.Context, tx Tx, id uuid.UUID, realmID uuid.UUID, scheduledAt time.Time, lastAssignmentID *uuid.UUID) error
	// SetPeriodicTaskInstanceTicket привязывает созданную заявку к экземпляру
	// и проставляет next_scheduled_at (расписание следующего запуска). nil —
	// следующий запуск будет рассчитан по завершении заявки (base_mode = completion).
	SetPeriodicTaskInstanceTicket(ctx context.Context, tx Tx, instance *models.EquipmentPeriodicTaskInstance, ticketID uuid.UUID, nextScheduledAt *time.Time) error
	// GetPeriodicTaskInstanceByTicketID ищет экземпляр, породивший заявку:
	// по нему хук завершения решает, нужно ли планировать следующий запуск.
	GetPeriodicTaskInstanceByTicketID(ctx context.Context, ticketID uuid.UUID) (*models.EquipmentPeriodicTaskInstance, error)
	// SetPeriodicTaskInstanceNextScheduledAt проставляет next_scheduled_at, если
	// он ещё не задан (идемпотентное завершение цепочки). true — значение записано
	// впервые, false — завершение уже обработано.
	SetPeriodicTaskInstanceNextScheduledAt(ctx context.Context, tx Tx, id uuid.UUID, realmID uuid.UUID, nextAt time.Time) (bool, error)
	// ReschedulePendingInstance переписывает расписание pending-экземпляра
	// (ручной запуск с shift=true).
	ReschedulePendingInstance(ctx context.Context, tx Tx, instance *models.EquipmentPeriodicTaskInstance, scheduledAt time.Time) error
	// HasPeriodicTaskInstances сообщает, есть ли уже экземпляры (не отменённые)
	// для пары «шаблон — единица»: автостарт при первой выдаче должен сработать
	// только если цепочка ещё не заводилась.
	HasPeriodicTaskInstances(ctx context.Context, templateID, equipmentID, realmID uuid.UUID) (bool, error)
	// GetPendingPeriodicTaskInstance возвращает единственный pending-экземпляр
	// пары «шаблон — единица».
	GetPendingPeriodicTaskInstance(ctx context.Context, templateID, equipmentID, realmID uuid.UUID) (*models.EquipmentPeriodicTaskInstance, error)
}

// GetPeriodicTaskTemplates возвращает шаблоны периодических задач реалма.
// Если equipmentTypeID != nil, фильтрует по типу.
func (r *EquipmentRepo) GetPeriodicTaskTemplates(ctx context.Context, realmID uuid.UUID, equipmentTypeID *uuid.UUID) ([]*models.EquipmentTypePeriodicTask, error) {
	query := fmt.Sprintf(`SELECT 
		pt.id, pt.realm_id, pt.equipment_type_id, pt.title, pt.description,
		pt.period_years, pt.period_months, pt.period_days,
		pt.category_id, pt.site_id,
		pt.priority, pt.base_mode, pt.create_ahead_days,
		pt.auto_start_on_first_assign, pt.enabled,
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
			&t.AutoStartOnFirstAssign, &t.Enabled,
			&t.CreatedAt, &t.UpdatedAt, &t.CreatedBy,
			&t.EquipmentTypeName, &t.CategoryName, &t.SiteName,
		); err != nil {
			return nil, MapError(fmt.Errorf("failed to scan periodic task template: %w", err))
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
		pt.auto_start_on_first_assign, pt.enabled,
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
		&t.AutoStartOnFirstAssign, &t.Enabled,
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
		auto_start_on_first_assign, enabled, created_by
	) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
	RETURNING id, created_at, updated_at`,
		Tables.EquipmentTypePeriodicTasks)

	var t models.EquipmentTypePeriodicTask
	if err := r.getExec(tx).QueryRow(ctx, query,
		dto.RealmID, dto.EquipmentTypeID, dto.Title, dto.Description,
		dto.PeriodYears, dto.PeriodMonths, dto.PeriodDays,
		dto.CategoryID, dto.SiteID, dto.Priority, dto.BaseMode, dto.CreateAheadDays,
		dto.AutoStartOnFirstAssign, dto.Enabled, dto.CreatedBy,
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
		auto_start_on_first_assign = $13, enabled = $14,
		created_by = COALESCE($15, created_by), updated_at = NOW()
		WHERE id = $1 AND realm_id = $16`,
		Tables.EquipmentTypePeriodicTasks)

	result, err := r.getExec(tx).Exec(ctx, query,
		*dto.ID, dto.EquipmentTypeID, dto.Title, dto.Description,
		dto.PeriodYears, dto.PeriodMonths, dto.PeriodDays,
		dto.CategoryID, dto.SiteID, dto.Priority, dto.BaseMode, dto.CreateAheadDays,
		dto.AutoStartOnFirstAssign, dto.Enabled, dto.CreatedBy, dto.RealmID,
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

// GetPeriodicTaskInstances возвращает экземпляры периодических задач.
func (r *EquipmentRepo) GetPeriodicTaskInstances(ctx context.Context, filter *models.GetEquipmentPeriodicTaskInstancesFilter) ([]*models.EquipmentPeriodicTaskInstance, int, error) {
	limit := filter.Limit
	offset := filter.Offset
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}

	query := fmt.Sprintf(`SELECT 
		i.id, i.realm_id, i.template_id, i.equipment_id, i.ticket_id,
		i.status, i.scheduled_at, i.created_at, i.next_scheduled_at,
		i.last_assignment_id, i.created_by,
		COALESCE(eq.name, '') AS equipment_name,
		COALESCE(t.title, '') AS ticket_title,
		COALESCE(t.ticket_number, 0) AS ticket_number
	FROM %s i
	LEFT JOIN %s eq ON eq.id = i.equipment_id
	LEFT JOIN %s t ON t.id = i.ticket_id
	WHERE i.realm_id = $1`,
		Tables.EquipmentPeriodicTaskInstances, Tables.Equipment, Tables.Tickets)

	args := []any{filter.RealmID}
	if filter.TemplateID != nil {
		query += " AND i.template_id = " + fmt.Sprintf("$%d", len(args)+1)
		args = append(args, *filter.TemplateID)
	}
	if filter.EquipmentID != nil {
		query += " AND i.equipment_id = " + fmt.Sprintf("$%d", len(args)+1)
		args = append(args, *filter.EquipmentID)
	}
	if filter.Status != nil {
		query += " AND i.status = " + fmt.Sprintf("$%d", len(args)+1)
		args = append(args, *filter.Status)
	}

	countQuery := query + " OFFSET 0"
	countQuery = strings.ReplaceAll(countQuery, `SELECT 
		i.id, i.realm_id, i.template_id, i.equipment_id, i.ticket_id,
		i.status, i.scheduled_at, i.created_at, i.next_scheduled_at,
		i.last_assignment_id, i.created_by,
		COALESCE(eq.name, '') AS equipment_name,
		COALESCE(t.title, '') AS ticket_title,
		COALESCE(t.ticket_number, 0) AS ticket_number`, "SELECT COUNT(*)")

	var total int
	if err := r.db.QueryRow(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, MapError(fmt.Errorf("failed to count periodic task instances: %w", err))
	}

	query += fmt.Sprintf(" ORDER BY i.scheduled_at DESC OFFSET $%d LIMIT $%d", len(args)+1, len(args)+2)
	args = append(args, offset, limit)

	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, MapError(fmt.Errorf("failed to query periodic task instances: %w", err))
	}
	defer rows.Close()

	var instances []*models.EquipmentPeriodicTaskInstance
	for rows.Next() {
		var i models.EquipmentPeriodicTaskInstance
		if err := rows.Scan(
			&i.ID, &i.RealmID, &i.TemplateID, &i.EquipmentID, &i.TicketID,
			&i.Status, &i.ScheduledAt, &i.CreatedAt, &i.NextScheduledAt,
			&i.LastAssignmentID, &i.CreatedBy,
			&i.EquipmentName, &i.TicketTitle, &i.TicketNumber,
		); err != nil {
			return nil, 0, MapError(fmt.Errorf("failed to scan periodic task instance: %w", err))
		}
		instances = append(instances, &i)
	}
	return instances, total, nil
}

// GetPendingPeriodicTasks возвращает задачи со статусом pending, по включённым
// шаблонам (правило должно быть enabled, иначе тик не должен стартить).
// Окно «создать заранее»: экземпляр готов за create_ahead_days до плановой даты
// (scheduled_at), которая одновременно является сроком выполнения заявки.
func (r *EquipmentRepo) GetPendingPeriodicTasks(ctx context.Context, now time.Time, limit int) ([]*models.EquipmentPeriodicTaskInstance, error) {
	if limit <= 0 {
		limit = 100
	}
	query := fmt.Sprintf(`SELECT 
		i.id, i.realm_id, i.template_id, i.equipment_id, i.ticket_id,
		i.status, i.scheduled_at, i.created_at, i.next_scheduled_at,
		i.last_assignment_id, i.created_by,
		COALESCE(eq.name, '') AS equipment_name,
		COALESCE(t.title, '') AS ticket_title,
		COALESCE(t.ticket_number, 0) AS ticket_number
	FROM %s i
	JOIN %s pt ON pt.id = i.template_id AND pt.realm_id = i.realm_id AND pt.enabled = true
	LEFT JOIN %s eq ON eq.id = i.equipment_id
	LEFT JOIN %s t ON t.id = i.ticket_id
	WHERE i.status = 'pending' AND i.scheduled_at <= $1::timestamptz + make_interval(days => pt.create_ahead_days)
	ORDER BY i.scheduled_at ASC LIMIT $2`,
		Tables.EquipmentPeriodicTaskInstances, Tables.EquipmentTypePeriodicTasks, Tables.Equipment, Tables.Tickets)

	rows, err := r.db.Query(ctx, query, now, limit)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to query pending periodic tasks: %w", err))
	}
	defer rows.Close()

	var instances []*models.EquipmentPeriodicTaskInstance
	for rows.Next() {
		var i models.EquipmentPeriodicTaskInstance
		if err := rows.Scan(
			&i.ID, &i.RealmID, &i.TemplateID, &i.EquipmentID, &i.TicketID,
			&i.Status, &i.ScheduledAt, &i.CreatedAt, &i.NextScheduledAt,
			&i.LastAssignmentID, &i.CreatedBy,
			&i.EquipmentName, &i.TicketTitle, &i.TicketNumber,
		); err != nil {
			return nil, MapError(fmt.Errorf("failed to scan pending periodic task: %w", err))
		}
		instances = append(instances, &i)
	}
	return instances, nil
}

// CreatePeriodicTaskInstance создаёт экземпляр периодической задачи.
// ON CONFLICT DO NOTHING — дедуп по (realm, template, equipment, scheduled_at):
// повторный старт на то же расписание не порождает второй pending.
func (r *EquipmentRepo) CreatePeriodicTaskInstance(ctx context.Context, tx Tx, instance *models.EquipmentPeriodicTaskInstance) error {
	query := fmt.Sprintf(`INSERT INTO %s (
		id, realm_id, template_id, equipment_id, ticket_id,
		status, scheduled_at, created_at, next_scheduled_at,
		last_assignment_id, created_by
	) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		ON CONFLICT (realm_id, template_id, equipment_id, scheduled_at) DO NOTHING`,
		Tables.EquipmentPeriodicTaskInstances)

	_, err := r.getExec(tx).Exec(ctx, query,
		instance.ID, instance.RealmID, instance.TemplateID, instance.EquipmentID,
		instance.TicketID, string(instance.Status), instance.ScheduledAt,
		instance.CreatedAt, instance.NextScheduledAt,
		instance.LastAssignmentID, instance.CreatedBy,
	)
	if err != nil {
		return MapError(fmt.Errorf("failed to create periodic task instance: %w", err))
	}
	return nil
}

// UpdatePeriodicTaskInstance обновляет экземпляр периодической задачи.
func (r *EquipmentRepo) UpdatePeriodicTaskInstance(ctx context.Context, tx Tx, instance *models.EquipmentPeriodicTaskInstance) error {
	query := fmt.Sprintf(`UPDATE %s SET
		status = $2, ticket_id = $3, created_at = $4, next_scheduled_at = $5,
		last_assignment_id = $6, created_by = $7
		WHERE id = $1 AND realm_id = $8`,
		Tables.EquipmentPeriodicTaskInstances)

	result, err := r.getExec(tx).Exec(ctx, query,
		instance.ID, string(instance.Status), instance.TicketID,
		instance.CreatedAt, instance.NextScheduledAt,
		instance.LastAssignmentID, instance.CreatedBy,
		instance.RealmID,
	)
	if err != nil {
		return MapError(fmt.Errorf("failed to update periodic task instance: %w", err))
	}
	if result.RowsAffected() == 0 {
		return models.ErrNotFound
	}
	return nil
}

// HasPeriodicTaskInstances сообщает, есть ли уже экземпляры (не отменённые)
// для пары «шаблон — единица».
func (r *EquipmentRepo) HasPeriodicTaskInstances(ctx context.Context, templateID, equipmentID, realmID uuid.UUID) (bool, error) {
	query := fmt.Sprintf(`SELECT EXISTS (
		SELECT 1 FROM %s i
		WHERE i.realm_id = $1 AND i.template_id = $2 AND i.equipment_id = $3 AND i.status <> 'cancelled'
	) AS exists`,
		Tables.EquipmentPeriodicTaskInstances)

	var exists bool
	if err := r.db.QueryRow(ctx, query, realmID, templateID, equipmentID).Scan(&exists); err != nil {
		return false, MapError(fmt.Errorf("failed to check periodic task instances: %w", err))
	}
	return exists, nil
}

// GetPendingPeriodicTaskInstance возвращает единственный pending-экземпляр
// пары «шаблон — единица» (ближайший по расписанию).
func (r *EquipmentRepo) GetPendingPeriodicTaskInstance(ctx context.Context, templateID, equipmentID, realmID uuid.UUID) (*models.EquipmentPeriodicTaskInstance, error) {
	query := fmt.Sprintf(`SELECT 
		i.id, i.realm_id, i.template_id, i.equipment_id, i.ticket_id,
		i.status, i.scheduled_at, i.created_at, i.next_scheduled_at,
		i.last_assignment_id, i.created_by,
		COALESCE(eq.name, '') AS equipment_name,
		COALESCE(t.title, '') AS ticket_title,
		COALESCE(t.ticket_number, 0) AS ticket_number
	FROM %s i
	LEFT JOIN %s eq ON eq.id = i.equipment_id
	LEFT JOIN %s t ON t.id = i.ticket_id
	WHERE i.realm_id = $1 AND i.template_id = $2 AND i.equipment_id = $3 AND i.status = 'pending'
	ORDER BY i.scheduled_at DESC LIMIT 1`,
		Tables.EquipmentPeriodicTaskInstances, Tables.Equipment, Tables.Tickets)

	var i models.EquipmentPeriodicTaskInstance
	if err := r.db.QueryRow(ctx, query, realmID, templateID, equipmentID).Scan(
		&i.ID, &i.RealmID, &i.TemplateID, &i.EquipmentID, &i.TicketID,
		&i.Status, &i.ScheduledAt, &i.CreatedAt, &i.NextScheduledAt,
		&i.LastAssignmentID, &i.CreatedBy,
		&i.EquipmentName, &i.TicketTitle, &i.TicketNumber,
	); err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, MapError(fmt.Errorf("failed to query pending periodic task: %w", err))
	}
	return &i, nil
}

// ClaimPeriodicTaskInstance атомарно переводит pending-экземпляр в created.
// Возвращает true, если claim сработал (статус реально pending → created); false —
// экземпляр уже обрабатывался (конкурентный тик): повторно не трогаем.
func (r *EquipmentRepo) ClaimPeriodicTaskInstance(ctx context.Context, tx Tx, id uuid.UUID, realmID uuid.UUID) (bool, error) {
	query := fmt.Sprintf(`UPDATE %s SET
		status = 'created', ticket_id = NULL, created_at = NULL, next_scheduled_at = NULL
		WHERE id = $1 AND realm_id = $2 AND status = 'pending'`,
		Tables.EquipmentPeriodicTaskInstances)

	result, err := r.getExec(tx).Exec(ctx, query, id, realmID)
	if err != nil {
		return false, MapError(fmt.Errorf("failed to claim periodic task instance: %w", err))
	}
	return result.RowsAffected() > 0, nil
}

// RevertPeriodicTaskClaim возвращает экземпляр из created обратно в pending
// (разворачивает claim после сбоя создания заявки): расписание и привязка к
// последней выдаче восстанавливаются из снимка, взятого до claim.
func (r *EquipmentRepo) RevertPeriodicTaskClaim(ctx context.Context, tx Tx, id uuid.UUID, realmID uuid.UUID, scheduledAt time.Time, lastAssignmentID *uuid.UUID) error {
	query := fmt.Sprintf(`UPDATE %s SET
		status = 'pending', ticket_id = NULL, created_at = NULL, next_scheduled_at = NULL,
		scheduled_at = $3, last_assignment_id = $4
		WHERE id = $1 AND realm_id = $2 AND status = 'created'`,
		Tables.EquipmentPeriodicTaskInstances)

	_, err := r.getExec(tx).Exec(ctx, query, id, realmID, scheduledAt, lastAssignmentID)
	if err != nil {
		return MapError(fmt.Errorf("failed to revert periodic task claim: %w", err))
	}
	return nil
}

// SetPeriodicTaskInstanceTicket привязывает созданную заявку к экземпляру и
// проставляет next_scheduled_at — момент следующего запуска (расписание + период).
// nil — следующий запуск рассчитается по завершении заявки (base_mode = completion).
func (r *EquipmentRepo) SetPeriodicTaskInstanceTicket(ctx context.Context, tx Tx, instance *models.EquipmentPeriodicTaskInstance, ticketID uuid.UUID, nextScheduledAt *time.Time) error {
	query := fmt.Sprintf(`UPDATE %s SET
		status = 'created', ticket_id = $2, created_at = NOW(), next_scheduled_at = $3
		WHERE id = $1 AND realm_id = $4 AND status = 'created'`,
		Tables.EquipmentPeriodicTaskInstances)

	result, err := r.getExec(tx).Exec(ctx, query, instance.ID, ticketID, nextScheduledAt, instance.RealmID)
	if err != nil {
		return MapError(fmt.Errorf("failed to set periodic task instance ticket: %w", err))
	}
	if result.RowsAffected() == 0 {
		return models.ErrNotFound
	}
	return nil
}

// GetPeriodicTaskInstanceByTicketID возвращает экземпляр, породивший заявку.
// nil без ошибки — заявка не связана с периодической задачей.
func (r *EquipmentRepo) GetPeriodicTaskInstanceByTicketID(ctx context.Context, ticketID uuid.UUID) (*models.EquipmentPeriodicTaskInstance, error) {
	query := fmt.Sprintf(`SELECT 
		i.id, i.realm_id, i.template_id, i.equipment_id, i.ticket_id,
		i.status, i.scheduled_at, i.created_at, i.next_scheduled_at,
		i.last_assignment_id, i.created_by,
		COALESCE(eq.name, '') AS equipment_name,
		COALESCE(t.title, '') AS ticket_title,
		COALESCE(t.ticket_number, 0) AS ticket_number
	FROM %s i
	LEFT JOIN %s eq ON eq.id = i.equipment_id
	LEFT JOIN %s t ON t.id = i.ticket_id
	WHERE i.ticket_id = $1
	ORDER BY i.created_at DESC NULLS LAST LIMIT 1`,
		Tables.EquipmentPeriodicTaskInstances, Tables.Equipment, Tables.Tickets)

	var i models.EquipmentPeriodicTaskInstance
	if err := r.db.QueryRow(ctx, query, ticketID).Scan(
		&i.ID, &i.RealmID, &i.TemplateID, &i.EquipmentID, &i.TicketID,
		&i.Status, &i.ScheduledAt, &i.CreatedAt, &i.NextScheduledAt,
		&i.LastAssignmentID, &i.CreatedBy,
		&i.EquipmentName, &i.TicketTitle, &i.TicketNumber,
	); err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, MapError(fmt.Errorf("failed to query periodic task instance by ticket: %w", err))
	}
	return &i, nil
}

// SetPeriodicTaskInstanceNextScheduledAt проставляет next_scheduled_at, только
// если он ещё не задан: повторное завершение (resolved → closed) не создаёт
// вторую цепочку. true — значение записано впервые.
func (r *EquipmentRepo) SetPeriodicTaskInstanceNextScheduledAt(ctx context.Context, tx Tx, id uuid.UUID, realmID uuid.UUID, nextAt time.Time) (bool, error) {
	query := fmt.Sprintf(`UPDATE %s SET next_scheduled_at = $3
		WHERE id = $1 AND realm_id = $2 AND status = 'created' AND next_scheduled_at IS NULL`,
		Tables.EquipmentPeriodicTaskInstances)

	result, err := r.getExec(tx).Exec(ctx, query, id, realmID, nextAt)
	if err != nil {
		return false, MapError(fmt.Errorf("failed to set periodic task next scheduled at: %w", err))
	}
	return result.RowsAffected() > 0, nil
}

// ReschedulePendingInstance переписывает расписание pending-экземпляра
// (ручной запуск с shift=true).
func (r *EquipmentRepo) ReschedulePendingInstance(ctx context.Context, tx Tx, instance *models.EquipmentPeriodicTaskInstance, scheduledAt time.Time) error {
	query := fmt.Sprintf(`UPDATE %s SET scheduled_at = $2, last_assignment_id = $3
		WHERE id = $1 AND realm_id = $4 AND status = 'pending'`,
		Tables.EquipmentPeriodicTaskInstances)

	result, err := r.getExec(tx).Exec(ctx, query, instance.ID, instance.RealmID, scheduledAt, instance.LastAssignmentID)
	if err != nil {
		return MapError(fmt.Errorf("failed to reschedule pending periodic task: %w", err))
	}
	if result.RowsAffected() == 0 {
		return models.ErrNotFound
	}
	return nil
}
