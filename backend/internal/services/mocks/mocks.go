package mocks

import (
	"context"
	"io"
	"sync/atomic"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/Alexander272/IssueTrack/backend/internal/services/txmanager"
	"github.com/Alexander272/IssueTrack/backend/pkg/ws_hub"
	json "github.com/goccy/go-json"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/mock"
)

// MockTransactionManager — заглушка txmanager.Manager: выполняет функцию без
// реальной транзакции. Нулевые значения полей сохраняют прежнее поведение
// (fn(nil)); Tx задаёт транзакцию для fn, BeginErr возвращается до вызова fn,
// CommitErr — после успешного fn (имитация ошибок начала/завершения у
// настоящего менеджера; откат при этом не моделируется — он внутри txmanager).
type MockTransactionManager struct {
	Tx        repository.Tx
	BeginErr  error
	CommitErr error
	calls     atomic.Int32
}

var _ txmanager.Manager = (*MockTransactionManager)(nil)

func (m *MockTransactionManager) WithinTransaction(ctx context.Context, fn func(tx repository.Tx) error) error {
	m.calls.Add(1)
	if m.BeginErr != nil {
		return m.BeginErr
	}
	if err := fn(m.Tx); err != nil {
		return err
	}
	return m.CommitErr
}

// CallCount возвращает, сколько раз вызывался WithinTransaction.
func (m *MockTransactionManager) CallCount() int {
	return int(m.calls.Load())
}

// MockTx — записывающий двойник repository.Tx для веток «транзакция уже
// передана вызывающим»: Commit/Rollback фиксируют вызовы и отдают
// настроенные ошибки.
type MockTx struct {
	CommitErr   error
	RollbackErr error
	commits     atomic.Int32
	rollbacks   atomic.Int32
}

var _ repository.Tx = (*MockTx)(nil)

func (m *MockTx) TX() pgx.Tx { return nil }

func (m *MockTx) Commit(ctx context.Context) error {
	m.commits.Add(1)
	return m.CommitErr
}

func (m *MockTx) Rollback(ctx context.Context) error {
	m.rollbacks.Add(1)
	return m.RollbackErr
}

func (m *MockTx) CommitCalls() int   { return int(m.commits.Load()) }
func (m *MockTx) RollbackCalls() int { return int(m.rollbacks.Load()) }

// Ptr возвращает указатель на переданное значение — общий тестовый хелпер
// вместо локальных копий ptr в тест-пакетах сервисов.
func Ptr[T any](v T) *T { return &v }

// StrPtr возвращает указатель на строку — общий тестовый хелпер вместо
// локальных копий strPtr в тест-пакетах сервисов.
func StrPtr(s string) *string { return &s }

type MockPermissionsRepo struct {
	mock.Mock
}

func (m *MockPermissionsRepo) LoadPolicy(ctx context.Context) ([]*models.Permission, error) {
	args := m.Called(ctx)
	return args.Get(0).([]*models.Permission), args.Error(1)
}
func (m *MockPermissionsRepo) Sync(ctx context.Context, tx repository.Tx, dto []*models.PermissionDTO) error {
	args := m.Called(ctx, tx, dto)
	return args.Error(0)
}
func (m *MockPermissionsRepo) GetById(ctx context.Context, id uuid.UUID) (*models.Permission, error) {
	args := m.Called(ctx, id)
	return args.Get(0).(*models.Permission), args.Error(1)
}
func (m *MockPermissionsRepo) GetAll(ctx context.Context) ([]*models.Permission, error) {
	args := m.Called(ctx)
	return args.Get(0).([]*models.Permission), args.Error(1)
}
func (m *MockPermissionsRepo) GetByRole(ctx context.Context, req *models.GetPermsByRoleDTO) ([]*models.Permission, error) {
	args := m.Called(ctx, req)
	return args.Get(0).([]*models.Permission), args.Error(1)
}
func (m *MockPermissionsRepo) GetInheritedByRole(ctx context.Context, roleID uuid.UUID) (map[uuid.UUID]struct{}, error) {
	args := m.Called(ctx, roleID)
	return args.Get(0).(map[uuid.UUID]struct{}), args.Error(1)
}
func (m *MockPermissionsRepo) GetRolePermissionsMap(ctx context.Context, tx repository.Tx, roleID uuid.UUID) (map[uuid.UUID]bool, error) {
	args := m.Called(ctx, tx, roleID)
	return args.Get(0).(map[uuid.UUID]bool), args.Error(1)
}
func (m *MockPermissionsRepo) GetRolePermissions(ctx context.Context, tx repository.Tx, roleID uuid.UUID) (map[uuid.UUID]bool, error) {
	args := m.Called(ctx, tx, roleID)
	return args.Get(0).(map[uuid.UUID]bool), args.Error(1)
}
func (m *MockPermissionsRepo) ReplacePermissions(ctx context.Context, tx repository.Tx, roleID uuid.UUID, permissionIDs []uuid.UUID) error {
	args := m.Called(ctx, tx, roleID, permissionIDs)
	return args.Error(0)
}
func (m *MockPermissionsRepo) Count(ctx context.Context, req *models.GetPermsCountDTO) (*models.PermsWithCount, error) {
	args := m.Called(ctx, req)
	return args.Get(0).(*models.PermsWithCount), args.Error(1)
}
func (m *MockPermissionsRepo) CountForAll(ctx context.Context, roleToDescendants map[string][]string) (map[string]models.PermsWithCount, error) {
	args := m.Called(ctx, roleToDescendants)
	return args.Get(0).(map[string]models.PermsWithCount), args.Error(1)
}
func (m *MockPermissionsRepo) Create(ctx context.Context, tx repository.Tx, dto *models.PermissionDTO) error {
	args := m.Called(ctx, tx, dto)
	return args.Error(0)
}
func (m *MockPermissionsRepo) Delete(ctx context.Context, tx repository.Tx, dto *models.DeletePermissionDTO) error {
	args := m.Called(ctx, tx, dto)
	return args.Error(0)
}
func (m *MockPermissionsRepo) DeleteByKeys(ctx context.Context, tx repository.Tx, dto []*models.PermissionDTO) error {
	args := m.Called(ctx, tx, dto)
	return args.Error(0)
}
func (m *MockPermissionsRepo) GetGrouped(ctx context.Context) ([]*models.GroupedPermission, error) {
	args := m.Called(ctx)
	return args.Get(0).([]*models.GroupedPermission), args.Error(1)
}
func (m *MockPermissionsRepo) GetInherited(ctx context.Context, roleID uuid.UUID) (map[uuid.UUID]bool, error) {
	args := m.Called(ctx, roleID)
	return args.Get(0).(map[uuid.UUID]bool), args.Error(1)
}

type MockRolesRepo struct {
	mock.Mock
}

func (m *MockRolesRepo) GetOne(ctx context.Context, req *models.GetRoleDTO) (*models.Role, error) {
	args := m.Called(ctx, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.Role), args.Error(1)
}
func (m *MockRolesRepo) GetAll(ctx context.Context, realmID *uuid.UUID) ([]*models.Role, error) {
	args := m.Called(ctx, realmID)
	return args.Get(0).([]*models.Role), args.Error(1)
}
func (m *MockRolesRepo) GetIDBySlug(ctx context.Context, realmID uuid.UUID, slug string) (uuid.UUID, error) {
	args := m.Called(ctx, realmID, slug)
	return args.Get(0).(uuid.UUID), args.Error(1)
}
func (m *MockRolesRepo) GetUserCount(ctx context.Context, roleIDs []uuid.UUID) (map[uuid.UUID]int, error) {
	args := m.Called(ctx, roleIDs)
	return args.Get(0).(map[uuid.UUID]int), args.Error(1)
}
func (m *MockRolesRepo) GetIDsBySlugs(ctx context.Context, realmID uuid.UUID, slugs []string) (map[string]uuid.UUID, error) {
	args := m.Called(ctx, realmID, slugs)
	return args.Get(0).(map[string]uuid.UUID), args.Error(1)
}
func (m *MockRolesRepo) IsExists(ctx context.Context, realmID uuid.UUID, roleName string) (bool, error) {
	args := m.Called(ctx, realmID, roleName)
	return args.Bool(0), args.Error(1)
}
func (m *MockRolesRepo) IsExistsById(ctx context.Context, id uuid.UUID) (bool, error) {
	args := m.Called(ctx, id)
	return args.Bool(0), args.Error(1)
}
func (m *MockRolesRepo) Create(ctx context.Context, tx repository.Tx, dto *models.RoleDTO) error {
	args := m.Called(ctx, tx, dto)
	return args.Error(0)
}
func (m *MockRolesRepo) Update(ctx context.Context, tx repository.Tx, dto *models.RoleDTO) error {
	args := m.Called(ctx, tx, dto)
	return args.Error(0)
}
func (m *MockRolesRepo) Delete(ctx context.Context, tx repository.Tx, dto *models.DeleteRoleDTO) error {
	args := m.Called(ctx, tx, dto)
	return args.Error(0)
}
func (m *MockRolesRepo) AssignPermission(ctx context.Context, tx repository.Tx, dto *models.RolePermissionDTO) error {
	args := m.Called(ctx, tx, dto)
	return args.Error(0)
}
func (m *MockRolesRepo) AssignPermissions(ctx context.Context, tx repository.Tx, roleID uuid.UUID, permissionIDs []uuid.UUID) error {
	args := m.Called(ctx, tx, roleID, permissionIDs)
	return args.Error(0)
}
func (m *MockRolesRepo) DeletePermission(ctx context.Context, tx repository.Tx, dto *models.RolePermissionDTO) error {
	args := m.Called(ctx, tx, dto)
	return args.Error(0)
}

type MockRealmsRepo struct {
	mock.Mock
}

func (m *MockRealmsRepo) GetAll(ctx context.Context) ([]*models.Realm, error) {
	args := m.Called(ctx)
	return args.Get(0).([]*models.Realm), args.Error(1)
}

func (m *MockRealmsRepo) GetByID(ctx context.Context, req *models.GetRealmByIdDTO) (*models.Realm, error) {
	args := m.Called(ctx, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.Realm), args.Error(1)
}
func (m *MockRealmsRepo) Create(ctx context.Context, tx repository.Tx, dto *models.RealmDTO) error {
	args := m.Called(ctx, tx, dto)
	return args.Error(0)
}
func (m *MockRealmsRepo) Update(ctx context.Context, tx repository.Tx, dto *models.RealmDTO) error {
	args := m.Called(ctx, tx, dto)
	return args.Error(0)
}
func (m *MockRealmsRepo) Delete(ctx context.Context, tx repository.Tx, dto *models.DeleteRealmDTO) error {
	args := m.Called(ctx, tx, dto)
	return args.Error(0)
}

type MockRoleHierarchyRepo struct {
	mock.Mock
}

