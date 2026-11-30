package postgres

import (
	"context"
	"fmt"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type SiteRepo struct {
	db *pgxpool.Pool
}

func NewSiteRepo(db *pgxpool.Pool) *SiteRepo {
	return &SiteRepo{
		db: db,
	}
}

type Sites interface {
	GetByID(ctx context.Context, req *models.GetSiteByIdDTO) (*models.Site, error)
	Get(ctx context.Context, dto *models.GetSitesDTO) ([]*models.Site, error)
	Create(ctx context.Context, dto *models.SiteDTO) error
	Update(ctx context.Context, dto *models.SiteDTO) error
	SetArchived(ctx context.Context, dto *models.ArchiveSiteDTO) error
	Delete(ctx context.Context, dto *models.DelSiteDTO) error
	// HasActiveTickets сообщает, что к площадке привязаны активные заявки.
	HasActiveTickets(ctx context.Context, id uuid.UUID) (bool, error)
	// HasEquipment сообщает, что к площадке или её расположениям привязано оборудование.
	HasEquipment(ctx context.Context, id uuid.UUID) (bool, error)
}

func (r *SiteRepo) GetByID(ctx context.Context, req *models.GetSiteByIdDTO) (*models.Site, error) {
	query := fmt.Sprintf(`SELECT s.id, s.name, s.address, s.is_archived, s.is_hidden,
		(SELECT COUNT(*) FROM %s sl WHERE sl.site_id = s.id AND NOT sl.is_archived) AS locations_count,
		s.created_at, s.updated_at
		FROM %s s WHERE s.id = $1`,
		Tables.SiteLocations, Tables.Sites,
	)

	site := &models.Site{}
	err := r.db.QueryRow(ctx, query, req.ID).Scan(
		&site.ID,
		&site.Name,
		&site.Address,
		&site.IsArchived,
		&site.IsHidden,
		&site.LocationsCount,
		&site.CreatedAt,
		&site.UpdatedAt,
	)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	return site, nil
}

func (r *SiteRepo) Get(ctx context.Context, dto *models.GetSitesDTO) ([]*models.Site, error) {
	where := ""
	if dto == nil || !dto.IncludeHidden {
		where = "WHERE NOT s.is_hidden"
	}

	query := fmt.Sprintf(`SELECT s.id, s.name, s.address, s.is_archived, s.is_hidden,
		(SELECT COUNT(*) FROM %s sl WHERE sl.site_id = s.id AND NOT sl.is_archived) AS locations_count,
		s.created_at, s.updated_at
		FROM %s s %s ORDER BY s.name`,
		Tables.SiteLocations, Tables.Sites, where,
	)

	data := []*models.Site{}
	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	defer rows.Close()

	for rows.Next() {
		item := &models.Site{}
		if err := rows.Scan(&item.ID, &item.Name, &item.Address, &item.IsArchived, &item.IsHidden, &item.LocationsCount, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, MapError(fmt.Errorf("scan row error: %w", err))
		}
		data = append(data, item)
	}
	if err := rows.Err(); err != nil {
		return nil, MapError(fmt.Errorf("rows iteration error: %w", err))
	}

	return data, nil
}

func (r *SiteRepo) Create(ctx context.Context, dto *models.SiteDTO) error {
	query := fmt.Sprintf(`INSERT INTO %s (id, name, address, is_hidden) VALUES ($1, $2, $3, $4)`, Tables.Sites)
	dto.ID = uuid.New()

	_, err := r.db.Exec(ctx, query, dto.ID, dto.Name, dto.Address, dto.IsHidden)
	if err != nil {
		return MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	return nil
}

func (r *SiteRepo) Update(ctx context.Context, dto *models.SiteDTO) error {
	query := fmt.Sprintf(`UPDATE %s SET name=$2, address=$3, is_hidden=$4 WHERE id=$1`, Tables.Sites)

	_, err := r.db.Exec(ctx, query, dto.ID, dto.Name, dto.Address, dto.IsHidden)
	if err != nil {
		return MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	return nil
}

func (r *SiteRepo) SetArchived(ctx context.Context, dto *models.ArchiveSiteDTO) error {
	query := fmt.Sprintf(`UPDATE %s SET is_archived=$2, updated_at=NOW() WHERE id=$1`, Tables.Sites)

	res, err := r.db.Exec(ctx, query, dto.ID, dto.IsArchived)
	if err != nil {
		return MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	if res.RowsAffected() == 0 {
		return models.ErrNotFound
	}
	return nil
}

func (r *SiteRepo) Delete(ctx context.Context, dto *models.DelSiteDTO) error {
	query := fmt.Sprintf(`DELETE FROM %s WHERE id = $1`, Tables.Sites)

	_, err := r.db.Exec(ctx, query, dto.ID)
	if err != nil {
		return MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	return nil
}

func (r *SiteRepo) HasActiveTickets(ctx context.Context, id uuid.UUID) (bool, error) {
	query := fmt.Sprintf(`SELECT EXISTS (
		SELECT 1 FROM %s WHERE site_id = $1 AND status IN ('open', 'in_progress', 'pending', 'on_hold')
	)`, Tables.Tickets)

	var exists bool
	if err := r.db.QueryRow(ctx, query, id).Scan(&exists); err != nil {
		return false, MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	return exists, nil
}

func (r *SiteRepo) HasEquipment(ctx context.Context, id uuid.UUID) (bool, error) {
	query := fmt.Sprintf(`SELECT EXISTS (
		SELECT 1 FROM %s WHERE site_id = $1
		UNION ALL
		SELECT 1 FROM %s e
		JOIN %s sl ON sl.id = e.location_id
		WHERE sl.site_id = $1
	)`, Tables.Equipment, Tables.Equipment, Tables.SiteLocations)

	var exists bool
	if err := r.db.QueryRow(ctx, query, id).Scan(&exists); err != nil {
		return false, MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	return exists, nil
}
