package postgres

import (
	"context"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/jackc/pgx/v5/pgxpool"
)

// StatisticsRepo — агрегаты статистики заявок. Живёт отдельно от TicketRepo:
// только читает по таблице tickets (и связанным справочникам), транзакции не
// использует, поэтому держит лишь пул.
type StatisticsRepo struct {
	db *pgxpool.Pool
}

func NewStatisticsRepo(db *pgxpool.Pool) *StatisticsRepo {
	return &StatisticsRepo{
		db: db,
	}
}

type Statistics interface {
	GetStatisticsSummary(ctx context.Context, query models.StatisticsQuery) (*models.StatisticsSummary, error)
	GetStatisticsByStatus(ctx context.Context, query models.StatisticsQuery) ([]*models.StatusBucket, error)
	GetStatisticsByDimension(ctx context.Context, query models.StatisticsQuery) ([]*models.StatisticsBucket, error)
	GetStatisticsByOwner(ctx context.Context, query models.StatisticsQuery) ([]*models.StatisticsBreakdownBucket, error)
	GetStatisticsWorkload(ctx context.Context, query models.StatisticsQuery) ([]*models.WorkloadBucket, error)
	GetStatisticsTrend(ctx context.Context, query models.StatisticsQuery) ([]*models.TrendPoint, error)
	GetStatisticsAgeBuckets(ctx context.Context, query models.StatisticsQuery) ([]*models.StatisticsAgeBucket, error)
	GetStatisticsFirstResponse(ctx context.Context, query models.StatisticsQuery) (*models.StatisticsFirstResponse, error)
	GetStatisticsTickets(ctx context.Context, query models.StatisticsTicketsQuery) ([]*models.Ticket, int, error)
	GetKpiTickets(ctx context.Context, query models.StatisticsKpiQuery) ([]*models.Ticket, int, error)

	// GetEquipmentStatItems — единицы оборудования (кроме written_off) для
	// статистики оборудования.
	GetEquipmentStatItems(ctx context.Context, q models.EquipmentStatQuery) ([]*models.EquipmentStatItem, int, error)
	// GetLicenseStatItems — лицензии для статистики лицензий.
	GetLicenseStatItems(ctx context.Context, q models.LicenseStatQuery) ([]*models.LicenseStatItem, int, error)
}