func (m *MockRoleHierarchyRepo) LoadPolicy(ctx context.Context) ([]*models.SyncRoleInheritance, error) {
	args := m.Called(ctx)
	return args.Get(0).([]*models.SyncRoleInheritance), args.Error(1)
}
func (m *MockRoleHierarchyRepo) GetInheritedRoles(ctx context.Context, req *models.GetRolesInheritance) (map[string][]string, error) {
	args := m.Called(ctx, req)
	return args.Get(0).(map[string][]string), args.Error(1)
}
func (m *MockRoleHierarchyRepo) GetRoleDescendants(ctx context.Context, req *models.GetRolesInheritance) (map[string][]string, error) {
	args := m.Called(ctx, req)
	return args.Get(0).(map[string][]string), args.Error(1)
}
func (m *MockRoleHierarchyRepo) GetDirectChildren(ctx context.Context, req *models.GetRolesInheritance) (map[string][]string, error) {
	args := m.Called(ctx, req)
	return args.Get(0).(map[string][]string), args.Error(1)
}
func (m *MockRoleHierarchyRepo) SyncRoleInheritance(ctx context.Context, req *models.GetRoleInheritance) ([]*models.SyncRoleInheritance, error) {
	args := m.Called(ctx, req)
	return args.Get(0).([]*models.SyncRoleInheritance), args.Error(1)
}
func (m *MockRoleHierarchyRepo) AddInheritance(ctx context.Context, tx repository.Tx, dto *models.RoleHierarchyDTO) error {
	args := m.Called(ctx, tx, dto)
	return args.Error(0)
}
func (m *MockRoleHierarchyRepo) AddInheritances(ctx context.Context, tx repository.Tx, realmID uuid.UUID, roleID uuid.UUID, inheritedRoleIDs []uuid.UUID) error {
	args := m.Called(ctx, tx, realmID, roleID, inheritedRoleIDs)
	return args.Error(0)
}
func (m *MockRoleHierarchyRepo) RemoveInheritance(ctx context.Context, tx repository.Tx, dto *models.RoleHierarchyDTO) error {
	args := m.Called(ctx, tx, dto)
	return args.Error(0)
}
func (m *MockRoleHierarchyRepo) RemoveInheritances(ctx context.Context, tx repository.Tx, roleID uuid.UUID, inheritedRoleIDs []uuid.UUID) error {
	args := m.Called(ctx, tx, roleID, inheritedRoleIDs)
	return args.Error(0)
}

type MockTicketsRepo struct {
	mock.Mock
}

func (m *MockTicketsRepo) Get(ctx context.Context, req *models.TicketFilter) ([]*models.Ticket, int, error) {
	args := m.Called(ctx, req)
	return args.Get(0).([]*models.Ticket), args.Int(1), args.Error(2)
}
func (m *MockTicketsRepo) GetByID(ctx context.Context, req *models.GetTicketByIdDTO) (*models.Ticket, error) {
	args := m.Called(ctx, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.Ticket), args.Error(1)
}
func (m *MockTicketsRepo) GetRealmIDByTicketID(ctx context.Context, id uuid.UUID) (uuid.UUID, error) {
	args := m.Called(ctx, id)
	return args.Get(0).(uuid.UUID), args.Error(1)
}
func (m *MockTicketsRepo) Create(ctx context.Context, tx repository.Tx, dto *models.TicketDTO) error {
	args := m.Called(ctx, tx, dto)
	return args.Error(0)
}
func (m *MockTicketsRepo) Update(ctx context.Context, tx repository.Tx, dto *models.TicketDTO) error {
	args := m.Called(ctx, tx, dto)
	return args.Error(0)
}
func (m *MockTicketsRepo) Delete(ctx context.Context, tx repository.Tx, dto *models.DeleteTicketDTO) error {
	args := m.Called(ctx, tx, dto)
	return args.Error(0)
}
func (m *MockTicketsRepo) CloseResolved(ctx context.Context, tx repository.Tx, cutoff time.Time) ([]uuid.UUID, error) {
	args := m.Called(ctx, tx, cutoff)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]uuid.UUID), args.Error(1)
}
func (m *MockTicketsRepo) CountNotClosedByGroup(ctx context.Context, groupID uuid.UUID) (int, error) {
	args := m.Called(ctx, groupID)
	return args.Int(0), args.Error(1)
}
func (m *MockTicketsRepo) CountNotClosedByCategory(ctx context.Context, categoryID uuid.UUID) (int, error) {
	args := m.Called(ctx, categoryID)
	return args.Int(0), args.Error(1)
}
func (m *MockTicketsRepo) GetNotifiers(ctx context.Context, ticketID uuid.UUID) ([]models.UserShort, error) {
	args := m.Called(ctx, ticketID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]models.UserShort), args.Error(1)
}
func (m *MockTicketsRepo) GetDuplicateNotifiers(ctx context.Context, ticketID uuid.UUID) ([]models.UserShort, error) {
	args := m.Called(ctx, ticketID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]models.UserShort), args.Error(1)
}
func (m *MockTicketsRepo) SyncNotifiers(ctx context.Context, tx repository.Tx, ticketID uuid.UUID, actorID uuid.UUID, userIDs []uuid.UUID) error {
	args := m.Called(ctx, tx, ticketID, actorID, userIDs)
	return args.Error(0)
}
func (m *MockTicketsRepo) IsNotifier(ctx context.Context, ticketID, userID uuid.UUID) (bool, error) {
	args := m.Called(ctx, ticketID, userID)
	return args.Bool(0), args.Error(1)
}
func (m *MockTicketsRepo) GetDuplicateChain(ctx context.Context, tx repository.Tx, start uuid.UUID) ([]repository.DuplicateNode, error) {
	args := m.Called(ctx, tx, start)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]repository.DuplicateNode), args.Error(1)
}
func (m *MockTicketsRepo) GetDuplicateDescendants(ctx context.Context, tx repository.Tx, roots []uuid.UUID) ([]uuid.UUID, error) {
	args := m.Called(ctx, tx, roots)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]uuid.UUID), args.Error(1)
}
func (m *MockTicketsRepo) LockTickets(ctx context.Context, tx repository.Tx, ids []uuid.UUID) error {
	args := m.Called(ctx, tx, ids)
	return args.Error(0)
}
func (m *MockTicketsRepo) SetDuplicate(ctx context.Context, tx repository.Tx, id, primaryID uuid.UUID, previousStatus models.TicketStatus) error {
	args := m.Called(ctx, tx, id, primaryID, previousStatus)
	return args.Error(0)
}
func (m *MockTicketsRepo) ClearDuplicate(ctx context.Context, tx repository.Tx, id uuid.UUID) error {
	args := m.Called(ctx, tx, id)
	return args.Error(0)
}
func (m *MockTicketsRepo) RepointDuplicates(ctx context.Context, tx repository.Tx, from, to uuid.UUID) error {
	args := m.Called(ctx, tx, from, to)
	return args.Error(0)
}
func (m *MockTicketsRepo) RepointOne(ctx context.Context, tx repository.Tx, id, primaryID uuid.UUID) error {
	args := m.Called(ctx, tx, id, primaryID)
	return args.Error(0)
}
func (m *MockTicketsRepo) MoveDuplicateNotifiers(ctx context.Context, tx repository.Tx, from, to uuid.UUID) error {
	args := m.Called(ctx, tx, from, to)
	return args.Error(0)
}
func (m *MockTicketsRepo) MoveDuplicateNotifier(ctx context.Context, tx repository.Tx, from, to, duplicateID uuid.UUID) error {
	args := m.Called(ctx, tx, from, to, duplicateID)
	return args.Error(0)
}
func (m *MockTicketsRepo) DeleteDuplicateNotifiers(ctx context.Context, tx repository.Tx, duplicateID uuid.UUID) error {
	args := m.Called(ctx, tx, duplicateID)
	return args.Error(0)
}
func (m *MockTicketsRepo) AddDuplicateNotifier(ctx context.Context, tx repository.Tx, primaryID, userID, duplicateID, actorID uuid.UUID) error {
	args := m.Called(ctx, tx, primaryID, userID, duplicateID, actorID)
	return args.Error(0)
}
func (m *MockTicketsRepo) HasDuplicateReferences(ctx context.Context, tx repository.Tx, ticketID uuid.UUID) (bool, error) {
	args := m.Called(ctx, tx, ticketID)
	return args.Bool(0), args.Error(1)
}
func (m *MockTicketsRepo) GetIDsWithDuplicatePrimaries(ctx context.Context, userIDs []uuid.UUID) ([]uuid.UUID, error) {
	args := m.Called(ctx, userIDs)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]uuid.UUID), args.Error(1)
}
func (m *MockTicketsRepo) CountDuplicateActivity(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]repository.DuplicateActivityCounts, error) {
	args := m.Called(ctx, ids)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(map[uuid.UUID]repository.DuplicateActivityCounts), args.Error(1)
}
func (m *MockTicketsRepo) GetStatisticsSummary(ctx context.Context, query models.StatisticsQuery) (*models.StatisticsSummary, error) {
	args := m.Called(ctx, query)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.StatisticsSummary), args.Error(1)
}
func (m *MockTicketsRepo) GetStatisticsByStatus(ctx context.Context, query models.StatisticsQuery) ([]*models.StatusBucket, error) {
	args := m.Called(ctx, query)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*models.StatusBucket), args.Error(1)
}
func (m *MockTicketsRepo) GetStatisticsByDimension(ctx context.Context, query models.StatisticsQuery) ([]*models.StatisticsBucket, error) {
	args := m.Called(ctx, query)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*models.StatisticsBucket), args.Error(1)
}
func (m *MockTicketsRepo) GetStatisticsByOwner(ctx context.Context, query models.StatisticsQuery) ([]*models.StatisticsBreakdownBucket, error) {
	args := m.Called(ctx, query)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*models.StatisticsBreakdownBucket), args.Error(1)
}
func (m *MockTicketsRepo) GetStatisticsWorkload(ctx context.Context, query models.StatisticsQuery) ([]*models.WorkloadBucket, error) {
	args := m.Called(ctx, query)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*models.WorkloadBucket), args.Error(1)
}
func (m *MockTicketsRepo) GetStatisticsTrend(ctx context.Context, query models.StatisticsQuery) ([]*models.TrendPoint, error) {
	args := m.Called(ctx, query)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*models.TrendPoint), args.Error(1)
}

func (m *MockTicketsRepo) GetStatisticsAgeBuckets(ctx context.Context, query models.StatisticsQuery) ([]*models.StatisticsAgeBucket, error) {
	args := m.Called(ctx, query)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*models.StatisticsAgeBucket), args.Error(1)
}

func (m *MockTicketsRepo) GetStatisticsFirstResponse(ctx context.Context, query models.StatisticsQuery) (*models.StatisticsFirstResponse, error) {
	args := m.Called(ctx, query)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.StatisticsFirstResponse), args.Error(1)
}

func (m *MockTicketsRepo) GetStatisticsTickets(ctx context.Context, query models.StatisticsTicketsQuery) ([]*models.Ticket, int, error) {
	args := m.Called(ctx, query)
	if args.Get(0) == nil {
		return nil, args.Int(1), args.Error(2)
	}
	return args.Get(0).([]*models.Ticket), args.Int(1), args.Error(2)
}

