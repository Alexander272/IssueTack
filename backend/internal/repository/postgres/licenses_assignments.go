package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// licenseAssignmentSelectBase — выдача со справочными подписями (ФИО
// держателя, площадка, оборудование, кто выдал), как у equipment.
func licenseAssignmentSelectBase() string {
	return fmt.Sprintf(`SELECT a.id, a.realm_id, a.license_id, a.holder_user_id, a.holder_name, a.department_id, COALESCE(d.name, '') AS department_name,
			%s AS holder_user_full_name,
			a.equipment_id, COALESCE(eq.name, '') AS equipment_name,
			a.site_id, COALESCE(s.name, '') AS site_name,
			a.seats, a.assigned_at, a.returned_at, a.assigned_by,
			%s AS assigned_by_name, a.comment,
			a.transferred_from_id,
			COALESCE(NULLIF(%s, ''), NULLIF(prev.holder_name, ''), COALESCE(peq.name, '')) AS transferred_from_holder_name
		FROM %s a
		LEFT JOIN %s hu ON hu.id = a.holder_user_id
		LEFT JOIN %s eq ON eq.id = a.equipment_id
		LEFT JOIN %s s ON s.id = a.site_id
		LEFT JOIN %s ab ON ab.id = a.assigned_by
		LEFT JOIN %s prev ON prev.id = a.transferred_from_id
		LEFT JOIN %s pu ON pu.id = prev.holder_user_id
		LEFT JOIN %s peq ON peq.id = prev.equipment_id
		LEFT JOIN %s d ON d.id = a.department_id`,
		fullNameSQL("hu"), fullNameSQL("ab"), fullNameSQL("pu"),
		Tables.LicenseAssignments, Tables.Users, Tables.Equipment, Tables.Sites, Tables.Users,
		Tables.LicenseAssignments, Tables.Users, Tables.Equipment, Tables.Departments)
}

func scanLicenseAssignment(row rowScanner) (*models.LicenseAssignment, error) {
	a := &models.LicenseAssignment{}
	var holderFullName, equipmentName, siteName, assignedByName, transferredFromName *string
	if err := row.Scan(&a.ID, &a.RealmID, &a.LicenseID, &a.HolderUserID, &a.HolderName, &a.DepartmentID, &a.DepartmentName,
		&holderFullName,
		&a.EquipmentID, &equipmentName,
		&a.SiteID, &siteName,
		&a.Seats, &a.AssignedAt, &a.ReturnedAt, &a.AssignedBy,
		&assignedByName, &a.Comment,
		&a.TransferredFromID, &transferredFromName); err != nil {
		return nil, err
	}
	if transferredFromName != nil {
		a.TransferredFromHolderName = *transferredFromName
	}
	if holderFullName != nil {
		a.HolderFullName = *holderFullName
	}
	if equipmentName != nil {
		a.EquipmentName = *equipmentName
	}
	if siteName != nil {
		a.SiteName = *siteName
	}
	if assignedByName != nil {
		a.AssignedByName = *assignedByName
	}
	return a, nil
}

// Assign выдаёт места в переданной транзакции: строка лицензии блокируется
// FOR UPDATE, занятые места пересчитываются под блокировкой — параллельные
// выдачи не могут вместе превысить total_seats (0 — без лимита).
func (r *LicenseRepo) Assign(ctx context.Context, tx Tx, dto *models.AssignLicenseDTO) (*models.LicenseAssignment, error) {
	exec := r.getExec(tx)

	var totalSeats, usedSeats int
	err := exec.QueryRow(ctx, fmt.Sprintf(`SELECT l.total_seats,
			COALESCE((SELECT SUM(a.seats) FROM %s a WHERE a.license_id = l.id AND a.returned_at IS NULL), 0)
		FROM %s l WHERE l.id = $1 AND l.realm_id = $2 FOR UPDATE OF l`,
		Tables.LicenseAssignments, Tables.Licenses), dto.LicenseID, dto.RealmID).Scan(&totalSeats, &usedSeats)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, models.ErrNotFound
	}
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to lock license: %w", err))
	}
	if totalSeats > 0 && usedSeats+dto.Seats > totalSeats {
		return nil, models.ErrLicenseSeatsExceeded
	}

	id := uuid.New()
	assignedAt := time.Now().UTC()
	if dto.AssignedAt != nil {
		assignedAt = *dto.AssignedAt
	}
	var assignedBy *uuid.UUID
	if dto.Actor != nil {
		assignedBy = &dto.Actor.ID
	}

	query := fmt.Sprintf(`INSERT INTO %s (id, realm_id, license_id, holder_user_id, holder_name, department_id,
			equipment_id, site_id, seats, assigned_at, assigned_by, comment)
		VALUES ($1, $2, $3, $4, $5, COALESCE($12, (SELECT department_id FROM %s WHERE id = $4)), $6, $7, $8, $9, $10, $11)`,
		Tables.LicenseAssignments, Tables.Users)
	_, err = exec.Exec(ctx, query,
		id, dto.RealmID, dto.LicenseID, dto.HolderUserID, dto.HolderName,
		dto.EquipmentID, dto.SiteID, dto.Seats, assignedAt, assignedBy, dto.Comment, dto.DepartmentID)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to create license assignment: %w", err))
	}

	row := exec.QueryRow(ctx, licenseAssignmentSelectBase()+` WHERE a.id = $1`, id)
	return scanLicenseAssignment(row)
}

