package users

import (
	"context"
	"fmt"

	"github.com/Alexander272/IssueTrack/backend/internal/events"
	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/Alexander272/IssueTrack/backend/internal/services/txmanager"
	"github.com/Alexander272/IssueTrack/backend/pkg/auth"
	"github.com/google/uuid"
)

type Service struct {
	repo        repository.Users
	departments repository.Departments
	sites       repository.Sites
	tickets     repository.Tickets
	tm          txmanager.Manager
	keycloak    *auth.KeycloakClient
	userRealm   UserRealmStore
	eventBus    *events.PolicyEventManager
}

// UserRealmStore — узкий порт привязок пользователей к реалмам: только
// методы, которые реально вызывает сервис пользователей (подмножество
// authz.UserRealms).
type UserRealmStore interface {
	GetByUserID(ctx context.Context, userID uuid.UUID) ([]*models.UserRealm, error)
	GetByUserAndRealm(ctx context.Context, userID, realmID uuid.UUID) (*models.UserRealm, error)
	CreateSeveral(ctx context.Context, tx repository.Tx, dto []*models.UserRealmDTO) error
	UpdateSeveral(ctx context.Context, tx repository.Tx, dto []*models.UserRealmDTO) error
	DeleteSeveral(ctx context.Context, tx repository.Tx, dto []*models.UserRealmDTO) error
}

// UsersDeps содержит зависимости для создания сервиса пользователей.
type UsersDeps struct {
	Repo repository.Users
	// Departments опционален в тестах: без него назначение отдела недоступно.
	Departments repository.Departments
	// Sites нужен только импорту отделов (резолв площадки по названию).
	Sites     repository.Sites
	Tickets   repository.Tickets
	TxManager txmanager.Manager
	UserRealm UserRealmStore
	Keycloak  *auth.KeycloakClient
	EventBus  *events.PolicyEventManager
}

// NewUserService создаёт сервис пользователей.
func NewUserService(deps *UsersDeps) *Service {
	return &Service{
		repo:        deps.Repo,
		departments: deps.Departments,
		sites:       deps.Sites,
		tickets:     deps.Tickets,
		tm:          deps.TxManager,
		userRealm:   deps.UserRealm,
		keycloak:    deps.Keycloak,
		eventBus:    deps.EventBus,
	}
}

// Users описывает сервис управления пользователями.
type Users interface {
	LoadPolicy(ctx context.Context) ([]*models.UserRole, error)
	GetByID(ctx context.Context, id uuid.UUID) (*models.UserData, error)
	GetByLogin(ctx context.Context, login string) (*models.UserData, error)
	GetByMattermostID(ctx context.Context, mattermostID string) (*models.UserData, error)
	GetAll(ctx context.Context, realmID *uuid.UUID) ([]*models.UserData, error)
	GetByMembership(ctx context.Context, realmID uuid.UUID, membership models.MembershipFilter) ([]*models.UserData, error)
	CreateSeveral(ctx context.Context, tx repository.Tx, dto []*models.UserDataDTO) error
	// Sync синхронизирует пользователей с Keycloak. force снимает защиту от удаления
	// пользователей, связанных с Mattermost: без него Sync вернёт SY001.
	Sync(ctx context.Context, actor *models.Actor, force bool) error
	UpdateAccount(ctx context.Context, dto *models.UpdateAccountDTO) error
	// SetDepartment назначает (или сбрасывает) отдел пользователя с проверкой площадки.
	SetDepartment(ctx context.Context, dto *models.SetUserDepartmentDTO) error
	// SetDepartmentForUsers — массовое назначение отдела; пользователи с несовпадающей
	// площадкой пропускаются и возвращаются в Skipped.
	SetDepartmentForUsers(ctx context.Context, dto *models.BulkSetUserDepartmentDTO) (*models.BulkSetUserDepartmentResult, error)
	// ImportUserDepartments назначает отделы пользователям из файла (xlsx/csv):
	// отделы при необходимости создаются, несовпавшие строки — в Skipped.
	ImportUserDepartments(ctx context.Context, data []byte) (*models.UserDepartmentImportResult, error)
	UpdateMMAndSite(ctx context.Context, tx repository.Tx, dto *models.UserDataDTO) error
}

// LoadPolicy возвращает привязки пользователей к ролям для загрузки политик Casbin.
func (s *Service) LoadPolicy(ctx context.Context) ([]*models.UserRole, error) {
	data, err := s.repo.LoadPolicy(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to load policy: %w", err)
	}
	return data, nil
}

// GetByID возвращает данные пользователя по его идентификатору.
func (s *Service) GetByID(ctx context.Context, id uuid.UUID) (*models.UserData, error) {
	data, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get user by id. error: %w", err)
	}
	return data, nil
}

// GetByLogin возвращает данные пользователя по его логину.
func (s *Service) GetByLogin(ctx context.Context, login string) (*models.UserData, error) {
	data, err := s.repo.GetByLogin(ctx, login)
	if err != nil {
		return nil, fmt.Errorf("failed to get user by login. error: %w", err)
	}
	return data, nil
}

// GetByMattermostID возвращает данные пользователя по его Mattermost-идентификатору.
func (s *Service) GetByMattermostID(ctx context.Context, mattermostID string) (*models.UserData, error) {
	data, err := s.repo.GetByMattermostID(ctx, mattermostID)
	if err != nil {
		return nil, fmt.Errorf("failed to get user by mattermost id. error: %w", err)
	}
	return data, nil
}

// GetAll возвращает список всех пользователей, опционально отфильтрованный по realm'у.
func (s *Service) GetAll(ctx context.Context, realmID *uuid.UUID) ([]*models.UserData, error) {
	data, err := s.repo.GetAll(ctx, realmID)
	if err != nil {
		return nil, fmt.Errorf("failed to get all users. error: %w", err)
	}
	return data, nil
}

// GetByMembership возвращает пользователей realm, отфильтрованных по членству в группах
// (customers — вне групп, executors — хотя бы в одной группе).
func (s *Service) GetByMembership(ctx context.Context, realmID uuid.UUID, membership models.MembershipFilter) ([]*models.UserData, error) {
	data, err := s.repo.GetByMembership(ctx, realmID, membership)
	if err != nil {
		return nil, fmt.Errorf("failed to get users by membership. error: %w", err)
	}
	return data, nil
}

// UpdateMMAndSite обновляет mattermost_id и site_id пользователя (nil не трогается).
func (s *Service) UpdateMMAndSite(ctx context.Context, tx repository.Tx, dto *models.UserDataDTO) error {
	err := s.repo.UpdateMMAndSite(ctx, tx, dto)
	if err != nil {
		return fmt.Errorf("failed to update mattermost_id and site_id: %w", err)
	}
	return nil
}
