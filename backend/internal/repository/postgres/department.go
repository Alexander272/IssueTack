package postgres

import (
	"context"
	"fmt"
	"strings"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type DepartmentRepo struct {
	db *pgxpool.Pool
}

func NewDepartmentRepo(db *pgxpool.Pool) *DepartmentRepo {
	return &DepartmentRepo{db: db}
}

// Departments — справочник отделов (оргструктура заказчиков, привязка к площадке).
type Departments interface {
	GetByID(ctx context.Context, id uuid.UUID) (*models.Department, error)
	Get(ctx context.Context, dto *models.GetDepartmentsDTO) ([]*models.Department, error)
	Create(ctx context.Context, dto *models.DepartmentDTO) error
	Update(ctx context.Context, dto *models.DepartmentDTO) error
	Delete(ctx context.Context, dto *models.DelDepartmentDTO) error
}

func departmentSelect() string {
	return fmt.Sprintf(`SELECT d.id, d.site_id, COALESCE(s.name, '') AS site_name, d.name, d.abbreviation, d.created_at, d.updated_at
		FROM %s d
		LEFT JOIN %s s ON s.id = d.site_id`, Tables.Departments, Tables.Sites)
}

func scanDepartmentRow(rows interface {
	Scan(dest ...any) error
}) (*models.Department, error) {
	item := &models.Department{}
	if err := rows.Scan(&item.ID, &item.SiteID, &item.SiteName, &item.Name, &item.Abbreviation, &item.CreatedAt, &item.UpdatedAt); err != nil {
		return nil, err
	}
	return item, nil
}

func (r *DepartmentRepo) GetByID(ctx context.Context, id uuid.UUID) (*models.Department, error) {
	query := departmentSelect() + " WHERE d.id = $1"
	row := r.db.QueryRow(ctx, query, id)
	item, err := scanDepartmentRow(row)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	return item, nil
}

func (r *DepartmentRepo) Get(ctx context.Context, dto *models.GetDepartmentsDTO) ([]*models.Department, error) {
	w := &whereBuilder{}
	if dto != nil && dto.SiteID != nil {
		eq(w, "d.site_id", dto.SiteID)
	}

	query := departmentSelect()
	if len(w.clauses) > 0 {
		query += " WHERE " + strings.Join(w.clauses, " AND ")
	}
	query += " ORDER BY s.name, d.name"

	data := []*models.Department{}
	rows, err := r.db.Query(ctx, query, w.args...)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	defer rows.Close()

	for rows.Next() {
		item, err := scanDepartmentRow(rows)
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

func (r *DepartmentRepo) Create(ctx context.Context, dto *models.DepartmentDTO) error {
	query := fmt.Sprintf(`INSERT INTO %s (id, site_id, name, abbreviation) VALUES ($1, $2, $3, $4)`, Tables.Departments)
	dto.ID = new(uuid.UUID)
	*dto.ID = uuid.New()

	_, err := r.db.Exec(ctx, query, *dto.ID, dto.SiteID, dto.Name, dto.Abbreviation)
	if err != nil {
		return MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	return nil
}

func (r *DepartmentRepo) Update(ctx context.Context, dto *models.DepartmentDTO) error {
	if dto.ID == nil {
		return models.ErrInvalidInput
	}
	query := fmt.Sprintf(`UPDATE %s SET site_id=$2, name=$3, abbreviation=$4, updated_at=NOW() WHERE id=$1`, Tables.Departments)

	res, err := r.db.Exec(ctx, query, *dto.ID, dto.SiteID, dto.Name, dto.Abbreviation)
	if err != nil {
		return MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	if res.RowsAffected() == 0 {
		return models.ErrNotFound
	}
	return nil
}

func (r *DepartmentRepo) Delete(ctx context.Context, dto *models.DelDepartmentDTO) error {
	query := fmt.Sprintf(`DELETE FROM %s WHERE id = $1`, Tables.Departments)

	res, err := r.db.Exec(ctx, query, dto.ID)
	if err != nil {
		return MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	if res.RowsAffected() == 0 {
		return models.ErrNotFound
	}
	return nil
}