func (r *LicenseRepo) ReturnAssignment(ctx context.Context, tx Tx, dto *models.ReturnLicenseDTO) error {
	exec := r.getExec(tx)

	var returnedAt *time.Time
	err := exec.QueryRow(ctx, fmt.Sprintf(`SELECT returned_at FROM %s WHERE id = $1 AND realm_id = $2`,
		Tables.LicenseAssignments), dto.AssignmentID, dto.RealmID).Scan(&returnedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return models.ErrNotFound
	}
	if err != nil {
		return MapError(fmt.Errorf("failed to load license assignment: %w", err))
	}
	if returnedAt != nil {
		return models.ErrLicenseAssignmentClosed
	}

	at := time.Now().UTC()
	if dto.ReturnedAt != nil {
		at = *dto.ReturnedAt
	}
	query := fmt.Sprintf(`UPDATE %s SET returned_at = $3, comment = CASE WHEN $4 = '' THEN comment ELSE $4 END
		WHERE id = $1 AND realm_id = $2 AND returned_at IS NULL`, Tables.LicenseAssignments)
	res, err := exec.Exec(ctx, query, dto.AssignmentID, dto.RealmID, at, dto.Comment)
	if err != nil {
		return MapError(fmt.Errorf("failed to return license assignment: %w", err))
	}
	if res.RowsAffected() == 0 {
		return models.ErrLicenseAssignmentClosed
	}
	return nil
}

// LinkHolder привязывает свободную выдачу к сотруднику или оборудованию:
// заданное поле ставится, свободное имя очищается. Вызывающий сервис уже
// проверил, что выдача открыта и именно свободная.
func (r *LicenseRepo) LinkHolder(ctx context.Context, tx Tx, realmID, assignmentID uuid.UUID, holderUserID, equipmentID *uuid.UUID) error {
	query := fmt.Sprintf(`UPDATE %s SET
			holder_user_id = COALESCE($3, holder_user_id),
			equipment_id = COALESCE($4, equipment_id),
			holder_name = ''
		WHERE id = $1 AND realm_id = $2 AND returned_at IS NULL`, Tables.LicenseAssignments)
	res, err := r.getExec(tx).Exec(ctx, query, assignmentID, realmID, holderUserID, equipmentID)
	if err != nil {
		return MapError(fmt.Errorf("failed to link license assignment holder: %w", err))
	}
	if res.RowsAffected() == 0 {
		return models.ErrNotFound
	}
	return nil
}