func (m *MockTicketsRepo) GetKpiTickets(ctx context.Context, query models.StatisticsKpiQuery) ([]*models.Ticket, int, error) {
	args := m.Called(ctx, query)
	if args.Get(0) == nil {
		return nil, args.Int(1), args.Error(2)
	}
	return args.Get(0).([]*models.Ticket), args.Int(1), args.Error(2)
}

func (m *MockTicketsRepo) GetEquipmentStatItems(ctx context.Context, q models.EquipmentStatQuery) ([]*models.EquipmentStatItem, int, error) {
	args := m.Called(ctx, q)
	if args.Get(0) == nil {
		return nil, args.Int(1), args.Error(2)
	}
	return args.Get(0).([]*models.EquipmentStatItem), args.Int(1), args.Error(2)
}

func (m *MockTicketsRepo) GetLicenseStatItems(ctx context.Context, q models.LicenseStatQuery) ([]*models.LicenseStatItem, int, error) {
	args := m.Called(ctx, q)
	if args.Get(0) == nil {
		return nil, args.Int(1), args.Error(2)
	}
	return args.Get(0).([]*models.LicenseStatItem), args.Int(1), args.Error(2)
}

// MockTicketsService — мок сервисного интерфейса Tickets (владельца агрегата тикетов).
// Используется тестами зависимости сервисов-потребителей (comments/subscriptions/favorites).
type MockTicketsService struct {
	mock.Mock
}

func (m *MockTicketsService) Get(ctx context.Context, req *models.TicketFilter) ([]*models.Ticket, int, error) {
	args := m.Called(ctx, req)
	if args.Get(0) == nil {
		return nil, args.Int(1), args.Error(2)
	}
	return args.Get(0).([]*models.Ticket), args.Int(1), args.Error(2)
}
func (m *MockTicketsService) GetByID(ctx context.Context, req *models.GetTicketByIdDTO) (*models.Ticket, error) {
	args := m.Called(ctx, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.Ticket), args.Error(1)
}
func (m *MockTicketsService) GetSummary(ctx context.Context, id uuid.UUID) (*models.Ticket, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.Ticket), args.Error(1)
}
func (m *MockTicketsService) GetRealmIDByTicketID(ctx context.Context, id uuid.UUID) (uuid.UUID, error) {
	args := m.Called(ctx, id)
	return args.Get(0).(uuid.UUID), args.Error(1)
}
func (m *MockTicketsService) Create(ctx context.Context, dto *models.TicketDTO) error {
	args := m.Called(ctx, dto)
	return args.Error(0)
}
func (m *MockTicketsService) PreviewModifierByKeywords(ctx context.Context, dto *models.ModifierPreviewDTO) (*models.CategoryModifierShort, error) {
	args := m.Called(ctx, dto)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.CategoryModifierShort), args.Error(1)
}
func (m *MockTicketsService) Update(ctx context.Context, dto *models.TicketDTO) error {
	args := m.Called(ctx, dto)
	return args.Error(0)
}
func (m *MockTicketsService) Take(ctx context.Context, dto *models.TakeTicketDTO) error {
	args := m.Called(ctx, dto)
	return args.Error(0)
}
func (m *MockTicketsService) Transfer(ctx context.Context, dto *models.TransferTicketDTO) error {
	args := m.Called(ctx, dto)
	return args.Error(0)
}
func (m *MockTicketsService) Delete(ctx context.Context, dto *models.DeleteTicketDTO) error {
	args := m.Called(ctx, dto)
	return args.Error(0)
}
func (m *MockTicketsService) LinkDuplicate(ctx context.Context, dto *models.LinkDuplicateDTO) (*models.DuplicateLinkResult, error) {
	args := m.Called(ctx, dto)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.DuplicateLinkResult), args.Error(1)
}
func (m *MockTicketsService) UnlinkDuplicate(ctx context.Context, dto *models.UnlinkDuplicateDTO) (*models.DuplicateLinkResult, error) {
	args := m.Called(ctx, dto)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.DuplicateLinkResult), args.Error(1)
}
func (m *MockTicketsService) GetDuplicates(ctx context.Context, dto *models.GetDuplicatesDTO) ([]*models.DuplicateRef, error) {
	args := m.Called(ctx, dto)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*models.DuplicateRef), args.Error(1)
}
func (m *MockTicketsService) AutoCloseResolved(ctx context.Context, delay time.Duration) (int64, error) {
	args := m.Called(ctx, delay)
	return args.Get(0).(int64), args.Error(1)
}
func (m *MockTicketsService) CreateDueDateRequest(ctx context.Context, dto *models.CreateDueDateRequestDTO) (*models.DueDateRequest, error) {
	args := m.Called(ctx, dto)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.DueDateRequest), args.Error(1)
}
func (m *MockTicketsService) GetDueDateRequest(ctx context.Context, dto *models.GetDueDateRequestDTO) (*models.DueDateRequest, error) {
	args := m.Called(ctx, dto)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.DueDateRequest), args.Error(1)
}
func (m *MockTicketsService) DecideDueDateRequest(ctx context.Context, dto *models.DecideDueDateRequestDTO) (*models.DueDateRequest, error) {
	args := m.Called(ctx, dto)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.DueDateRequest), args.Error(1)
}
func (m *MockTicketsService) UploadAttachment(ctx context.Context, tx repository.Tx, dto *models.UploadAttachmentDTO) (*models.Attachment, error) {
	args := m.Called(ctx, tx, dto)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.Attachment), args.Error(1)
}

type MockTicketSubscriptionOps struct {
	mock.Mock
}

func (m *MockTicketSubscriptionOps) GetByTicket(ctx context.Context, ticketID uuid.UUID) ([]uuid.UUID, error) {
	args := m.Called(ctx, ticketID)
	if args.Get(0) == nil {
		return []uuid.UUID{}, args.Error(1)
	}
	return args.Get(0).([]uuid.UUID), args.Error(1)
}
func (m *MockTicketSubscriptionOps) GetSubscribersByEvent(ctx context.Context, ticketID, categoryID uuid.UUID, eventField string) ([]uuid.UUID, error) {
	args := m.Called(ctx, ticketID, categoryID, eventField)
	if args.Get(0) == nil {
		return []uuid.UUID{}, args.Error(1)
	}
	return args.Get(0).([]uuid.UUID), args.Error(1)
}
func (m *MockTicketSubscriptionOps) SubscribeInternal(ctx context.Context, ticketID, userID uuid.UUID) error {
	args := m.Called(ctx, ticketID, userID)
	return args.Error(0)
}

// MockUserRealmsService — мок сервисного интерфейса UserRealms (не репозитория).
type MockUserRealmsService struct {
	mock.Mock
}

func (m *MockUserRealmsService) GetAll(ctx context.Context) ([]*models.UserRealm, error) {
	args := m.Called(ctx)
	return args.Get(0).([]*models.UserRealm), args.Error(1)
}
func (m *MockUserRealmsService) GetByUserID(ctx context.Context, userID uuid.UUID) ([]*models.UserRealm, error) {
	args := m.Called(ctx, userID)
	return args.Get(0).([]*models.UserRealm), args.Error(1)
}
func (m *MockUserRealmsService) GetByUserAndRealm(ctx context.Context, userID, realmID uuid.UUID) (*models.UserRealm, error) {
	args := m.Called(ctx, userID, realmID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.UserRealm), args.Error(1)
}
func (m *MockUserRealmsService) Create(ctx context.Context, tx repository.Tx, dto *models.UserRealmDTO) error {
	args := m.Called(ctx, tx, dto)
	return args.Error(0)
}
func (m *MockUserRealmsService) CreateSeveral(ctx context.Context, tx repository.Tx, dto []*models.UserRealmDTO) error {
	args := m.Called(ctx, tx, dto)
	return args.Error(0)
}
func (m *MockUserRealmsService) Update(ctx context.Context, tx repository.Tx, dto *models.UserRealmDTO) error {
	args := m.Called(ctx, tx, dto)
	return args.Error(0)
}
func (m *MockUserRealmsService) UpdateSeveral(ctx context.Context, tx repository.Tx, dto []*models.UserRealmDTO) error {
	args := m.Called(ctx, tx, dto)
	return args.Error(0)
}
func (m *MockUserRealmsService) Delete(ctx context.Context, tx repository.Tx, userID, realmID uuid.UUID) error {
	args := m.Called(ctx, tx, userID, realmID)
	return args.Error(0)
}
func (m *MockUserRealmsService) DeleteSeveral(ctx context.Context, tx repository.Tx, dto []*models.UserRealmDTO) error {
	args := m.Called(ctx, tx, dto)
	return args.Error(0)
}
func (m *MockUserRealmsService) GetRealmSupervisors(ctx context.Context, realmID uuid.UUID) ([]uuid.UUID, error) {
	args := m.Called(ctx, realmID)
	if args.Get(0) == nil {
		return []uuid.UUID{}, args.Error(1)
	}
	return args.Get(0).([]uuid.UUID), args.Error(1)
}

type MockGroupsRepo struct {
	mock.Mock
}

func (m *MockGroupsRepo) GetByID(ctx context.Context, req *models.GetGroupDTO) (*models.Group, error) {
	args := m.Called(ctx, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.Group), args.Error(1)
}
func (m *MockGroupsRepo) Get(ctx context.Context, req *models.GetGroupsDTO) ([]*models.Group, error) {
	args := m.Called(ctx, req)
	return args.Get(0).([]*models.Group), args.Error(1)
}
func (m *MockGroupsRepo) Create(ctx context.Context, dto *models.GroupDTO) error {
	args := m.Called(ctx, dto)
	return args.Error(0)
}
func (m *MockGroupsRepo) Update(ctx context.Context, dto *models.GroupDTO) error {
	args := m.Called(ctx, dto)
	return args.Error(0)
}
func (m *MockGroupsRepo) Delete(ctx context.Context, dto *models.DelGroupDTO) error {
	args := m.Called(ctx, dto)
	return args.Error(0)
}
func (m *MockGroupsRepo) GetMembers(ctx context.Context, req *models.GetGroupDTO) ([]*models.UserShort, error) {
	args := m.Called(ctx, req)
	return args.Get(0).([]*models.UserShort), args.Error(1)
}
func (m *MockGroupsRepo) GetMembersMap(ctx context.Context, groupIDs []uuid.UUID) (map[uuid.UUID][]*models.UserShort, error) {
	args := m.Called(ctx, groupIDs)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(map[uuid.UUID][]*models.UserShort), args.Error(1)
}
func (m *MockGroupsRepo) GetMemberCount(ctx context.Context, groupID uuid.UUID) (int, error) {
	args := m.Called(ctx, groupID)
	return args.Int(0), args.Error(1)
}
func (m *MockGroupsRepo) GetManagedGroups(ctx context.Context, userID uuid.UUID, realmID *uuid.UUID) ([]uuid.UUID, error) {
	args := m.Called(ctx, userID, realmID)
	return args.Get(0).([]uuid.UUID), args.Error(1)
}
func (m *MockGroupsRepo) GetMemberGroups(ctx context.Context, userID uuid.UUID, realmID *uuid.UUID) ([]uuid.UUID, error) {
	args := m.Called(ctx, userID, realmID)
	return args.Get(0).([]uuid.UUID), args.Error(1)
}
func (m *MockGroupsRepo) IsMember(ctx context.Context, groupID, userID uuid.UUID) (bool, error) {
	args := m.Called(ctx, groupID, userID)
	return args.Bool(0), args.Error(1)
}
func (m *MockGroupsRepo) AddMember(ctx context.Context, dto *models.GroupMemberDTO) error {
	args := m.Called(ctx, dto)
	return args.Error(0)
}
func (m *MockGroupsRepo) RemoveMember(ctx context.Context, dto *models.GroupMemberDTO) error {
	args := m.Called(ctx, dto)
	return args.Error(0)
}

