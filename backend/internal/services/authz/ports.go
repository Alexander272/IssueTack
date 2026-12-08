package authz

import (
	"context"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
)

// PolicyUsers — узкий порт пользователей для сборки Casbin-политик: адаптеру
// нужна только загрузка привязок пользователей к ролям. Полный сервис
// пользователей здесь не нужен.
type PolicyUsers interface {
	LoadPolicy(ctx context.Context) ([]*models.UserRole, error)
}

// SessionUsers — узкий порт пользователей для сессий: только профиль по id
// (из него берётся площадка пользователя).
type SessionUsers interface {
	GetByID(ctx context.Context, id uuid.UUID) (*models.UserData, error)
}

// SessionGroups — узкий порт групп для сессий: управляемые и членские группы
// пользователя в реалме. Операции управления группами сессиям недоступны.
type SessionGroups interface {
	GetManagedGroups(ctx context.Context, userID uuid.UUID, realmID *uuid.UUID) ([]uuid.UUID, error)
	GetMemberGroups(ctx context.Context, userID uuid.UUID, realmID *uuid.UUID) ([]uuid.UUID, error)
}

// SessionUserRealms — узкий порт привязок пользователя к реалмам.
type SessionUserRealms interface {
	GetByUserID(ctx context.Context, userID uuid.UUID) ([]*models.UserRealm, error)
}

// SupervisorChecker — узкий порт проверки «начальника области». Сессиям нужен
// только этот признак; остальные проверки доступа к заявкам — не их дело.
type SupervisorChecker interface {
	IsRealmSupervisor(ctx context.Context, userID uuid.UUID, realm string) (bool, error)
}
