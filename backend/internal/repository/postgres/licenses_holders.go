package postgres

import (
	"context"
	"fmt"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// holderAssignmentsWhere собирает условие «открытая выдача лицензии реалма»
// со скоупом категорий актора (ставит сервис в filter.CategoryScopeIDs):
// nil — без ограничений, пустой срез — только лицензии без категории, иначе —
// без категории и из перечисленных. Общее для обоих запросов держателей.
func holderAssignmentsWhere(filter *models.LicenseFilter) (string, []any) {
	args := []any{filter.RealmID}
	where := "a.returned_at IS NULL AND l.realm_id = $1"
	if filter.CategoryScopeIDs != nil {
		if len(filter.CategoryScopeIDs) == 0 {
			where += " AND l.category_id IS NULL"
		} else {
			where += " AND (l.category_id IS NULL OR l.category_id = ANY($2::uuid[]))"
			args = append(args, filter.CategoryScopeIDs)
		}
	}
	return where, args
}

func queryHolderUsers(ctx context.Context, db *pgxpool.Pool, where string, args []any) ([]*models.LicenseHolderUser, error) {
	query := fmt.Sprintf(`
		SELECT DISTINCT u.id, u.last_name, u.first_name, u.username
		FROM %s a
		JOIN %s l ON l.id = a.license_id
		JOIN %s u ON u.id = a.holder_user_id
		WHERE %s
		ORDER BY u.last_name ASC, u.first_name ASC, u.username ASC`,
		Tables.LicenseAssignments, Tables.Licenses, Tables.Users, where)

	rows, err := db.Query(ctx, query, args...)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	defer rows.Close()

	data := []*models.LicenseHolderUser{}
	for rows.Next() {
		item, err := pgx.RowToStructByName[models.LicenseHolderUser](rows)
		if err != nil {
			return nil, MapError(fmt.Errorf("scan row error: %w", err))
		}
		data = append(data, &item)
	}
	if err := rows.Err(); err != nil {
		return nil, MapError(fmt.Errorf("rows iteration error: %w", err))
	}
	return data, nil
}

func queryHolderEquipments(ctx context.Context, db *pgxpool.Pool, where string, args []any) ([]*models.LicenseHolderEquipment, error) {
	query := fmt.Sprintf(`
		SELECT DISTINCT e.id, e.name, COALESCE(et.name, '') AS type_name,
			e.serial_number, e.inventory_number,
			COALESCE(s.name, '') AS site_name, COALESCE(sl.name, '') AS location_name
		FROM %s a
		JOIN %s l ON l.id = a.license_id
		JOIN %s e ON e.id = a.equipment_id
		LEFT JOIN %s et ON et.id = e.type_id
		LEFT JOIN %s s ON s.id = e.site_id
		LEFT JOIN %s sl ON sl.id = e.location_id
		WHERE %s AND e.realm_id = $1
		ORDER BY e.name ASC, e.id ASC`,
		Tables.LicenseAssignments, Tables.Licenses, Tables.Equipment,
		Tables.EquipmentTypes, Tables.Sites, Tables.SiteLocations, where)

	rows, err := db.Query(ctx, query, args...)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	defer rows.Close()

	data := []*models.LicenseHolderEquipment{}
	for rows.Next() {
		item, err := pgx.RowToStructByName[models.LicenseHolderEquipment](rows)
		if err != nil {
			return nil, MapError(fmt.Errorf("scan row error: %w", err))
		}
		data = append(data, &item)
	}
	if err := rows.Err(); err != nil {
		return nil, MapError(fmt.Errorf("rows iteration error: %w", err))
	}
	return data, nil
}

// GetHolders возвращает distinct держателей с открытыми выдачами лицензий
// реалма — сотрудников и устройства для мультиселектов фильтров реестра:
// только реально держащие лицензии, не все пользователи/единицы подряд.
// Скоуп категорий актора ставит сервис в filter.CategoryScopeIDs.
func (r *LicenseRepo) GetHolders(ctx context.Context, filter *models.LicenseFilter) (*models.LicenseHolders, error) {
	where, args := holderAssignmentsWhere(filter)

	users, err := queryHolderUsers(ctx, r.db, where, args)
	if err != nil {
		return nil, err
	}
	equipments, err := queryHolderEquipments(ctx, r.db, where, args)
	if err != nil {
		return nil, err
	}
	return &models.LicenseHolders{Users: users, Equipments: equipments}, nil
}