type MockCategoriesRepo struct {
	mock.Mock
}

func (m *MockCategoriesRepo) Get(ctx context.Context, req *models.GetCategoriesDTO) ([]*models.Category, error) {
	args := m.Called(ctx, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*models.Category), args.Error(1)
}
func (m *MockCategoriesRepo) GetByID(ctx context.Context, req *models.GetCategoryByIdDTO) (*models.Category, error) {
	args := m.Called(ctx, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.Category), args.Error(1)
}
func (m *MockCategoriesRepo) Create(ctx context.Context, dto *models.CategoryDTO) error {
	args := m.Called(ctx, dto)
	return args.Error(0)
}
func (m *MockCategoriesRepo) Update(ctx context.Context, dto *models.CategoryDTO) error {
	args := m.Called(ctx, dto)
	return args.Error(0)
}
func (m *MockCategoriesRepo) Delete(ctx context.Context, dto *models.DelCategoryDTO) error {
	args := m.Called(ctx, dto)
	return args.Error(0)
}
func (m *MockCategoriesRepo) Reorder(ctx context.Context, dto *models.ReorderCategoriesDTO) error {
	args := m.Called(ctx, dto)
	return args.Error(0)
}

// CanSeeHidden добавлен, чтобы MockCategoriesRepo удовлетворял сервисному
// интерфейсу Categories (TicketService в тестах принимает его как сервис).
// Сама проверка видимости скрытых категорий ядру тикетов не нужна.
func (m *MockCategoriesRepo) CanSeeHidden(ctx context.Context, userID, realmID uuid.UUID) bool {
	return false
}

// MockCategoryModifiers — двойник сервисного интерфейса CategoryModifiers.
// TicketService использует только GetByID, но мок реализует весь интерфейс,
// чтобы его можно было передать и в CategoryService.
type MockCategoryModifiers struct {
	mock.Mock
}

func (m *MockCategoryModifiers) Get(ctx context.Context, req *models.GetCategoryModifiersDTO) ([]*models.CategoryModifier, error) {
	args := m.Called(ctx, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*models.CategoryModifier), args.Error(1)
}
func (m *MockCategoryModifiers) GetByID(ctx context.Context, req *models.GetCategoryModifierByIDDTO) (*models.CategoryModifier, error) {
	args := m.Called(ctx, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.CategoryModifier), args.Error(1)
}
func (m *MockCategoryModifiers) Create(ctx context.Context, dto *models.CategoryModifierDTO) error {
	args := m.Called(ctx, dto)
	return args.Error(0)
}
func (m *MockCategoryModifiers) Update(ctx context.Context, dto *models.CategoryModifierDTO) error {
	args := m.Called(ctx, dto)
	return args.Error(0)
}
func (m *MockCategoryModifiers) Delete(ctx context.Context, dto *models.DelCategoryModifierDTO) error {
	args := m.Called(ctx, dto)
	return args.Error(0)
}

type MockSitesRepo struct {
	mock.Mock
}

func (m *MockSitesRepo) Get(ctx context.Context, dto *models.GetSitesDTO) ([]*models.Site, error) {
	args := m.Called(ctx, dto)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*models.Site), args.Error(1)
}
func (m *MockSitesRepo) GetByID(ctx context.Context, req *models.GetSiteByIdDTO) (*models.Site, error) {
	args := m.Called(ctx, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.Site), args.Error(1)
}
func (m *MockSitesRepo) Create(ctx context.Context, dto *models.SiteDTO) error {
	args := m.Called(ctx, dto)
	return args.Error(0)
}
func (m *MockSitesRepo) Update(ctx context.Context, dto *models.SiteDTO) error {
	args := m.Called(ctx, dto)
	return args.Error(0)
}
func (m *MockSitesRepo) Archive(ctx context.Context, dto *models.ArchiveSiteDTO) error {
	args := m.Called(ctx, dto)
	return args.Error(0)
}
func (m *MockSitesRepo) Delete(ctx context.Context, dto *models.DelSiteDTO) error {
	args := m.Called(ctx, dto)
	return args.Error(0)
}
func (m *MockSitesRepo) GetAllLocations(ctx context.Context, includeHidden bool) ([]*models.SiteLocation, error) {
	args := m.Called(ctx, includeHidden)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*models.SiteLocation), args.Error(1)
}
func (m *MockSitesRepo) GetLocations(ctx context.Context, siteID uuid.UUID) ([]*models.SiteLocation, error) {
	args := m.Called(ctx, siteID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*models.SiteLocation), args.Error(1)
}
func (m *MockSitesRepo) CreateLocation(ctx context.Context, dto *models.SiteLocationDTO) error {
	args := m.Called(ctx, dto)
	return args.Error(0)
}
func (m *MockSitesRepo) UpdateLocation(ctx context.Context, dto *models.SiteLocationDTO) error {
	args := m.Called(ctx, dto)
	return args.Error(0)
}
func (m *MockSitesRepo) ArchiveLocation(ctx context.Context, dto *models.ArchiveSiteLocationDTO) error {
	args := m.Called(ctx, dto)
	return args.Error(0)
}
func (m *MockSitesRepo) DeleteLocation(ctx context.Context, dto *models.DelSiteLocationDTO) error {
	args := m.Called(ctx, dto)
	return args.Error(0)
}

type MockCategoryGroupsRepo struct {
	mock.Mock
}

func (m *MockCategoryGroupsRepo) Get(ctx context.Context, req *models.GetCategoryGroupsDTO) ([]*models.CategoryGroup, error) {
	args := m.Called(ctx, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*models.CategoryGroup), args.Error(1)
}
func (m *MockCategoryGroupsRepo) GetByID(ctx context.Context, req *models.GetCategoryGroupByIdDTO) (*models.CategoryGroup, error) {
	args := m.Called(ctx, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.CategoryGroup), args.Error(1)
}
func (m *MockCategoryGroupsRepo) Create(ctx context.Context, dto *models.CategoryGroupDTO) error {
	args := m.Called(ctx, dto)
	return args.Error(0)
}
func (m *MockCategoryGroupsRepo) Update(ctx context.Context, dto *models.CategoryGroupDTO) error {
	args := m.Called(ctx, dto)
	return args.Error(0)
}
func (m *MockCategoryGroupsRepo) Delete(ctx context.Context, dto *models.DelCategoryGroupDTO) error {
	args := m.Called(ctx, dto)
	return args.Error(0)
}
func (m *MockCategoryGroupsRepo) CountByCategory(ctx context.Context, id uuid.UUID) (int, error) {
	args := m.Called(ctx, id)
	return args.Int(0), args.Error(1)
}

type MockGroupRepo struct {
	mock.Mock
}

func (m *MockGroupRepo) Get(ctx context.Context, req *models.GetGroupsDTO) ([]*models.Group, error) {
	args := m.Called(ctx, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*models.Group), args.Error(1)
}
func (m *MockGroupRepo) GetByID(ctx context.Context, req *models.GetGroupDTO) (*models.Group, error) {
	args := m.Called(ctx, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.Group), args.Error(1)
}
func (m *MockGroupRepo) Create(ctx context.Context, tx repository.Tx, dto *models.GroupDTO) error {
	args := m.Called(ctx, tx, dto)
	return args.Error(0)
}
func (m *MockGroupRepo) Update(ctx context.Context, tx repository.Tx, dto *models.GroupDTO) error {
	args := m.Called(ctx, tx, dto)
	return args.Error(0)
}
func (m *MockGroupRepo) Delete(ctx context.Context, dto *models.DelGroupDTO) error {
	args := m.Called(ctx, dto)
	return args.Error(0)
}
func (m *MockGroupRepo) GetMembers(ctx context.Context, req *models.GetGroupDTO) ([]*models.UserShort, error) {
	args := m.Called(ctx, req)
	return args.Get(0).([]*models.UserShort), args.Error(1)
}
func (m *MockGroupRepo) GetMembersMap(ctx context.Context, groupIDs []uuid.UUID) (map[uuid.UUID][]*models.UserShort, error) {
	args := m.Called(ctx, groupIDs)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(map[uuid.UUID][]*models.UserShort), args.Error(1)
}
func (m *MockGroupRepo) GetMemberCount(ctx context.Context, groupID uuid.UUID) (int, error) {
	args := m.Called(ctx, groupID)
	return args.Int(0), args.Error(1)
}
func (m *MockGroupRepo) GetManagedGroups(ctx context.Context, userID uuid.UUID, realmID *uuid.UUID) ([]uuid.UUID, error) {
	args := m.Called(ctx, userID, realmID)
	return args.Get(0).([]uuid.UUID), args.Error(1)
}
func (m *MockGroupRepo) GetMemberGroups(ctx context.Context, userID uuid.UUID, realmID *uuid.UUID) ([]uuid.UUID, error) {
	args := m.Called(ctx, userID, realmID)
	return args.Get(0).([]uuid.UUID), args.Error(1)
}
func (m *MockGroupRepo) IsMember(ctx context.Context, groupID, userID uuid.UUID) (bool, error) {
	args := m.Called(ctx, groupID, userID)
	return args.Bool(0), args.Error(1)
}
func (m *MockGroupRepo) AddMember(ctx context.Context, dto *models.GroupMemberDTO) error {
	args := m.Called(ctx, dto)
	return args.Error(0)
}
func (m *MockGroupRepo) RemoveMember(ctx context.Context, dto *models.GroupMemberDTO) error {
	args := m.Called(ctx, dto)
	return args.Error(0)
}

type MockActivityLogService struct {
	mock.Mock
}

func (m *MockActivityLogService) Get(ctx context.Context, req *models.GetLogsDTO) ([]*models.ActivityLog, error) {
	args := m.Called(ctx, req)
	return args.Get(0).([]*models.ActivityLog), args.Error(1)
}
func (m *MockActivityLogService) Create(ctx context.Context, tx repository.Tx, dto []*models.ActivityLogDTO) error {
	args := m.Called(ctx, tx, dto)
	return args.Error(0)
}

type MockSubtaskService struct {
	mock.Mock
}