// SplitAssignment заменяет одну открытую выдачу несколькими (по 1 месту):
// оригинал удаляется, части наследуют его площадку, дату и комментарий.
// Лимит мест проверяется под блокировкой лицензии с учётом освобождаемых
// мест оригинала.
func (r *LicenseRepo) SplitAssignment(ctx context.Context, tx Tx, realmID, licenseID, assignmentID uuid.UUID, actorID *uuid.UUID, parts []models.LicenseHolderInput) ([]*models.LicenseAssignment, error) {
	exec := r.getExec(tx)

	var totalSeats, usedSeats int
	err := exec.QueryRow(ctx, fmt.Sprintf(`SELECT l.total_seats,
			COALESCE((SELECT SUM(a.seats) FROM %s a WHERE a.license_id = l.id AND a.returned_at IS NULL), 0)
		FROM %s l WHERE l.id = $1 AND l.realm_id = $2 FOR UPDATE OF l`,
		Tables.LicenseAssignments, Tables.Licenses), licenseID, realmID).Scan(&totalSeats, &usedSeats)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, models.ErrNotFound
	}
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to lock license: %w", err))
	}

	var origSeats int
	var assignedAt time.Time
	var siteID *uuid.UUID
	var comment string
	var returnedAt *time.Time
	err = exec.QueryRow(ctx, fmt.Sprintf(`SELECT seats, assigned_at, site_id, comment, returned_at FROM %s
		WHERE id = $1 AND license_id = $2 AND realm_id = $3 FOR UPDATE`,
		Tables.LicenseAssignments), assignmentID, licenseID, realmID).
		Scan(&origSeats, &assignedAt, &siteID, &comment, &returnedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, models.ErrNotFound
	}
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to load license assignment: %w", err))
	}
	if returnedAt != nil {
		return nil, models.ErrLicenseAssignmentClosed
	}
	if totalSeats > 0 && usedSeats-origSeats+len(parts) > totalSeats {
		return nil, models.ErrLicenseSeatsExceeded
	}

	if _, err := exec.Exec(ctx, fmt.Sprintf(`DELETE FROM %s WHERE id = $1 AND realm_id = $2`, Tables.LicenseAssignments), assignmentID, realmID); err != nil {
		return nil, MapError(fmt.Errorf("failed to delete split assignment: %w", err))
	}

	created := []*models.LicenseAssignment{}
	for _, part := range parts {
		id := uuid.New()
		query := fmt.Sprintf(`INSERT INTO %s (id, realm_id, license_id, holder_user_id, holder_name, department_id,
				equipment_id, site_id, seats, assigned_at, assigned_by, comment)
			VALUES ($1, $2, $3, $4, $5, COALESCE($12, (SELECT department_id FROM %s WHERE id = $4)), $6, $7, $8, $9, $10, $11)`,
			Tables.LicenseAssignments, Tables.Users)
		if _, err := exec.Exec(ctx, query,
			id, realmID, licenseID, part.HolderUserID, part.HolderName,
			part.EquipmentID, siteID, 1, assignedAt, actorID, comment, part.DepartmentID); err != nil {
			return nil, MapError(fmt.Errorf("failed to create split assignment: %w", err))
		}
		row := exec.QueryRow(ctx, licenseAssignmentSelectBase()+` WHERE a.id = $1`, id)
		item, err := scanLicenseAssignment(row)
		if err != nil {
			return nil, MapError(fmt.Errorf("failed to load split assignment: %w", err))
		}
		created = append(created, item)
	}
	return created, nil
}

func (r *LicenseRepo) GetAssignmentLicenseID(ctx context.Context, realmID, assignmentID uuid.UUID) (uuid.UUID, error) {
	var licenseID uuid.UUID
	err := r.db.QueryRow(ctx, fmt.Sprintf(`SELECT license_id FROM %s WHERE id = $1 AND realm_id = $2`,
		Tables.LicenseAssignments), assignmentID, realmID).Scan(&licenseID)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, models.ErrNotFound
	}
	if err != nil {
		return uuid.Nil, MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	return licenseID, nil
}

func (r *LicenseRepo) GetAssignments(ctx context.Context, realmID, licenseID uuid.UUID) ([]*models.LicenseAssignment, error) {
	query := licenseAssignmentSelectBase() + ` WHERE a.license_id = $1 AND a.realm_id = $2
		ORDER BY (a.returned_at IS NOT NULL), a.assigned_at DESC`
	rows, err := r.db.Query(ctx, query, licenseID, realmID)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	defer rows.Close()

	data := []*models.LicenseAssignment{}
	for rows.Next() {
		a, err := scanLicenseAssignment(rows)
		if err != nil {
			return nil, MapError(fmt.Errorf("scan row error: %w", err))
		}
		data = append(data, a)
	}
	if err := rows.Err(); err != nil {
		return nil, MapError(fmt.Errorf("rows iteration error: %w", err))
	}
	return data, nil
}

func (r *LicenseRepo) GetAssignmentByID(ctx context.Context, realmID, assignmentID uuid.UUID) (*models.LicenseAssignment, error) {
	row := r.db.QueryRow(ctx, licenseAssignmentSelectBase()+` WHERE a.id = $1 AND a.realm_id = $2`, assignmentID, realmID)
	a, err := scanLicenseAssignment(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, models.ErrNotFound
	}
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	return a, nil
}

