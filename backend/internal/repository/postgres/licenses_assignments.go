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
	return fmt.Sprintf(`SELECT a.id, a.realm_id, a.license_id, a.holder_user_id, a.holder_name,
			%s AS holder_user_full_name,
			a.equipment_id, COALESCE(eq.name, '') AS equipment_name,
			a.site_id, COALESCE(s.name, '') AS site_name,
			a.seats, a.assigned_at, a.returned_at, a.assigned_by,
			%s AS assigned_by_name, a.comment
		FROM %s a
		LEFT JOIN %s hu ON hu.id = a.holder_user_id
		LEFT JOIN %s eq ON eq.id = a.equipment_id
		LEFT JOIN %s s ON s.id = a.site_id
		LEFT JOIN %s ab ON ab.id = a.assigned_by`,
		fullNameSQL("hu"), fullNameSQL("ab"),
		Tables.LicenseAssignments, Tables.Users, Tables.Equipment, Tables.Sites, Tables.Users)
}

func scanLicenseAssignment(row rowScanner) (*models.LicenseAssignment, error) {
	a := &models.LicenseAssignment{}
	var holderFullName, equipmentName, siteName, assignedByName *string
	if err := row.Scan(&a.ID, &a.RealmID, &a.LicenseID, &a.HolderUserID, &a.HolderName,
		&holderFullName,
		&a.EquipmentID, &equipmentName,
		&a.SiteID, &siteName,
		&a.Seats, &a.AssignedAt, &a.ReturnedAt, &a.AssignedBy,
		&assignedByName, &a.Comment); err != nil {
		return nil, err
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

	query := fmt.Sprintf(`INSERT INTO %s (id, realm_id, license_id, holder_user_id, holder_name,
			equipment_id, site_id, seats, assigned_at, assigned_by, comment)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
		Tables.LicenseAssignments)
	_, err = exec.Exec(ctx, query,
		id, dto.RealmID, dto.LicenseID, dto.HolderUserID, dto.HolderName,
		dto.EquipmentID, dto.SiteID, dto.Seats, assignedAt, assignedBy, dto.Comment)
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