func (m *MockSubtaskService) GetByTicketID(ctx context.Context, ticketID, actorID uuid.UUID) ([]*models.Subtask, error) {
	args := m.Called(ctx, ticketID, actorID)
	return args.Get(0).([]*models.Subtask), args.Error(1)
}
func (m *MockSubtaskService) GetByTicketIDs(ctx context.Context, ticketIDs []uuid.UUID) (map[uuid.UUID][]*models.Subtask, error) {
	args := m.Called(ctx, ticketIDs)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(map[uuid.UUID][]*models.Subtask), args.Error(1)
}
func (m *MockSubtaskService) GetByID(ctx context.Context, req *models.GetSubtaskDTO, actorID uuid.UUID) (*models.Subtask, error) {
	args := m.Called(ctx, req, actorID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.Subtask), args.Error(1)
}
func (m *MockSubtaskService) GetRawByID(ctx context.Context, req *models.GetSubtaskDTO) (*models.Subtask, error) {
	args := m.Called(ctx, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.Subtask), args.Error(1)
}
func (m *MockSubtaskService) GetUnresolvedCount(ctx context.Context, ticketID uuid.UUID) (int, error) {
	args := m.Called(ctx, ticketID)
	return args.Int(0), args.Error(1)
}
func (m *MockSubtaskService) Create(ctx context.Context, tx repository.Tx, dto *models.SubtaskDTO) error {
	args := m.Called(ctx, tx, dto)
	return args.Error(0)
}
func (m *MockSubtaskService) CreateSeveral(ctx context.Context, tx repository.Tx, dto []*models.SubtaskDTO) error {
	args := m.Called(ctx, tx, dto)
	return args.Error(0)
}
func (m *MockSubtaskService) CreateManyOnCreate(ctx context.Context, tx repository.Tx, dto []*models.SubtaskDTO) error {
	args := m.Called(ctx, tx, dto)
	return args.Error(0)
}
func (m *MockSubtaskService) Update(ctx context.Context, tx repository.Tx, dto *models.SubtaskDTO) error {
	args := m.Called(ctx, tx, dto)
	return args.Error(0)
}
func (m *MockSubtaskService) Delete(ctx context.Context, tx repository.Tx, dto *models.DelSubtaskDTO) error {
	args := m.Called(ctx, tx, dto)
	return args.Error(0)
}

type MockAttachmentService struct {
	mock.Mock
}

func (m *MockAttachmentService) GetByEntity(ctx context.Context, dto *models.EntityAccessDTO) ([]*models.Attachment, error) {
	args := m.Called(ctx, dto)
	return args.Get(0).([]*models.Attachment), args.Error(1)
}
func (m *MockAttachmentService) GetContent(ctx context.Context, id uuid.UUID, actorID uuid.UUID, realm string) (*models.Attachment, io.ReadCloser, error) {
	args := m.Called(ctx, id, actorID)
	if args.Get(0) == nil {
		return nil, nil, args.Error(2)
	}
	return args.Get(0).(*models.Attachment), args.Get(1).(io.ReadCloser), args.Error(2)
}
func (m *MockAttachmentService) Upload(ctx context.Context, tx repository.Tx, dto *models.UploadAttachmentDTO) (*models.Attachment, error) {
	args := m.Called(ctx, tx, dto)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.Attachment), args.Error(1)
}
func (m *MockAttachmentService) Delete(ctx context.Context, tx repository.Tx, dto *models.DeleteAttachmentDTO) error {
	args := m.Called(ctx, tx, dto)
	return args.Error(0)
}
func (m *MockAttachmentService) DeleteByEntity(ctx context.Context, tx repository.Tx, entityType string, entityID uuid.UUID) error {
	args := m.Called(ctx, tx, entityType, entityID)
	return args.Error(0)
}
func (m *MockAttachmentService) RemoveEntityDir(entityType string, entityID uuid.UUID) {
	m.Called(entityType, entityID)
}
func (m *MockAttachmentService) GetForComments(ctx context.Context, ticketID uuid.UUID, showInternal bool) (map[uuid.UUID][]*models.Attachment, error) {
	args := m.Called(ctx, ticketID, showInternal)
	var result map[uuid.UUID][]*models.Attachment
	if v := args.Get(0); v != nil {
		result = v.(map[uuid.UUID][]*models.Attachment)
	}
	return result, args.Error(1)
}

type MockNotificationService struct {
	mock.Mock
}

func (m *MockNotificationService) TicketCreated(ctx context.Context, ticket *models.Ticket, actorID uuid.UUID) error {
	args := m.Called(ctx, ticket, actorID)
	return args.Error(0)
}
func (m *MockNotificationService) TicketUpdated(ctx context.Context, ticket *models.Ticket, actorID uuid.UUID, changes []*models.FieldChange) error {
	args := m.Called(ctx, ticket, actorID, changes)
	return args.Error(0)
}
func (m *MockNotificationService) TicketDeleted(ctx context.Context, ticket *models.Ticket) error {
	args := m.Called(ctx, ticket)
	return args.Error(0)
}
func (m *MockNotificationService) NotifyDuplicate(ctx context.Context, ticket, primary *models.Ticket, actorID uuid.UUID, linked bool) error {
	args := m.Called(ctx, ticket, primary, actorID, linked)
	return args.Error(0)
}
func (m *MockNotificationService) SendUnread(ctx context.Context, client *ws_hub.Client) error {
	args := m.Called(ctx, client)
	return args.Error(0)
}
func (m *MockNotificationService) TicketCommented(ctx context.Context, c *models.NotificationCommentDTO) error {
	args := m.Called(ctx, c)
	return args.Error(0)
}
func (m *MockNotificationService) AttachmentAdded(ctx context.Context, ticket *models.Ticket, actorID uuid.UUID) error {
	args := m.Called(ctx, ticket, actorID)
	return args.Error(0)
}
func (m *MockNotificationService) NotifyDueDateRequested(ctx context.Context, ticket *models.Ticket, request *models.DueDateRequest) error {
	args := m.Called(ctx, ticket, request)
	return args.Error(0)
}
func (m *MockNotificationService) NotifyDueDateDecided(ctx context.Context, ticket *models.Ticket, request *models.DueDateRequest) error {
	args := m.Called(ctx, ticket, request)
	return args.Error(0)
}
func (m *MockNotificationService) NotifyOverdue(ctx context.Context, ticket *models.Ticket, rule *models.OverdueReminderRule) error {
	args := m.Called(ctx, ticket, rule)
	return args.Error(0)
}
func (m *MockNotificationService) NotifyOverdueBatch(ctx context.Context, tickets []*models.Ticket, rule *models.OverdueReminderRule) error {
	args := m.Called(ctx, tickets, rule)
	return args.Error(0)
}
func (m *MockNotificationService) GetReminderSettings(ctx context.Context, actorID, realmID uuid.UUID) (*models.ReminderSettingsDTO, error) {
	args := m.Called(ctx, actorID, realmID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.ReminderSettingsDTO), args.Error(1)
}
func (m *MockNotificationService) SaveReminderSettings(ctx context.Context, actorID, realmID uuid.UUID, dto *models.SaveReminderSettingsDTO) (*models.ReminderSettingsDTO, error) {
	args := m.Called(ctx, actorID, realmID, dto)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.ReminderSettingsDTO), args.Error(1)
}
func (m *MockNotificationService) NotifyReminderHigh(ctx context.Context, ticket *models.Ticket, interval time.Duration) error {
	args := m.Called(ctx, ticket, interval)
	return args.Error(0)
}
func (m *MockNotificationService) NotifyReminderUrgent(ctx context.Context, ticket *models.Ticket, interval time.Duration) error {
	args := m.Called(ctx, ticket, interval)
	return args.Error(0)
}
func (m *MockNotificationService) GetOverdueTicketIDsByPriority(ctx context.Context, realmID uuid.UUID, priority models.Priority, now time.Time) ([]uuid.UUID, error) {
	args := m.Called(ctx, realmID, priority, now)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]uuid.UUID), args.Error(1)
}
func (m *MockNotificationService) OverdueReminderRules(ctx context.Context, realmID uuid.UUID) ([]*models.OverdueReminderRule, error) {
	args := m.Called(ctx, realmID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*models.OverdueReminderRule), args.Error(1)
}
func (m *MockNotificationService) ListOverdueReminderRules(ctx context.Context) ([]*models.OverdueReminderRule, error) {
	args := m.Called(ctx)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*models.OverdueReminderRule), args.Error(1)
}
func (m *MockNotificationService) GetOverdueReminderSettings(ctx context.Context, actorID, realmID uuid.UUID) ([]*models.OverdueReminderSettingDTO, error) {
	args := m.Called(ctx, actorID, realmID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*models.OverdueReminderSettingDTO), args.Error(1)
}
func (m *MockNotificationService) SaveOverdueReminderSettings(ctx context.Context, actorID, realmID uuid.UUID, dto *models.SaveOverdueReminderSettingsDTO) ([]*models.OverdueReminderSettingDTO, error) {
	args := m.Called(ctx, actorID, realmID, dto)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*models.OverdueReminderSettingDTO), args.Error(1)
}
func (m *MockNotificationService) GetActiveByPriority(ctx context.Context, realmID uuid.UUID, priority models.Priority, before time.Duration) ([]uuid.UUID, error) {
	args := m.Called(ctx, realmID, priority, before)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]uuid.UUID), args.Error(1)
}
func (m *MockNotificationService) NotifyPriorityReminder(ctx context.Context, ticket *models.Ticket, rule *models.PriorityReminderRule) error {
	args := m.Called(ctx, ticket, rule)
	return args.Error(0)
}
func (m *MockNotificationService) NotifyPriorityReminderBatch(ctx context.Context, tickets []*models.Ticket, rule *models.PriorityReminderRule) error {
	args := m.Called(ctx, tickets, rule)
	return args.Error(0)
}
func (m *MockNotificationService) PriorityReminderRules(ctx context.Context, realmID uuid.UUID) ([]*models.PriorityReminderRule, error) {
	args := m.Called(ctx, realmID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*models.PriorityReminderRule), args.Error(1)
}
func (m *MockNotificationService) ListPriorityReminderRules(ctx context.Context) ([]*models.PriorityReminderRule, error) {
	args := m.Called(ctx)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*models.PriorityReminderRule), args.Error(1)
}
func (m *MockNotificationService) GetPriorityReminderSettings(ctx context.Context, actorID, realmID uuid.UUID) ([]*models.PriorityReminderSettingDTO, error) {
	args := m.Called(ctx, actorID, realmID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*models.PriorityReminderSettingDTO), args.Error(1)
}
func (m *MockNotificationService) SavePriorityReminderSettings(ctx context.Context, actorID, realmID uuid.UUID, dto *models.SavePriorityReminderSettingsDTO) ([]*models.PriorityReminderSettingDTO, error) {
	args := m.Called(ctx, actorID, realmID, dto)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*models.PriorityReminderSettingDTO), args.Error(1)
}
func (m *MockNotificationService) NotifyDeadlineSoon(ctx context.Context, ticket *models.Ticket) error {
	args := m.Called(ctx, ticket)
	return args.Error(0)
}
func (m *MockNotificationService) GetUpcomingDeadlineTicketIDs(ctx context.Context, now time.Time) ([]uuid.UUID, error) {
	args := m.Called(ctx, now)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]uuid.UUID), args.Error(1)
}
func (m *MockNotificationService) GetDeadlineReminders(ctx context.Context, userID, realmID uuid.UUID) ([]int, error) {
	args := m.Called(ctx, userID, realmID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]int), args.Error(1)
}
func (m *MockNotificationService) SaveDeadlineReminders(ctx context.Context, userID, realmID uuid.UUID, reminders []int) error {
	args := m.Called(ctx, userID, realmID, reminders)
	return args.Error(0)
}
func (m *MockNotificationService) GetSettings(ctx context.Context, userID uuid.UUID) (*models.NotificationSettings, error) {
	args := m.Called(ctx, userID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.NotificationSettings), args.Error(1)
}
func (m *MockNotificationService) SaveSettings(ctx context.Context, userID uuid.UUID, settings json.RawMessage) error {
	args := m.Called(ctx, userID, settings)
	return args.Error(0)
}
func (m *MockNotificationService) GetSettingsPayload(ctx context.Context, userID uuid.UUID) (*models.NotificationSettingsPayload, error) {
	args := m.Called(ctx, userID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.NotificationSettingsPayload), args.Error(1)
}
func (m *MockNotificationService) SaveSettingsPayload(ctx context.Context, userID uuid.UUID, settings *models.NotificationSettingsPayload) error {
	args := m.Called(ctx, userID, settings)
	return args.Error(0)
}

