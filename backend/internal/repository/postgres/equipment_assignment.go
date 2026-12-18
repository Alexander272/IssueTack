package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// EquipmentEvents — события жизненного цикла оборудования.
type EquipmentEvents interface {
	CreateEvent(ctx context.Context, tx Tx, e *models.EquipmentEvent) error
	GetEvents(ctx context.Context, realmID, equipmentID uuid.UUID, limit, offset int) ([]*models.EquipmentEvent, error)
}

// EquipmentAssignments — выдачи оборудования и связанные напоминания.
type EquipmentAssignments interface {
	GetOpenAssignment(ctx context.Context, equipmentID uuid.UUID) (*models.EquipmentAssignment, error)
	// GetLastStoredPlace возвращает место последнего периода без держателя — «дом»
	// единицы, куда её ставит возврат.
	GetLastStoredPlace(ctx context.Context, equipmentID uuid.UUID) (*uuid.UUID, *uuid.UUID, error)
	GetAssignmentHistory(ctx context.Context, realmID, equipmentID uuid.UUID) ([]*models.EquipmentAssignment, error)
	// GetDueReturns возвращает открытые выдачи со сроком возврата не позже now:
	// по ним cron шлёт напоминание тому, кто выдал.
	GetDueReturns(ctx context.Context, now time.Time) ([]*models.EquipmentDueReturn, error)
	// GetReturnDueExpiring возвращает открытые выдачи со сроком возврата не позже
	// before. По ним планировщик создаёт заявки по правилу return_due_expiring.
	GetReturnDueExpiring(ctx context.Context, before time.Time) ([]*models.EquipmentDueReturn, error)
	// GetExpiringServiceLife возвращает единицы, у которых срок эксплуатации истекает
	// не позже before (и ещё не списан). Используется планировщиком уведомлений/автозадач.
	GetExpiringServiceLife(ctx context.Context, before time.Time) ([]*models.EquipmentServiceLifeExpiry, error)
	// CanSendEquipmentReminder атомарно проверяет и фиксирует факт периодического
	// напоминания по оборудованию (аналог CanSendReminder для заявок).
	CanSendEquipmentReminder(ctx context.Context, equipmentID uuid.UUID, event string, minInterval time.Duration) (bool, error)
	CreateAssignment(ctx context.Context, tx Tx, a *models.EquipmentAssignment) error
	CloseAssignment(ctx context.Context, tx Tx, id uuid.UUID, at time.Time, comment string) error
	// UpdateOpenPlacementDate переписывает assigned_at открытой строки
	// размещения без держателя (исправление даты ввода у уже размещённой
	// единицы): строка размещения обязана совпадать по дате с
	// commissioned_at, иначе предикат «установлена» её теряет. false — такой
	// строки нет.
	UpdateOpenPlacementDate(ctx context.Context, tx Tx, equipmentID uuid.UUID, at time.Time) (bool, error)
	// GetLastAssignmentForEquipment возвращает последнюю выдачу оборудования.
	GetLastAssignmentForEquipment(ctx context.Context, equipmentID uuid.UUID) (*models.EquipmentAssignment, error)
}

// ===== Выдачи =====

// assignmentSelectBase — выдача со справочными подписями: ФИО держателя (или
// свободный текст holder_name), название площадки и ФИО того, кто выдал. Подписи
// резолвит SQL — как equipmentSelectBase, чтобы клиенту не приходилось тянуть
// справочники реалма ради строки истории.
func assignmentSelectBase() string {
	return fmt.Sprintf(`SELECT a.id, a.equipment_id, a.user_id, a.holder_name, a.department_id, COALESCE(d.name, '') AS department_name, a.site_id, a.location_id,
			COALESCE(sl.name, '') AS location_name,
			a.assigned_at, a.unassigned_at, a.return_due_at, a.assigned_by, a.comment,
			%s AS holder_full_name, s.name AS site_name, %s AS assigned_by_name
		FROM %s a
		LEFT JOIN %s hu ON hu.id = a.user_id
		LEFT JOIN %s s ON s.id = a.site_id
		LEFT JOIN %s sl ON sl.id = a.location_id
		LEFT JOIN %s ab ON ab.id = a.assigned_by
		LEFT JOIN %s d ON d.id = a.department_id`,
		fullNameSQL("hu"), fullNameSQL("ab"),
		Tables.EquipmentAssignments, Tables.Users, Tables.Sites, Tables.SiteLocations, Tables.Users, Tables.Departments)
}

