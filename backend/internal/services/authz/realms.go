package authz

import (
	"context"
	"fmt"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/Alexander272/IssueTrack/backend/internal/services/txmanager"
	"github.com/Alexander272/IssueTrack/backend/pkg/error_bot"
	"github.com/google/uuid"
)

// RealmService управляет realm'ами (пространствами).
type RealmService struct {
	repo      repository.Realms
	txManager txmanager.Manager
	// Хуки жизненного цикла (позднее связывание в композиционном корне):
	// создание подключает фоновые задачи реалма, удаление их снимает.
	onCreated func(ctx context.Context, realmID uuid.UUID) error
	onDeleted func(realmID uuid.UUID)
}

// SetLifecycleHooks подключает хуки создания/удаления реалма. Планировщик
// собирается после RealmService и зависит от уведомлений, поэтому хук
// передаётся сеттером, а не конструктором. nil допустим с обеих сторон.
func (s *RealmService) SetLifecycleHooks(onCreated func(ctx context.Context, realmID uuid.UUID) error, onDeleted func(realmID uuid.UUID)) {
	s.onCreated = onCreated
	s.onDeleted = onDeleted
}

// NewRealmService создаёт сервис управления realm'ами.
func NewRealmService(repo repository.Realms, txManager txmanager.Manager) *RealmService {
	return &RealmService{
		repo:      repo,
		txManager: txManager,
	}
}

// Realms описывает сервис управления realm'ами.
type Realms interface {
	GetAll(ctx context.Context) ([]*models.Realm, error)
	GetByID(ctx context.Context, req *models.GetRealmByIdDTO) (*models.Realm, error)
	Create(ctx context.Context, dto *models.RealmDTO) error
	Update(ctx context.Context, dto *models.RealmDTO) error
	Delete(ctx context.Context, dto *models.DeleteRealmDTO) error
}

// GetAll возвращает список всех realm'ов.
func (s *RealmService) GetAll(ctx context.Context) ([]*models.Realm, error) {
	data, err := s.repo.GetAll(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get realms. error: %w", err)
	}
	return data, nil
}

// GetByID возвращает realm по его идентификатору.
func (s *RealmService) GetByID(ctx context.Context, req *models.GetRealmByIdDTO) (*models.Realm, error) {
	data, err := s.repo.GetByID(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("failed to get realm by id. error: %w", err)
	}
	return data, nil
}

// Create создаёт новый realm в рамках транзакции.
func (s *RealmService) Create(ctx context.Context, dto *models.RealmDTO) error {
	if err := s.txManager.WithinTransaction(ctx, func(tx repository.Tx) error {
		if err := s.repo.Create(ctx, tx, dto); err != nil {
			return fmt.Errorf("failed to create realm. error: %w", err)
		}

		//TODO создать несколько системных ролей, надо бы еще наверное вынести их куда-нибудь

		return nil
	}); err != nil {
		return err
	}

	// Реалм создан (его id проставил репозиторий) — подключаем фоновые задачи.
	// Best-effort: сбой хука не откатывает создание, потерянная регистрация
	// чинится ближайшим стартом приложения.
	if s.onCreated != nil && dto.ID != uuid.Nil {
		if err := s.onCreated(ctx, dto.ID); err != nil {
			error_bot.BestEffort("failed to run realm creation hook", err, map[string]string{"realm_id": dto.ID.String()})
		}
	}
	return nil
}

// Update обновляет данные realm'а.
func (s *RealmService) Update(ctx context.Context, dto *models.RealmDTO) error {
	if err := s.repo.Update(ctx, nil, dto); err != nil {
		return fmt.Errorf("failed to update realm. error: %w", err)
	}
	return nil
}

// Delete удаляет realm по заданным параметрам.
func (s *RealmService) Delete(ctx context.Context, dto *models.DeleteRealmDTO) error {
	//? может надо бы как-то ограничить удаление realm
	if err := s.repo.Delete(ctx, nil, dto); err != nil {
		return fmt.Errorf("failed to delete realm. error: %w", err)
	}

	// Снимаем фоновые задачи реалма; его настройки удалит ON DELETE CASCADE.
	if s.onDeleted != nil {
		s.onDeleted(dto.ID)
	}
	return nil
}