type MockUserService struct {
	mock.Mock
}

func (m *MockUserService) LoadPolicy(ctx context.Context) ([]*models.UserRole, error) {
	args := m.Called(ctx)
	return args.Get(0).([]*models.UserRole), args.Error(1)
}
func (m *MockUserService) GetByID(ctx context.Context, id uuid.UUID) (*models.UserData, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.UserData), args.Error(1)
}
func (m *MockUserService) GetByLogin(ctx context.Context, login string) (*models.UserData, error) {
	args := m.Called(ctx, login)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.UserData), args.Error(1)
}
func (m *MockUserService) GetAll(ctx context.Context, realmID *uuid.UUID) ([]*models.UserData, error) {
	args := m.Called(ctx, realmID)
	return args.Get(0).([]*models.UserData), args.Error(1)
}
func (m *MockUserService) GetByMembership(ctx context.Context, realmID uuid.UUID, membership models.MembershipFilter) ([]*models.UserData, error) {
	args := m.Called(ctx, realmID, membership)
	return args.Get(0).([]*models.UserData), args.Error(1)
}
func (m *MockUserService) Sync(ctx context.Context, actor *models.Actor, force bool) error {
	args := m.Called(ctx, actor, force)
	return args.Error(0)
}
func (m *MockUserService) UpdateAccount(ctx context.Context, dto *models.UpdateAccountDTO) error {
	args := m.Called(ctx, dto)
	return args.Error(0)
}
func (m *MockUserService) SetDepartment(ctx context.Context, dto *models.SetUserDepartmentDTO) error {
	args := m.Called(ctx, dto)
	return args.Error(0)
}
func (m *MockUserService) ImportUserDepartments(ctx context.Context, data []byte) (*models.UserDepartmentImportResult, error) {
	args := m.Called(ctx, data)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.UserDepartmentImportResult), args.Error(1)
}
func (m *MockUserService) SetDepartmentForUsers(ctx context.Context, dto *models.BulkSetUserDepartmentDTO) (*models.BulkSetUserDepartmentResult, error) {
	args := m.Called(ctx, dto)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.BulkSetUserDepartmentResult), args.Error(1)
}
func (m *MockUserService) GetByMattermostID(ctx context.Context, mattermostID string) (*models.UserData, error) {
	args := m.Called(ctx, mattermostID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.UserData), args.Error(1)
}
func (m *MockUserService) CreateSeveral(ctx context.Context, tx repository.Tx, dto []*models.UserDataDTO) error {
	args := m.Called(ctx, tx, dto)
	return args.Error(0)
}
func (m *MockUserService) UpdateMMAndSite(ctx context.Context, tx repository.Tx, dto *models.UserDataDTO) error {
	args := m.Called(ctx, tx, dto)
	return args.Error(0)
}

type MockMMSender struct {
	mock.Mock
}

func (m *MockMMSender) Send(botToken, botUserID, targetUserID, message string) error {
	args := m.Called(botToken, botUserID, targetUserID, message)
	return args.Error(0)
}

type MockCommentsRepo struct {
	mock.Mock
}

func (m *MockCommentsRepo) GetByTicket(ctx context.Context, ticketID uuid.UUID, userID uuid.UUID, showAllInternal bool) ([]*models.Comment, error) {
	args := m.Called(ctx, ticketID, userID, showAllInternal)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*models.Comment), args.Error(1)
}
func (m *MockCommentsRepo) GetByID(ctx context.Context, id uuid.UUID) (*models.Comment, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.Comment), args.Error(1)
}
func (m *MockCommentsRepo) Create(ctx context.Context, tx repository.Tx, dto *models.Comment) error {
	args := m.Called(ctx, tx, dto)
	return args.Error(0)
}
func (m *MockCommentsRepo) Delete(ctx context.Context, tx repository.Tx, id uuid.UUID) error {
	args := m.Called(ctx, tx, id)
	return args.Error(0)
}

// MockCommentsService — мок сервисного интерфейса Comments.
type MockCommentsService struct {
	mock.Mock
}

func (m *MockCommentsService) GetByTicket(ctx context.Context, ticketID uuid.UUID, userID uuid.UUID, realm string) ([]*models.Comment, error) {
	args := m.Called(ctx, ticketID, userID, realm)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*models.Comment), args.Error(1)
}

func (m *MockCommentsService) Create(ctx context.Context, tx repository.Tx, dto *models.CreateCommentDTO) (*models.Comment, error) {
	args := m.Called(ctx, tx, dto)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.Comment), args.Error(1)
}

func (m *MockCommentsService) Delete(ctx context.Context, tx repository.Tx, dto *models.DeleteCommentDTO) error {
	args := m.Called(ctx, tx, dto)
	return args.Error(0)
}

type MockMattermostRepo struct {
	mock.Mock
}

func (m *MockMattermostRepo) GetByRealm(ctx context.Context, realmID uuid.UUID) (*models.RealmMattermost, error) {
	args := m.Called(ctx, realmID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.RealmMattermost), args.Error(1)
}
func (m *MockMattermostRepo) GetByBotUserID(ctx context.Context, botUserID string) (*models.RealmMattermost, error) {
	args := m.Called(ctx, botUserID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.RealmMattermost), args.Error(1)
}
func (m *MockMattermostRepo) GetActive(ctx context.Context) ([]*models.RealmMattermost, error) {
	args := m.Called(ctx)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*models.RealmMattermost), args.Error(1)
}
func (m *MockMattermostRepo) GetByChannelID(ctx context.Context, channelID string) (*models.RealmMattermost, error) {
	args := m.Called(ctx, channelID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.RealmMattermost), args.Error(1)
}
func (m *MockMattermostRepo) GetByUserID(ctx context.Context, userID uuid.UUID) (*models.RealmMattermost, error) {
	args := m.Called(ctx, userID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.RealmMattermost), args.Error(1)
}
func (m *MockMattermostRepo) GetByTicketID(ctx context.Context, ticketID uuid.UUID) (*models.RealmMattermost, error) {
	args := m.Called(ctx, ticketID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.RealmMattermost), args.Error(1)
}
func (m *MockMattermostRepo) Upsert(ctx context.Context, tx repository.Tx, dto *models.RealmMattermost) error {
	args := m.Called(ctx, tx, dto)
	return args.Error(0)
}
func (m *MockMattermostRepo) Delete(ctx context.Context, tx repository.Tx, realmID uuid.UUID) error {
	args := m.Called(ctx, tx, realmID)
	return args.Error(0)
}
func (m *MockMattermostRepo) ClaimGreeting(ctx context.Context, realmID, userID uuid.UUID) (bool, error) {
	args := m.Called(ctx, realmID, userID)
	return args.Bool(0), args.Error(1)
}
func (m *MockMattermostRepo) ReleaseGreeting(ctx context.Context, realmID, userID uuid.UUID) error {
	args := m.Called(ctx, realmID, userID)
	return args.Error(0)
}

type MockAccessPolicies struct {
	mock.Mock
}

func (m *MockAccessPolicies) Enforce(sub, dom, obj, act string) (bool, error) {
	args := m.Called(sub, dom, obj, act)
	return args.Bool(0), args.Error(1)
}
func (m *MockAccessPolicies) Reload() error {
	args := m.Called()
	return args.Error(0)
}
func (m *MockAccessPolicies) GetPolicies(user, domain string) (*models.Access, error) {
	args := m.Called(user, domain)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.Access), args.Error(1)
}

type MockRoleHierarchyService struct {
	mock.Mock
}

func (m *MockRoleHierarchyService) LoadPolicy(ctx context.Context) ([]*models.SyncRoleInheritance, error) {
	args := m.Called(ctx)
	return args.Get(0).([]*models.SyncRoleInheritance), args.Error(1)
}
func (m *MockRoleHierarchyService) GetInheritedRoles(ctx context.Context, req *models.GetRolesInheritance) (map[string][]string, error) {
	args := m.Called(ctx, req)
	return args.Get(0).(map[string][]string), args.Error(1)
}
func (m *MockRoleHierarchyService) GetRoleDescendants(ctx context.Context, req *models.GetRolesInheritance) (map[string][]string, error) {
	args := m.Called(ctx, req)
	return args.Get(0).(map[string][]string), args.Error(1)
}
func (m *MockRoleHierarchyService) GetDirectChildren(ctx context.Context, req *models.GetRolesInheritance) (map[string][]string, error) {
	args := m.Called(ctx, req)
	return args.Get(0).(map[string][]string), args.Error(1)
}
func (m *MockRoleHierarchyService) AddInheritance(ctx context.Context, tx repository.Tx, dto *models.RoleHierarchyDTO) error {
	args := m.Called(ctx, tx, dto)
	return args.Error(0)
}
func (m *MockRoleHierarchyService) AddInheritances(ctx context.Context, tx repository.Tx, realmID uuid.UUID, roleID uuid.UUID, inheritedRoleIDs []uuid.UUID) error {
	args := m.Called(ctx, tx, realmID, roleID, inheritedRoleIDs)
	return args.Error(0)
}
func (m *MockRoleHierarchyService) RemoveInheritance(ctx context.Context, tx repository.Tx, dto *models.RoleHierarchyDTO) error {
	args := m.Called(ctx, tx, dto)
	return args.Error(0)
}
func (m *MockRoleHierarchyService) RemoveInheritances(ctx context.Context, tx repository.Tx, roleID uuid.UUID, inheritedRoleIDs []uuid.UUID) error {
	args := m.Called(ctx, tx, roleID, inheritedRoleIDs)
	return args.Error(0)
}