// TransferAssignment переносит лицензию другому держателю атомарно: строка
// лицензии блокируется, места прежней выдачи освобождаются под новую
// (проверка лимита — по нетто), прежняя строка закрывается, новая ссылается
// на неё через transferred_from_id.
func (r *LicenseRepo) TransferAssignment(ctx context.Context, tx Tx, dto *models.TransferLicenseDTO) (*models.LicenseAssignment, error) {
	exec := r.getExec(tx)

	// Лицензия прежней выдачи и её места — под блокировкой строки лицензии.
	var licenseID uuid.UUID
	var oldSiteID *uuid.UUID
	var oldSeats int
	var oldReturnedAt *time.Time
	err := exec.QueryRow(ctx, fmt.Sprintf(`SELECT license_id, site_id, seats, returned_at
		FROM %s WHERE id = $1 AND realm_id = $2 FOR UPDATE`, Tables.LicenseAssignments),
		dto.AssignmentID, dto.RealmID).Scan(&licenseID, &oldSiteID, &oldSeats, &oldReturnedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, models.ErrNotFound
	}
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to lock assignment: %w", err))
	}
	if oldReturnedAt != nil {
		return nil, models.ErrLicenseAssignmentClosed
	}

	var totalSeats, usedSeats int
	err = exec.QueryRow(ctx, fmt.Sprintf(`SELECT l.total_seats,
			COALESCE((SELECT SUM(a.seats) FROM %s a WHERE a.license_id = l.id AND a.returned_at IS NULL), 0)
		FROM %s l WHERE l.id = $1 AND l.realm_id = $2 FOR UPDATE OF l`,
		Tables.LicenseAssignments, Tables.Licenses), licenseID, dto.RealmID).Scan(&totalSeats, &usedSeats)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to lock license: %w", err))
	}
	newSeats := dto.Seats
	if newSeats <= 0 {
		newSeats = oldSeats
	}
	if totalSeats > 0 && usedSeats-oldSeats+newSeats > totalSeats {
		return nil, models.ErrLicenseSeatsExceeded
	}
	siteID := dto.SiteID
	if siteID == nil {
		siteID = oldSiteID
	}
	at := time.Now().UTC()
	if dto.TransferredAt != nil {
		at = *dto.TransferredAt
	}
	var assignedBy *uuid.UUID
	if dto.Actor != nil {
		assignedBy = &dto.Actor.ID
	}

	// Закрываем прежнюю выдачу моментом переноса.
	if _, err := exec.Exec(ctx, fmt.Sprintf(`UPDATE %s SET returned_at = $3 WHERE id = $1 AND realm_id = $2 AND returned_at IS NULL`,
		Tables.LicenseAssignments), dto.AssignmentID, dto.RealmID, at); err != nil {
		return nil, MapError(fmt.Errorf("failed to close transferred assignment: %w", err))
	}

	id := uuid.New()
	_, err = exec.Exec(ctx, fmt.Sprintf(`INSERT INTO %s (id, realm_id, license_id, holder_user_id, holder_name, department_id,
			equipment_id, site_id, seats, assigned_at, assigned_by, comment, transferred_from_id)
		VALUES ($1, $2, $3, $4, $5, COALESCE($13, (SELECT department_id FROM %s WHERE id = $4)), $6, $7, $8, $9, $10, $11, $12)`,
		Tables.LicenseAssignments, Tables.Users),
		id, dto.RealmID, licenseID, dto.HolderUserID, dto.HolderName, dto.EquipmentID,
		siteID, newSeats, at, assignedBy, dto.Comment, dto.AssignmentID, dto.DepartmentID)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to create transferred assignment: %w", err))
	}

	row := exec.QueryRow(ctx, licenseAssignmentSelectBase()+` WHERE a.id = $1`, id)
	return scanLicenseAssignment(row)
}

// ===== История ключей (смена при продлении) =====

func (r *LicenseRepo) CreateKeyHistory(ctx context.Context, tx Tx, h *models.LicenseKeyHistory) error {
	if h.ID == uuid.Nil {
		h.ID = uuid.New()
	}
	_, err := r.getExec(tx).Exec(ctx, fmt.Sprintf(`INSERT INTO %s (id, realm_id, license_id, old_key, new_key, reason, changed_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`, Tables.LicenseKeyHistory),
		h.ID, h.RealmID, h.LicenseID, h.OldKey, h.NewKey, h.Reason, h.ChangedBy)
	if err != nil {
		return MapError(fmt.Errorf("failed to create key history: %w", err))
	}
	return nil
}

func (r *LicenseRepo) GetKeyHistory(ctx context.Context, realmID, licenseID uuid.UUID) ([]*models.LicenseKeyHistory, error) {
	query := fmt.Sprintf(`SELECT h.id, h.realm_id, h.license_id, h.old_key, h.new_key, h.reason, h.changed_by,
			%s AS changed_by_name, h.created_at
		FROM %s h
		LEFT JOIN %s u ON u.id = h.changed_by
		WHERE h.license_id = $1 AND h.realm_id = $2
		ORDER BY h.created_at DESC`, fullNameSQL("u"), Tables.LicenseKeyHistory, Tables.Users)
	rows, err := r.db.Query(ctx, query, licenseID, realmID)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	defer rows.Close()

	data := []*models.LicenseKeyHistory{}
	for rows.Next() {
		h := &models.LicenseKeyHistory{}
		var name *string
		if err := rows.Scan(&h.ID, &h.RealmID, &h.LicenseID, &h.OldKey, &h.NewKey, &h.Reason, &h.ChangedBy, &name, &h.CreatedAt); err != nil {
			return nil, MapError(fmt.Errorf("scan row error: %w", err))
		}
		if name != nil {
			h.ChangedByName = *name
		}
		data = append(data, h)
	}
	if err := rows.Err(); err != nil {
		return nil, MapError(fmt.Errorf("rows iteration error: %w", err))
	}
	return data, nil
}