func scanAssignment(row rowScanner) (*models.EquipmentAssignment, error) {
	a := &models.EquipmentAssignment{}
	var holderFullName, siteName, assignedByName *string

	if err := row.Scan(&a.ID, &a.EquipmentID, &a.UserID, &a.HolderName, &a.DepartmentID, &a.DepartmentName, &a.SiteID, &a.LocationID,
		&a.LocationName,
		&a.AssignedAt, &a.UnassignedAt, &a.ReturnDueAt, &a.AssignedBy, &a.Comment,
		&holderFullName, &siteName, &assignedByName); err != nil {
		return nil, err
	}
	if holderFullName != nil {
		a.HolderFullName = *holderFullName
	}
	if siteName != nil {
		a.SiteName = *siteName
	}
	if assignedByName != nil {
		a.AssignedByName = *assignedByName
	}
	return a, nil
}

func (r *EquipmentRepo) GetOpenAssignment(ctx context.Context, equipmentID uuid.UUID) (*models.EquipmentAssignment, error) {
	query := assignmentSelectBase() +
		` WHERE a.equipment_id = $1 AND a.unassigned_at IS NULL ORDER BY a.assigned_at DESC LIMIT 1`

	a, err := scanAssignment(r.db.QueryRow(ctx, query, equipmentID))
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	return a, nil
}

