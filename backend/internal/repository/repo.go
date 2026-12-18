package repository

import (
	"github.com/Alexander272/IssueTrack/backend/internal/config"
	"github.com/Alexander272/IssueTrack/backend/internal/repository/postgres"
	redis_repo "github.com/Alexander272/IssueTrack/backend/internal/repository/redis"
	"github.com/go-redis/redis/v8"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Tx — транзакция БД. Алиас, а не отдельный интерфейс: реализация транзакции
// живёт в postgres, а сервисы знают только узкий срез repository.Tx — иначе
// каждый файл сервисов тянет в импорты конкретный драйвер.
type Tx = postgres.Tx

// DuplicateNode — узел цепочки дублей. Алиас, а не интерфейс: сервисам нужен
// только тип, конкретный драйвер остаётся в postgres (как у Tx).
type DuplicateNode = postgres.DuplicateNode

// DuplicateActivityCounts — счётчики активности связанной заявки. Алиас по той
// же причине, что и DuplicateNode.
type DuplicateActivityCounts = postgres.DuplicateActivityCounts

type Transaction interface {
	postgres.Transaction
}

type Realms interface {
	postgres.Realm
}
type Roles interface {
	postgres.Roles
}
type RoleHierarchy interface {
	postgres.RoleHierarchy
}
type Permissions interface {
	postgres.Permissions
}
type AuditLogs interface {
	postgres.AuditLogs
}
type Users interface {
	postgres.Users
}
type UserRealms interface {
	postgres.UserRealms
}

type SessionCache interface {
	redis_repo.SessionCache
}

type Groups interface {
	postgres.Groups
}
type Categories interface {
	postgres.Categories
}
type CategoryGroups interface {
	postgres.CategoryGroups
}
type CategoryModifiers interface {
	postgres.CategoryModifiers
}
type Sites interface {
	postgres.Sites
}
type Departments interface {
	postgres.Departments
}
type SiteLocations interface {
	postgres.SiteLocations
}
type Tickets interface {
	postgres.Tickets
}
type Statistics interface {
	postgres.Statistics
}
type Subtasks interface {
	postgres.Subtasks
}
type Attachments interface {
	postgres.Attachments
}
type Checklists interface {
	postgres.Checklists
}
type Comments interface {
	postgres.Comments
}
type ActivityLog interface {
	postgres.ActivityLog
}
type Notifications interface {
	postgres.Notifications
}
type TicketSubscriptions interface {
	postgres.TicketSubscriptions
}
type TicketFavorites interface {
	postgres.TicketFavorites
}
type Equipment interface {
	postgres.Equipment
}
type Licenses interface {
	postgres.Licenses
}
type DueDateRequests interface {
	postgres.DueDateRequests
}
type Mattermost interface {
	postgres.MattermostRepoInterface
}

type Calendar interface {
	postgres.CalendarRepo
}

type Repository struct {
	Transaction
	Realms
	Roles
	RoleHierarchy
	Permissions
	AuditLogs
	Users
	UserRealms
	SessionCache
	Groups
	Categories
	CategoryGroups
	CategoryModifiers
	Sites
	Departments
	SiteLocations
	Tickets
	Statistics
	Subtasks
	Attachments
	Checklists
	Comments
	ActivityLog
	Notifications
	TicketSubscriptions
	TicketFavorites
	Equipment
	Licenses
	DueDateRequests
	Mattermost
	Calendar
}

func NewRepository(pool *pgxpool.Pool, memDB *redis.Client, conf config.AuthConfig) *Repository {
	transaction := postgres.NewTransactionRepo(pool)

	return &Repository{
		Transaction:   transaction,
		Realms:        postgres.NewRealmRepo(pool, transaction),
		Roles:         postgres.NewRoleRepo(pool, transaction),
		RoleHierarchy: postgres.NewRoleHierarchyRepo(pool, transaction),
		Permissions:   postgres.NewPermissionRepo(pool, transaction),
		AuditLogs:     postgres.NewAuditRepo(pool, transaction),
		Users:         postgres.NewUserRepo(pool, transaction),
		UserRealms:    postgres.NewUserRealmRepo(pool, transaction),

		SessionCache: redis_repo.NewSessionCacheRepo(memDB, conf.AccessTokenTTL),

		Groups:              postgres.NewGroupRepo(pool, transaction),
		Categories:          postgres.NewCategoryRepo(pool),
		CategoryGroups:      postgres.NewCategoryGroupRepo(pool),
		CategoryModifiers:   postgres.NewCategoryModifierRepo(pool),
		Sites:               postgres.NewSiteRepo(pool),
		Departments:         postgres.NewDepartmentRepo(pool),
		SiteLocations:       postgres.NewSiteLocationRepo(pool),
		Tickets:             postgres.NewTicketRepo(pool, transaction),
		Statistics:          postgres.NewStatisticsRepo(pool),
		Subtasks:            postgres.NewSubtaskRepo(pool, transaction),
		Attachments:         postgres.NewAttachmentRepo(pool, transaction),
		Checklists:          postgres.NewChecklistRepo(pool, transaction),
		Comments:            postgres.NewCommentRepo(pool, transaction),
		ActivityLog:         postgres.NewActivityRepo(pool, transaction),
		Notifications:       postgres.NewNotificationRepo(pool, transaction),
		TicketSubscriptions: postgres.NewSubscriptionRepo(pool, transaction),
		TicketFavorites:     postgres.NewFavoriteRepo(pool, transaction),
		Equipment:           postgres.NewEquipmentRepo(pool, transaction),
		Licenses:            postgres.NewLicenseRepo(pool, transaction),
		DueDateRequests:     postgres.NewDueDateRequestRepo(pool, transaction),
		Mattermost:          postgres.NewMattermostRepo(pool, transaction),
		Calendar:            postgres.NewCalendarRepo(pool),
	}
}