type MockTicketAccessChecker struct {
	mock.Mock
}

func (m *MockTicketAccessChecker) CheckAccess(ctx context.Context, dto *models.AccessCheckDTO) error {
	args := m.Called(ctx, dto)
	return args.Error(0)
}

func (m *MockTicketAccessChecker) CheckWorkAccess(ctx context.Context, dto *models.AccessCheckDTO) error {
	args := m.Called(ctx, dto)
	return args.Error(0)
}

func (m *MockTicketAccessChecker) CheckInternalAssigneeAccess(ctx context.Context, dto *models.AccessCheckDTO) error {
	args := m.Called(ctx, dto)
	return args.Error(0)
}

func (m *MockTicketAccessChecker) CanSeeInternalComments(ctx context.Context, dto *models.AccessCheckDTO) bool {
	args := m.Called(ctx, dto)
	return args.Bool(0)
}

func (m *MockTicketAccessChecker) CheckAccessOnTicket(ctx context.Context, ticket *models.Ticket, userID uuid.UUID, action string) error {
	args := m.Called(ctx, ticket, userID, action)
	return args.Error(0)
}

func (m *MockTicketAccessChecker) IsRealmSupervisor(ctx context.Context, userID uuid.UUID, realm string) (bool, error) {
	args := m.Called(ctx, userID, realm)
	return args.Bool(0), args.Error(1)
}

func (m *MockTicketAccessChecker) CanManage(ctx context.Context, userID uuid.UUID, ticket *models.Ticket) (bool, error) {
	args := m.Called(ctx, userID, ticket)
	return args.Bool(0), args.Error(1)
}

func (m *MockTicketAccessChecker) CanCreateTicket(ctx context.Context, userID uuid.UUID, realm string) (bool, error) {
	args := m.Called(ctx, userID, realm)
	return args.Bool(0), args.Error(1)
}

func (m *MockTicketAccessChecker) CanAdministerTickets(ctx context.Context, userID uuid.UUID, ticket *models.Ticket) (bool, error) {
	args := m.Called(ctx, userID, ticket)
	return args.Bool(0), args.Error(1)
}

func (m *MockTicketAccessChecker) OwnerReadOnly(ctx context.Context, ticket *models.Ticket, userID uuid.UUID) (bool, error) {
	args := m.Called(ctx, ticket, userID)
	return args.Bool(0), args.Error(1)
}

func (m *MockTicketAccessChecker) NotifierReadOnly(ctx context.Context, ticket *models.Ticket, userID uuid.UUID) (bool, error) {
	args := m.Called(ctx, ticket, userID)
	return args.Bool(0), args.Error(1)
}

func (m *MockTicketAccessChecker) IsCustomer(ctx context.Context, ticket *models.Ticket, userID uuid.UUID) (bool, error) {
	args := m.Called(ctx, ticket, userID)
	return args.Bool(0), args.Error(1)
}

func (m *MockTicketAccessChecker) CanAttachToTicket(ctx context.Context, dto *models.AccessCheckDTO) error {
	args := m.Called(ctx, dto)
	return args.Error(0)
}

func (m *MockTicketAccessChecker) CanEditSubtask(ctx context.Context, userID uuid.UUID, subtask *models.Subtask) (bool, error) {
	args := m.Called(ctx, userID, subtask)
	return args.Bool(0), args.Error(1)
}

func (m *MockTicketAccessChecker) CanCreateSubtask(ctx context.Context, userID uuid.UUID, ticketID uuid.UUID) (bool, error) {
	args := m.Called(ctx, userID, ticketID)
	return args.Bool(0), args.Error(1)
}

type MockActivityLogRepo struct {
	mock.Mock
}

func (m *MockActivityLogRepo) Get(ctx context.Context, req *models.GetLogsDTO) ([]*models.ActivityLog, error) {
	args := m.Called(ctx, req)
	return args.Get(0).([]*models.ActivityLog), args.Error(1)
}
func (m *MockActivityLogRepo) Create(ctx context.Context, tx repository.Tx, dto []*models.ActivityLogDTO) error {
	args := m.Called(ctx, tx, dto)
	return args.Error(0)
}
func (m *MockActivityLogRepo) GetRealmByEntity(ctx context.Context, tx repository.Tx, entityType string, entityID uuid.UUID) (uuid.UUID, string, bool, error) {
	args := m.Called(ctx, tx, entityType, entityID)
	return args.Get(0).(uuid.UUID), args.Get(1).(string), args.Bool(2), args.Error(3)
}

type MockAuditLogsRepo struct {
	mock.Mock
}

func (m *MockAuditLogsRepo) Get(ctx context.Context, req *models.GetAuditLogsDTO) ([]*models.AuditLog, error) {
	args := m.Called(ctx, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*models.AuditLog), args.Error(1)
}
func (m *MockAuditLogsRepo) GetByRealm(ctx context.Context, req *models.GetAuditLogsByRealmDTO) ([]*models.AuditLog, error) {
	args := m.Called(ctx, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*models.AuditLog), args.Error(1)
}
func (m *MockAuditLogsRepo) Create(ctx context.Context, tx repository.Tx, dto *models.AuditLogDTO) error {
	args := m.Called(ctx, tx, dto)
	return args.Error(0)
}
func (m *MockAuditLogsRepo) CreateSeveral(ctx context.Context, tx repository.Tx, dto []*models.AuditLogDTO) error {
	args := m.Called(ctx, tx, dto)
	return args.Error(0)
}

type MockSubtasksRepo struct {
	mock.Mock
}

func (m *MockSubtasksRepo) GetByTicketID(ctx context.Context, ticketID uuid.UUID) ([]*models.Subtask, error) {
	args := m.Called(ctx, ticketID)
	return args.Get(0).([]*models.Subtask), args.Error(1)
}
func (m *MockSubtasksRepo) GetByTicketIDs(ctx context.Context, ticketIDs []uuid.UUID) ([]*models.Subtask, error) {
	args := m.Called(ctx, ticketIDs)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*models.Subtask), args.Error(1)
}
func (m *MockSubtasksRepo) GetByID(ctx context.Context, req *models.GetSubtaskDTO) (*models.Subtask, error) {
	args := m.Called(ctx, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.Subtask), args.Error(1)
}
func (m *MockSubtasksRepo) Create(ctx context.Context, tx repository.Tx, dto *models.SubtaskDTO) error {
	args := m.Called(ctx, tx, dto)
	return args.Error(0)
}
func (m *MockSubtasksRepo) CreateSeveral(ctx context.Context, tx repository.Tx, dto []*models.SubtaskDTO) error {
	args := m.Called(ctx, tx, dto)
	return args.Error(0)
}
func (m *MockSubtasksRepo) Update(ctx context.Context, tx repository.Tx, dto *models.SubtaskDTO) error {
	args := m.Called(ctx, tx, dto)
	return args.Error(0)
}
func (m *MockSubtasksRepo) Delete(ctx context.Context, tx repository.Tx, dto *models.DelSubtaskDTO) error {
	args := m.Called(ctx, tx, dto)
	return args.Error(0)
}

type MockAttachmentsRepo struct {
	mock.Mock
}

func (m *MockAttachmentsRepo) GetByEntity(ctx context.Context, entityType string, entityID uuid.UUID) ([]*models.Attachment, error) {
	args := m.Called(ctx, entityType, entityID)
	return args.Get(0).([]*models.Attachment), args.Error(1)
}
func (m *MockAttachmentsRepo) GetByID(ctx context.Context, id uuid.UUID) (*models.Attachment, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.Attachment), args.Error(1)
}
func (m *MockAttachmentsRepo) Create(ctx context.Context, tx repository.Tx, dto *models.Attachment) error {
	args := m.Called(ctx, tx, dto)
	return args.Error(0)
}
func (m *MockAttachmentsRepo) Delete(ctx context.Context, tx repository.Tx, id uuid.UUID) error {
	args := m.Called(ctx, tx, id)
	return args.Error(0)
}
func (m *MockAttachmentsRepo) DeleteByEntity(ctx context.Context, tx repository.Tx, entityType string, entityID uuid.UUID) error {
	args := m.Called(ctx, tx, entityType, entityID)
	return args.Error(0)
}
func (m *MockAttachmentsRepo) GetByComments(ctx context.Context, ticketID uuid.UUID) (map[uuid.UUID]bool, []*models.Attachment, error) {
	args := m.Called(ctx, ticketID)
	var internal map[uuid.UUID]bool
	var data []*models.Attachment
	if v := args.Get(0); v != nil {
		internal = v.(map[uuid.UUID]bool)
	}
	if v := args.Get(1); v != nil {
		data = v.([]*models.Attachment)
	}
	return internal, data, args.Error(2)
}

type MockNotificationsRepo struct {
	mock.Mock
}

// MockNotifier — тестовая заглушка канала доставки уведомлений.
type MockNotifier struct {
	mock.Mock
}

func (m *MockNotifier) Name() string {
	args := m.Called()
	return args.String(0)
}

func (m *MockNotifier) Notify(ctx context.Context, userID uuid.UUID, n *models.CreateNotificationDTO, ticket *models.Ticket) (bool, error) {
	args := m.Called(ctx, userID, n, ticket)
	return args.Bool(0), args.Error(1)
}

