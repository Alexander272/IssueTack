package postgres

import (
	"context"
	"fmt"
	"strings"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
)

// equipmentStatSelect — выборка единиц оборудования без WHERE: фильтры
// (realm_id, status в пяти учитываемых, quantity_tracked, site_id)
// добавляются через whereBuilder в GetEquipmentStatItems.
// Колонки фиксированы и синхронизированы со scanEquipmentStatRow ниже.
func equipmentStatSelect() string {
	return fmt.Sprintf(`SELECT
		e.id, e.name, e.status, e.type_id, e.is_kit,
		COALESCE(et.name, '') AS type_name,
		e.site_id, COALESCE(s.name, '') AS site_name,
		COALESCE(
			CASE
				WHEN e.holder_user_id IS NOT NULL THEN COALESCE(NULLIF(TRIM(u.last_name || ' ' || u.first_name), ''), u.username)
				WHEN NULLIF(TRIM(e.holder_name), '') IS NOT NULL THEN e.holder_name
				ELSE 'Без ответственного'
			END,
			'Без ответственного'
		) AS responsible,
		e.commissioned_at::text AS commissioned_at,
		e.warranty_until::text AS warranty_until,
		e.serial_number, e.inventory_number
	FROM %s e
	LEFT JOIN %s et ON et.id = e.type_id
	LEFT JOIN %s s ON s.id = e.site_id
	LEFT JOIN %s u ON u.id = e.holder_user_id`,
		Tables.Equipment, Tables.EquipmentTypes, Tables.Sites, Tables.Users)
}

// licenseStatSelect — выборка лицензий без WHERE: фильтры (realm_id,
// site_id) добавляются через whereBuilder. used_seats — сумма открытых
// выдач лицензии.
func licenseStatSelect() string {
	return fmt.Sprintf(`SELECT
		l.id, l.name, l.expires_at::text AS expires_at, l.term_months,
		l.total_seats,
		l.category_id, COALESCE(cat.name, '') AS category_name,
		l.site_id, COALESCE(s.name, '') AS site_name,
		COALESCE((SELECT SUM(a.seats) FROM %s a
			WHERE a.license_id = l.id AND a.returned_at IS NULL), 0) AS used_seats,
		COALESCE(l.vendor, '') AS vendor, COALESCE(l.edition, '') AS edition,
		l.is_defective
	FROM %s l
	LEFT JOIN %s cat ON cat.id = l.category_id
	LEFT JOIN %s s ON s.id = l.site_id`,
		Tables.LicenseAssignments, Tables.Licenses, Tables.LicenseCategories, Tables.Sites)
}

// GetEquipmentStatItems возвращает единицы оборудования пяти учитываемых
// статусов без количественного учёта, отфильтрованные по realm_id и
// опционально site_id. written_off и out_of_stock сюда не попадают.
func (r *StatisticsRepo) GetEquipmentStatItems(ctx context.Context, q models.EquipmentStatQuery) ([]*models.EquipmentStatItem, int, error) {
	w := &whereBuilder{}
	eq(w, "e.realm_id", &q.RealmID)
	if q.SiteID != nil {
		eq(w, "e.site_id", q.SiteID)
	}
	w.add("e.status IN ('in_use', 'in_stock', 'repair', 'defective', 'reserved')")
	// Количественный учёт в статистику оборудования не входит (см. docs/statistics.md).
	w.add("COALESCE(e.quantity_tracked, false) = false")

	query := fmt.Sprintf("%s WHERE %s", equipmentStatSelect(), strings.Join(w.clauses, " AND "))
	rows, err := r.db.Query(ctx, query, w.args...)
	if err != nil {
		return nil, 0, MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	defer rows.Close()

	data := []*models.EquipmentStatItem{}
	for rows.Next() {
		var item models.EquipmentStatItem
		if err := rows.Scan(
			&item.ID, &item.Name, &item.Status, &item.TypeID, &item.IsKit,
			&item.TypeName, &item.SiteID, &item.SiteName,
			&item.Responsible, &item.CommissionedAt, &item.WarrantyUntil,
			&item.SerialNumber, &item.InventoryNumber,
		); err != nil {
			return nil, 0, MapError(fmt.Errorf("scan row error: %w", err))
		}
		data = append(data, &item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, MapError(fmt.Errorf("rows iteration error: %w", err))
	}
	return data, len(data), nil
}

// GetLicenseStatItems возвращает все лицензии, отфильтрованные по
// realm_id и опционально site_id.
func (r *StatisticsRepo) GetLicenseStatItems(ctx context.Context, q models.LicenseStatQuery) ([]*models.LicenseStatItem, int, error) {
	w := &whereBuilder{}
	eq(w, "l.realm_id", &q.RealmID)
	if q.SiteID != nil {
		eq(w, "l.site_id", q.SiteID)
	}

	query := fmt.Sprintf("%s WHERE %s", licenseStatSelect(), strings.Join(w.clauses, " AND "))
	rows, err := r.db.Query(ctx, query, w.args...)
	if err != nil {
		return nil, 0, MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	defer rows.Close()

	data := []*models.LicenseStatItem{}
	for rows.Next() {
		var (
			item      models.LicenseStatItem
			usedSeats int
		)
		if err := rows.Scan(
			&item.ID, &item.Name, &item.ExpiresAt, &item.TermMonths,
			&item.TotalSeats, &item.CategoryID, &item.CategoryName,
			&item.SiteID, &item.SiteName, &usedSeats, &item.Vendor, &item.Edition, &item.IsDefective,
		); err != nil {
			return nil, 0, MapError(fmt.Errorf("scan row error: %w", err))
		}
		item.UsedSeats = usedSeats
		data = append(data, &item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, MapError(fmt.Errorf("rows iteration error: %w", err))
	}
	return data, len(data), nil
}
