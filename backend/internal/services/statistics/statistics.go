package statistics

import (
	"context"
	"fmt"

	"github.com/Alexander272/IssueTrack/backend/internal/dateutil"
	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
)

// Supervisor — узкий срез доступа: проверка «начальник реалма» (IsRealmSupervisor).
type Supervisor interface {
	IsRealmSupervisor(ctx context.Context, userID uuid.UUID, realm string) (bool, error)
}

// StatsRepo — узкий срез репозитория статистики оборудования и лицензий.
type StatsRepo interface {
	GetEquipmentStatItems(ctx context.Context, q models.EquipmentStatQuery) ([]*models.EquipmentStatItem, int, error)
	GetLicenseStatItems(ctx context.Context, q models.LicenseStatQuery) ([]*models.LicenseStatItem, int, error)
}

// Service — сервис статистики оборудования и лицензий. Право доступа:
// только начальник реалма (IsRealmSupervisor) для запрошенного реалма.
// «Сегодня» вычисляется в часовом поясе организации (tickets.working_hours.timezone).
type Service struct {
	repo   StatsRepo
	access Supervisor
	tz     string
}

// New создаёт сервис.
func New(repo StatsRepo, access Supervisor, tz string) *Service {
	return &Service{repo: repo, access: access, tz: tz}
}

// checkRealmSupervisor проверяет право в каждом методе: без него ErrPermissionDenied.
func (s *Service) checkRealmSupervisor(ctx context.Context, actor *models.Actor, realmID uuid.UUID) error {
	if actor == nil || actor.ID == uuid.Nil {
		return models.ErrPermissionDenied
	}
	ok, err := s.access.IsRealmSupervisor(ctx, actor.ID, realmID.String())
	if err != nil {
		return fmt.Errorf("realm supervisor check failed: %w", err)
	}
	if !ok {
		return models.ErrPermissionDenied
	}
	return nil
}

// GetEquipment — агрегаты статистики оборудования.
func (s *Service) GetEquipment(ctx context.Context, actor *models.Actor, realmID uuid.UUID, q models.EquipmentStatQuery) (*models.EquipmentStatistics, error) {
	if err := s.checkRealmSupervisor(ctx, actor, realmID); err != nil {
		return nil, err
	}
	q.RealmID = realmID
	rows, _, err := s.repo.GetEquipmentStatItems(ctx, q)
	if err != nil {
		return nil, err
	}
	today := dateutil.Today(s.tz)
	items := toEquipmentItems(rows, today)
	return buildEquipmentStatistics(items, today), nil
}

// GetEquipmentList — drill-down: фильтр по разрезу (dim/id), limit/offset.
func (s *Service) GetEquipmentList(ctx context.Context, actor *models.Actor, realmID uuid.UUID, q models.EquipmentStatListQuery) ([]*models.EquipmentStatItem, int, error) {
	if err := s.checkRealmSupervisor(ctx, actor, realmID); err != nil {
		return nil, 0, err
	}
	rows, _, err := s.repo.GetEquipmentStatItems(ctx, models.EquipmentStatQuery{RealmID: realmID, SiteID: q.SiteID})
	if err != nil {
		return nil, 0, err
	}
	today := dateutil.Today(s.tz)
	items := toEquipmentItems(rows, today)
	filtered := filterEquipmentItems(items, q, today)
	out, total := paginate(filtered, q.Limit, q.Offset)
	return itemsToEquipmentStatItems(out), total, nil
}

// GetLicenses — агрегаты статистики лицензий.
func (s *Service) GetLicenses(ctx context.Context, actor *models.Actor, realmID uuid.UUID, q models.LicenseStatQuery) (*models.LicenseStatistics, error) {
	if err := s.checkRealmSupervisor(ctx, actor, realmID); err != nil {
		return nil, err
	}
	q.RealmID = realmID
	rows, _, err := s.repo.GetLicenseStatItems(ctx, q)
	if err != nil {
		return nil, err
	}
	today := dateutil.Today(s.tz)
	items := toLicenseItems(rows, today)
	return buildLicenseStatistics(items, today), nil
}

// GetLicensesList — drill-down: фильтр по разрезу (dim/id), limit/offset.
func (s *Service) GetLicensesList(ctx context.Context, actor *models.Actor, realmID uuid.UUID, q models.LicenseStatListQuery) ([]*models.LicenseStatItem, int, error) {
	if err := s.checkRealmSupervisor(ctx, actor, realmID); err != nil {
		return nil, 0, err
	}
	rows, _, err := s.repo.GetLicenseStatItems(ctx, models.LicenseStatQuery{RealmID: realmID, SiteID: q.SiteID})
	if err != nil {
		return nil, 0, err
	}
	today := dateutil.Today(s.tz)
	items := toLicenseItems(rows, today)
	filtered := filterLicenseItems(items, q, today)
	out, total := paginate(filtered, q.Limit, q.Offset)
	return itemsToLicenseStatItems(out), total, nil
}

// EntityStats — интерфейс сервиса статистики оборудования и лицензий.
type EntityStats interface {
	GetEquipment(ctx context.Context, actor *models.Actor, realmID uuid.UUID, q models.EquipmentStatQuery) (*models.EquipmentStatistics, error)
	GetEquipmentList(ctx context.Context, actor *models.Actor, realmID uuid.UUID, q models.EquipmentStatListQuery) ([]*models.EquipmentStatItem, int, error)
	GetLicenses(ctx context.Context, actor *models.Actor, realmID uuid.UUID, q models.LicenseStatQuery) (*models.LicenseStatistics, error)
	GetLicensesList(ctx context.Context, actor *models.Actor, realmID uuid.UUID, q models.LicenseStatListQuery) ([]*models.LicenseStatItem, int, error)
}

var _ EntityStats = (*Service)(nil)