func (m *MockNotificationsRepo) Create(ctx context.Context, tx repository.Tx, dto *models.CreateNotificationDTO) error {
	args := m.Called(ctx, tx, dto)
	return args.Error(0)
}
func (m *MockNotificationsRepo) GetUnread(ctx context.Context, userID uuid.UUID) ([]*models.Notification, error) {
	args := m.Called(ctx, userID)
	return args.Get(0).([]*models.Notification), args.Error(1)
}
func (m *MockNotificationsRepo) MarkRead(ctx context.Context, tx repository.Tx, id uuid.UUID) error {
	args := m.Called(ctx, tx, id)
	return args.Error(0)
}
func (m *MockNotificationsRepo) MarkAllRead(ctx context.Context, tx repository.Tx, userID uuid.UUID) error {
	args := m.Called(ctx, tx, userID)
	return args.Error(0)
}
func (m *MockNotificationsRepo) GetResponsibleByCategory(ctx context.Context, categoryID uuid.UUID) ([]uuid.UUID, error) {
	args := m.Called(ctx, categoryID)
	return args.Get(0).([]uuid.UUID), args.Error(1)
}
func (m *MockNotificationsRepo) GetGroupMembersByGroupID(ctx context.Context, groupID uuid.UUID) ([]uuid.UUID, error) {
	args := m.Called(ctx, groupID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]uuid.UUID), args.Error(1)
}
func (m *MockNotificationsRepo) GetCategoryEventSubscribers(ctx context.Context, categoryID uuid.UUID, eventField string) ([]uuid.UUID, error) {
	args := m.Called(ctx, categoryID, eventField)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]uuid.UUID), args.Error(1)
}
func (m *MockNotificationsRepo) GetGroupEventSubscribers(ctx context.Context, groupID uuid.UUID, eventField string) ([]uuid.UUID, error) {
	args := m.Called(ctx, groupID, eventField)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]uuid.UUID), args.Error(1)
}
func (m *MockNotificationsRepo) GetOverdueTicketIDsByPriority(ctx context.Context, realmID uuid.UUID, priority models.Priority, now time.Time) ([]uuid.UUID, error) {
	args := m.Called(ctx, realmID, priority, now)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]uuid.UUID), args.Error(1)
}
func (m *MockNotificationsRepo) GetOverdueReminders(ctx context.Context, realmID uuid.UUID) ([]*models.OverdueReminder, error) {
	args := m.Called(ctx, realmID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*models.OverdueReminder), args.Error(1)
}
func (m *MockNotificationsRepo) UpsertOverdueReminder(ctx context.Context, tx repository.Tx, reminder *models.OverdueReminder) error {
	args := m.Called(ctx, tx, reminder)
	return args.Error(0)
}
func (m *MockNotificationsRepo) ListEffectiveOverdueReminders(ctx context.Context, defaults models.OverdueReminderDefaults) ([]*models.OverdueReminderRule, error) {
	args := m.Called(ctx, defaults)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*models.OverdueReminderRule), args.Error(1)
}
func (m *MockNotificationsRepo) GetActiveByPriority(ctx context.Context, realmID uuid.UUID, priority models.Priority, before time.Duration) ([]uuid.UUID, error) {
	args := m.Called(ctx, realmID, priority, before)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]uuid.UUID), args.Error(1)
}
func (m *MockNotificationsRepo) GetPriorityReminders(ctx context.Context, realmID uuid.UUID) ([]*models.PriorityReminder, error) {
	args := m.Called(ctx, realmID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*models.PriorityReminder), args.Error(1)
}
func (m *MockNotificationsRepo) UpsertPriorityReminder(ctx context.Context, tx repository.Tx, reminder *models.PriorityReminder) error {
	args := m.Called(ctx, tx, reminder)
	return args.Error(0)
}
func (m *MockNotificationsRepo) ListEffectivePriorityReminders(ctx context.Context, defaults models.PriorityReminderDefaults) ([]*models.PriorityReminderRule, error) {
	args := m.Called(ctx, defaults)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*models.PriorityReminderRule), args.Error(1)
}
func (m *MockNotificationsRepo) CanSendReminder(ctx context.Context, ticketID uuid.UUID, event string, minInterval time.Duration) (bool, error) {
	args := m.Called(ctx, ticketID, event, minInterval)
	return args.Bool(0), args.Error(1)
}
func (m *MockNotificationsRepo) GetUpcomingDeadlineTicketIDs(ctx context.Context, now time.Time) ([]uuid.UUID, error) {
	args := m.Called(ctx, now)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]uuid.UUID), args.Error(1)
}
func (m *MockNotificationsRepo) HasNotification(ctx context.Context, userID, ticketID uuid.UUID, notifType string) (bool, error) {
	args := m.Called(ctx, userID, ticketID, notifType)
	return args.Bool(0), args.Error(1)
}
func (m *MockNotificationsRepo) LatestNotificationAt(ctx context.Context, ticketID uuid.UUID, notifType string) (*time.Time, error) {
	args := m.Called(ctx, ticketID, notifType)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*time.Time), args.Error(1)
}
func (m *MockNotificationsRepo) HasFutureDueDateChange(ctx context.Context, ticketID uuid.UUID, after time.Time) (bool, error) {
	args := m.Called(ctx, ticketID, after)
	return args.Bool(0), args.Error(1)
}
func (m *MockNotificationsRepo) ReleaseReminderSlot(ctx context.Context, ticketID uuid.UUID, event string) error {
	args := m.Called(ctx, ticketID, event)
	return args.Error(0)
}
func (m *MockNotificationsRepo) HasDeadlineReminder(ctx context.Context, userID, ticketID uuid.UUID, remindBeforeMinutes int) (bool, error) {
	args := m.Called(ctx, userID, ticketID, remindBeforeMinutes)
	return args.Bool(0), args.Error(1)
}
func (m *MockNotificationsRepo) GetSettings(ctx context.Context, userID uuid.UUID) (*models.NotificationSettings, error) {
	args := m.Called(ctx, userID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.NotificationSettings), args.Error(1)
}
func (m *MockNotificationsRepo) SaveSettings(ctx context.Context, tx repository.Tx, userID uuid.UUID, settings json.RawMessage) error {
	args := m.Called(ctx, tx, userID, settings)
	return args.Error(0)
}

type MockTicketFavoritesRepo struct {
	mock.Mock
}

func (m *MockTicketFavoritesRepo) Add(ctx context.Context, tx repository.Tx, dto *models.FavoriteDTO) error {
	args := m.Called(ctx, tx, dto)
	return args.Error(0)
}
func (m *MockTicketFavoritesRepo) Remove(ctx context.Context, tx repository.Tx, ticketID uuid.UUID, userID uuid.UUID, favoriteType models.FavoriteType) error {
	args := m.Called(ctx, tx, ticketID, userID, favoriteType)
	return args.Error(0)
}
func (m *MockTicketFavoritesRepo) Exists(ctx context.Context, ticketID uuid.UUID, userID uuid.UUID, favoriteType models.FavoriteType) (bool, error) {
	args := m.Called(ctx, ticketID, userID, favoriteType)
	return args.Bool(0), args.Error(1)
}
func (m *MockTicketFavoritesRepo) GetByUser(ctx context.Context, userID uuid.UUID, favoriteType models.FavoriteType) ([]*models.TicketFavorite, error) {
	args := m.Called(ctx, userID, favoriteType)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*models.TicketFavorite), args.Error(1)
}
func (m *MockTicketFavoritesRepo) DeleteTemporaryByTickets(ctx context.Context, tx repository.Tx, ticketIDs []uuid.UUID) error {
	args := m.Called(ctx, tx, ticketIDs)
	return args.Error(0)
}
func (m *MockTicketFavoritesRepo) DeleteTemporaryOnInactive(ctx context.Context) (int64, error) {
	args := m.Called(ctx)
	return args.Get(0).(int64), args.Error(1)
}

type MockChecklistsRepo struct {
	mock.Mock
}

func (m *MockChecklistsRepo) Get(ctx context.Context, req *models.GetChecklistTemplatesDTO) ([]*models.ChecklistTemplate, error) {
	args := m.Called(ctx, req)
	return args.Get(0).([]*models.ChecklistTemplate), args.Error(1)
}
func (m *MockChecklistsRepo) GetByID(ctx context.Context, req *models.GetChecklistTemplateDTO) (*models.ChecklistTemplate, error) {
	args := m.Called(ctx, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.ChecklistTemplate), args.Error(1)
}
func (m *MockChecklistsRepo) Create(ctx context.Context, dto *models.ChecklistTemplateDTO) error {
	args := m.Called(ctx, dto)
	return args.Error(0)
}
func (m *MockChecklistsRepo) Update(ctx context.Context, dto *models.ChecklistTemplateDTO) error {
	args := m.Called(ctx, dto)
	return args.Error(0)
}
func (m *MockChecklistsRepo) Delete(ctx context.Context, dto *models.DelChecklistTemplateDTO) error {
	args := m.Called(ctx, dto)
	return args.Error(0)
}
func (m *MockChecklistsRepo) GetItems(ctx context.Context, templateID uuid.UUID) ([]*models.ChecklistTemplateItem, error) {
	args := m.Called(ctx, templateID)
	return args.Get(0).([]*models.ChecklistTemplateItem), args.Error(1)
}
func (m *MockChecklistsRepo) SetItems(ctx context.Context, tx repository.Tx, templateID uuid.UUID, items []*models.ChecklistTemplateItemDTO) error {
	args := m.Called(ctx, tx, templateID, items)
	return args.Error(0)
}
func (m *MockChecklistsRepo) ExistsByTitle(ctx context.Context, realmID uuid.UUID, title string, ownerID *uuid.UUID) (bool, error) {
	args := m.Called(ctx, realmID, title, ownerID)
	return args.Bool(0), args.Error(1)
}

type MockUserRealmsRepo struct {
	mock.Mock
}

func (m *MockUserRealmsRepo) GetAll(ctx context.Context) ([]*models.UserRealm, error) {
	args := m.Called(ctx)
	return args.Get(0).([]*models.UserRealm), args.Error(1)
}
func (m *MockUserRealmsRepo) GetByUserID(ctx context.Context, userID uuid.UUID) ([]*models.UserRealm, error) {
	args := m.Called(ctx, userID)
	return args.Get(0).([]*models.UserRealm), args.Error(1)
}
func (m *MockUserRealmsRepo) GetByUserAndRealm(ctx context.Context, userID, realmID uuid.UUID) (*models.UserRealm, error) {
	args := m.Called(ctx, userID, realmID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.UserRealm), args.Error(1)
}
func (m *MockUserRealmsRepo) Create(ctx context.Context, tx repository.Tx, dto *models.UserRealmDTO) error {
	args := m.Called(ctx, tx, dto)
	return args.Error(0)
}
func (m *MockUserRealmsRepo) CreateSeveral(ctx context.Context, tx repository.Tx, dto []*models.UserRealmDTO) error {
	args := m.Called(ctx, tx, dto)
	return args.Error(0)
}
func (m *MockUserRealmsRepo) Update(ctx context.Context, tx repository.Tx, dto *models.UserRealmDTO) error {
	args := m.Called(ctx, tx, dto)
	return args.Error(0)
}
func (m *MockUserRealmsRepo) UpdateSeveral(ctx context.Context, tx repository.Tx, dto []*models.UserRealmDTO) error {
	args := m.Called(ctx, tx, dto)
	return args.Error(0)
}
func (m *MockUserRealmsRepo) Delete(ctx context.Context, tx repository.Tx, id uuid.UUID) error {
	args := m.Called(ctx, tx, id)
	return args.Error(0)
}
func (m *MockUserRealmsRepo) DeleteByUserAndRealm(ctx context.Context, tx repository.Tx, userID, realmID uuid.UUID) error {
	args := m.Called(ctx, tx, userID, realmID)
	return args.Error(0)
}
func (m *MockUserRealmsRepo) DeleteSeveral(ctx context.Context, tx repository.Tx, dto []*models.UserRealmDTO) error {
	args := m.Called(ctx, tx, dto)
	return args.Error(0)
}
func (m *MockUserRealmsRepo) GetRealmSupervisors(ctx context.Context, realmID uuid.UUID) ([]uuid.UUID, error) {
	args := m.Called(ctx, realmID)
	if args.Get(0) == nil {
		return []uuid.UUID{}, args.Error(1)
	}
	return args.Get(0).([]uuid.UUID), args.Error(1)
}

type MockAppSettings struct {
	mock.Mock
}

func (m *MockAppSettings) Get(ctx context.Context) (map[string]string, error) {
	args := m.Called(ctx)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(map[string]string), args.Error(1)
}

func (m *MockAppSettings) SetMany(ctx context.Context, items map[string]string) error {
	args := m.Called(ctx, items)
	return args.Error(0)
}