// GetLastStoredPlace отдаёт место последнего «складского» периода единицы — строки
// без держателя. Возврат ставит единицу именно туда: держатель снимается, а место
// берётся не у него, а из периода, когда единица лежала на хранении (место —
// реквизит единицы, оно не приезжает и не уезжает вместе с держателем). Строка
// ищется и открытая, и закрытая: если единица прямо сейчас лежит на складе, её
// место и есть домашнее. Если складского периода не было (единицу завели сразу на
// держателя), возвращается ErrNotFound — вызывающий сам решает, какое место
// поставить.
func (r *EquipmentRepo) GetLastStoredPlace(ctx context.Context, equipmentID uuid.UUID) (*uuid.UUID, *uuid.UUID, error) {
	query := fmt.Sprintf(`SELECT site_id, location_id FROM %s
		WHERE equipment_id = $1 AND user_id IS NULL AND COALESCE(holder_name, '') = ''
		ORDER BY assigned_at DESC LIMIT 1`, Tables.EquipmentAssignments)

	var siteID *uuid.UUID
	var locationID *uuid.UUID
	if err := r.db.QueryRow(ctx, query, equipmentID).Scan(&siteID, &locationID); err != nil {
		return nil, nil, MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	return siteID, locationID, nil
}

func (r *EquipmentRepo) GetAssignmentHistory(ctx context.Context, realmID, equipmentID uuid.UUID) ([]*models.EquipmentAssignment, error) {
	query := assignmentSelectBase() + fmt.Sprintf(` JOIN %s e ON e.id = a.equipment_id
		WHERE a.equipment_id = $1 AND e.realm_id = $2 ORDER BY a.assigned_at DESC`, Tables.Equipment)

	rows, err := r.db.Query(ctx, query, equipmentID, realmID)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	defer rows.Close()

	data := []*models.EquipmentAssignment{}
	for rows.Next() {
		item, err := scanAssignment(rows)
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

// dueReturnSelectBase — общая выборка открытых выдач со сроком возврата.
// Подписи (ФИО держателя/название площадки/название типа) резолвит SQL — как в
// assignmentSelectBase: ни напоминанию, ни автозадаче не нужны справочники
// реалма. Площадка и автор единицы нужны автоматической задаче для заявки.
func dueReturnSelectBase() string {
	return fmt.Sprintf(`SELECT a.id, a.equipment_id, e.realm_id, a.assigned_by,
			COALESCE(%s, a.holder_name, '') AS holder_name,
			a.site_id,
			COALESCE(s.name, '') AS site_name,
			e.name, COALESCE(et.name, '') AS type_name, e.inventory_number,
			a.return_due_at, e.created_by
		FROM %s a
		JOIN %s e ON e.id = a.equipment_id
		LEFT JOIN %s hu ON hu.id = a.user_id
		LEFT JOIN %s s ON s.id = a.site_id
		LEFT JOIN %s et ON et.id = e.type_id`,
		fullNameSQL("hu"), Tables.EquipmentAssignments, Tables.Equipment,
		Tables.Users, Tables.Sites, Tables.EquipmentTypes)
}

func (r *EquipmentRepo) queryDueReturns(ctx context.Context, query string, args ...any) ([]*models.EquipmentDueReturn, error) {
	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to get due returns: %w", err))
	}
	defer rows.Close()

	data := []*models.EquipmentDueReturn{}
	for rows.Next() {
		item := &models.EquipmentDueReturn{}
		if err := rows.Scan(
			&item.AssignmentID, &item.EquipmentID, &item.RealmID, &item.IssuedBy,
			&item.HolderName, &item.SiteID, &item.SiteName, &item.Name, &item.TypeName,
			&item.InventoryNumber, &item.ReturnDueAt, &item.CreatedBy,
		); err != nil {
			return nil, MapError(fmt.Errorf("scan row error: %w", err))
		}
		data = append(data, item)
	}
	if err := rows.Err(); err != nil {
		return nil, MapError(fmt.Errorf("rows iteration error: %w", err))
	}
	return data, nil
}

// GetDueReturns возвращает открытые выдачи со сроком возврата не позже now.
func (r *EquipmentRepo) GetDueReturns(ctx context.Context, now time.Time) ([]*models.EquipmentDueReturn, error) {
	query := dueReturnSelectBase() + `
		WHERE a.unassigned_at IS NULL AND a.return_due_at IS NOT NULL
			AND a.return_due_at <= $1 AND a.assigned_by IS NOT NULL
		ORDER BY a.return_due_at`
	return r.queryDueReturns(ctx, query, now)
}

// GetReturnDueExpiring возвращает открытые выдачи со сроком возврата не позже
// before — горизонт поиска задаёт планировщик. Правило дополнительно сужает
// окно своим days_before.
func (r *EquipmentRepo) GetReturnDueExpiring(ctx context.Context, before time.Time) ([]*models.EquipmentDueReturn, error) {
	query := dueReturnSelectBase() + `
		WHERE a.unassigned_at IS NULL AND a.return_due_at IS NOT NULL
			AND a.return_due_at <= $1 AND a.assigned_by IS NOT NULL
		ORDER BY a.return_due_at`
	return r.queryDueReturns(ctx, query, before)
}

func (r *EquipmentRepo) CreateAssignment(ctx context.Context, tx Tx, a *models.EquipmentAssignment) error {
	if a.ID == uuid.Nil {
		a.ID = uuid.New()
	}
	// department_id: явно переданный отдел либо (для системного держателя)
	// отдел пользователя из его профиля.
	query := fmt.Sprintf(`INSERT INTO %s (id, equipment_id, user_id, holder_name, department_id, site_id, location_id, assigned_at, unassigned_at, return_due_at, assigned_by, comment)
		VALUES ($1, $2, $3, NULLIF($4, ''), COALESCE($12, (SELECT department_id FROM %s WHERE id = $3)), $5, $6, $7, $8, $9, $10, $11)`,
		Tables.EquipmentAssignments, Tables.Users)

	_, err := r.getExec(tx).Exec(ctx, query, a.ID, a.EquipmentID, a.UserID, a.HolderName, a.SiteID, a.LocationID,
		a.AssignedAt, a.UnassignedAt, a.ReturnDueAt, a.AssignedBy, a.Comment, a.DepartmentID)
	if err != nil {
		return MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	return nil
}

// UpdateOpenPlacementDate — см. интерфейс EquipmentAssignments.
func (r *EquipmentRepo) UpdateOpenPlacementDate(ctx context.Context, tx Tx, equipmentID uuid.UUID, at time.Time) (bool, error) {
	query := fmt.Sprintf(`UPDATE %s
		SET assigned_at = $2
		WHERE id = (
			SELECT id FROM %s
			WHERE equipment_id = $1 AND unassigned_at IS NULL
			  AND user_id IS NULL AND (holder_name IS NULL OR holder_name = '')
			ORDER BY assigned_at DESC LIMIT 1
		)
		RETURNING id`,
		Tables.EquipmentAssignments, Tables.EquipmentAssignments)

	var id uuid.UUID
	err := r.getExec(tx).QueryRow(ctx, query, equipmentID, at).Scan(&id)
	if err != nil {
		if err == pgx.ErrNoRows {
			return false, nil
		}
		return false, MapError(fmt.Errorf("failed to update open placement date: %w", err))
	}
	return true, nil
}

func (r *EquipmentRepo) CloseAssignment(ctx context.Context, tx Tx, id uuid.UUID, at time.Time, comment string) error {
	query := fmt.Sprintf(`UPDATE %s SET unassigned_at = $2, comment = CASE WHEN $3 = '' THEN comment ELSE $3 END WHERE id = $1`, Tables.EquipmentAssignments)

	_, err := r.getExec(tx).Exec(ctx, query, id, at, comment)
	if err != nil {
		return MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	return nil
}

// ===== События =====

func (r *EquipmentRepo) CreateEvent(ctx context.Context, tx Tx, e *models.EquipmentEvent) error {
	if e.ID == uuid.Nil {
		e.ID = uuid.New()
	}
	query := fmt.Sprintf(`INSERT INTO %s (id, equipment_id, event_type, operation_id, component_id, old_value, new_value, user_id, comment, assignment_id, closed_assignment_id)
		VALUES ($1, $2, $3, $4, $5, $6::jsonb, $7::jsonb, $8, $9, $10, $11)`, Tables.EquipmentEvents)

	_, err := r.getExec(tx).Exec(ctx, query, e.ID, e.EquipmentID, e.EventType, e.OperationID, e.ComponentID,
		nullableJSON(e.OldValue), nullableJSON(e.NewValue), e.UserID, e.Comment, e.AssignmentID, e.ClosedAssignmentID)
	if err != nil {
		return MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	return nil
}

func (r *EquipmentRepo) GetEvents(ctx context.Context, realmID, equipmentID uuid.UUID, limit, offset int) ([]*models.EquipmentEvent, error) {
	query := fmt.Sprintf(`SELECT ev.id, ev.equipment_id, ev.event_type, ev.operation_id, ev.component_id,
			ev.old_value, ev.new_value, ev.user_id, ev.comment, ev.created_at,
			ev.assignment_id, ev.closed_assignment_id,
			%s AS user_name
		FROM %s ev JOIN %s e ON e.id = ev.equipment_id
		LEFT JOIN %s u ON u.id = ev.user_id
		WHERE ev.equipment_id = $1 AND e.realm_id = $2 ORDER BY ev.created_at DESC`,
		fullNameSQL("u"), Tables.EquipmentEvents, Tables.Equipment, Tables.Users)

	args := []any{equipmentID, realmID}
	if limit > 0 {
		query += " LIMIT $3"
		args = append(args, limit)
		if offset > 0 {
			query += " OFFSET $4"
			args = append(args, offset)
		}
	}

	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	defer rows.Close()

	data := []*models.EquipmentEvent{}
	for rows.Next() {
		item := &models.EquipmentEvent{}
		var userName *string
		if err := rows.Scan(&item.ID, &item.EquipmentID, &item.EventType, &item.OperationID, &item.ComponentID,
			&item.OldValue, &item.NewValue, &item.UserID, &item.Comment, &item.CreatedAt,
			&item.AssignmentID, &item.ClosedAssignmentID, &userName); err != nil {
			return nil, MapError(fmt.Errorf("scan row error: %w", err))
		}
		if userName != nil {
			item.UserName = *userName
		}
		data = append(data, item)
	}
	if err := rows.Err(); err != nil {
		return nil, MapError(fmt.Errorf("rows iteration error: %w", err))
	}
	return data, nil
}

// nullableJSON возвращает nil для пустого jsonb, иначе строку.
func nullableJSON(v []byte) any {
	if len(v) == 0 {
		return nil
	}
	return string(v)
}

// GetLastAssignmentForEquipment возвращает последнюю выдачу оборудования.
// Строка собирается тем же assignmentSelectBase, что и остальные выдачи: иначе
// набор колонок (и их алиасы) разъезжается с scanAssignment, а неполные имена
// колонок в SELECT становятся неоднозначными из-за JOIN'ов справочников.
func (r *EquipmentRepo) GetLastAssignmentForEquipment(ctx context.Context, equipmentID uuid.UUID) (*models.EquipmentAssignment, error) {
	query := assignmentSelectBase() +
		` WHERE a.equipment_id = $1 ORDER BY a.assigned_at DESC LIMIT 1`

	a, err := scanAssignment(r.db.QueryRow(ctx, query, equipmentID))
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, MapError(fmt.Errorf("failed to query last assignment: %w", err))
	}
	return a, nil
}
