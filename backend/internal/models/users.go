package models

import (
	"strings"
	"time"

	"github.com/google/uuid"
)

type UserCapabilities struct {
	ManagedGroupIDs []uuid.UUID `json:"managedGroupIds"`
	MemberGroupIDs  []uuid.UUID `json:"memberGroupIds"`
	IsRealmAdmin    bool        `json:"isRealmAdmin"`
}

// MembershipFilter задаёт фильтр списка пользователей realm по членству в группах.
type MembershipFilter string

const (
	// MembershipAll — все пользователи realm (без фильтра).
	MembershipAll MembershipFilter = "all"
	// MembershipCustomers — пользователи, не состоящие ни в одной группе («заказчики»).
	MembershipCustomers MembershipFilter = "customers"
	// MembershipExecutors — пользователи, состоящие хотя бы в одной группе («исполнители»).
	MembershipExecutors MembershipFilter = "executors"
)

type User struct {
	ID           uuid.UUID  `json:"id" db:"id"`
	MattermostID *string    `json:"mattermostId" db:"mattermost_id"`
	Email        string     `json:"email" db:"email"`
	Name         string     `json:"name" db:"name"`
	SiteID       *uuid.UUID `json:"siteId" db:"site_id"`
	CreatedAt    time.Time  `json:"createdAt" db:"created_at"`
	UpdatedAt    time.Time  `json:"updatedAt" db:"updated_at"`

	Permissions  map[string][]string          `json:"permissions"`
	Realms       []*UserRealm                 `json:"realms,omitempty"`
	Capabilities map[string]*UserCapabilities `json:"capabilities"`

	AccessToken  string `json:"token"`
	RefreshToken string `json:"-"`
}

type UserDTO struct {
	ID           uuid.UUID  `json:"id" db:"id"`
	MattermostID *string    `json:"mattermostId" db:"mattermost_id"`
	Username     string     `json:"username" db:"username" binding:"required"`
	Email        string     `json:"email" db:"email"`
	FirstName    string     `json:"firstName" db:"first_name"`
	LastName     string     `json:"lastName" db:"last_name"`
	SiteID       *uuid.UUID `json:"siteId" db:"site_id"`
}

type Actor struct {
	ID   uuid.UUID
	Name string
}

// ActorID возвращает id актора или nil, если актор не задан.
func ActorID(a *Actor) *uuid.UUID {
	if a == nil || a.ID == uuid.Nil {
		return nil
	}
	id := a.ID
	return &id
}

// PersonName собирает «Фамилия Имя» и убирает пробелы только по краям:
// внутренние пробелы не схлопываются. Единая формула для всех подписей
// пользователя (журнал, уведомления, плагин, оборудование).
func PersonName(lastName, firstName string) string {
	return strings.TrimSpace(lastName + " " + firstName)
}

// UserShortLabel собирает «Фамилия Имя» пользователя; без ФИО — username.
func UserShortLabel(u *UserShort) string {
	if u == nil {
		return ""
	}
	name := PersonName(u.LastName, u.FirstName)
	if name == "" {
		return u.Username
	}
	return name
}

type UserShort struct {
	ID             uuid.UUID `json:"id"`
	Username       string    `json:"username" db:"username"`
	FirstName      string    `json:"firstName" db:"first_name"`
	LastName       string    `json:"lastName" db:"last_name"`
	Email          string    `json:"email" db:"email"`
	InternalNumber string    `json:"internalNumber,omitempty"`
}

// UserSource — происхождение пользователя. Определяет, кто владеет его учётной
// записью и можно ли удалять его синхронизацией с Keycloak.
type UserSource string

const (
	// UserSourceKeycloak — канонический источник, сотрудник синхронизируется
	// из Keycloak и его id совпадает с Keycloak sub.
	UserSourceKeycloak UserSource = "keycloak"
	// UserSourceMattermost — пользователь создан из Mattermost (resolveOrCreateUser),
	// учётной записи в Keycloak у него нет: в веб он не входит. Такие записи
	// синхронизация с Keycloak удалять не должна — иначе по ON DELETE CASCADE
	// исчезнут его заявки.
	UserSourceMattermost UserSource = "mattermost"
)

// IsFromMattermost сообщает, что пользователь создан из Mattermost.
func (s UserSource) IsFromMattermost() bool {
	return s == UserSourceMattermost
}

type UserData struct {
	ID           uuid.UUID `json:"id" db:"id"`
	MattermostID *string   `json:"mattermostId" db:"mattermost_id"`
	Username     string    `json:"username" db:"username"`
	FirstName    string    `json:"firstName" db:"first_name"`
	LastName     string    `json:"lastName" db:"last_name"`
	Email        string    `json:"email" db:"email"`
	// RoleId       string  `json:"roleId" db:"role_id"`
	SiteID         *string `json:"siteId" db:"site_id"`
	DepartmentID   *string `json:"departmentId" db:"department_id"`
	DepartmentName string  `json:"departmentName" db:"department_name"`
	// DepartmentAbbreviation — сокращение отдела («ОП»): подмешивается в поиск людей.
	DepartmentAbbreviation string     `json:"departmentAbbreviation" db:"department_abbreviation"`
	IsActive               bool       `json:"isActive" db:"is_active"`
	IsSystem               bool       `json:"isSystem" db:"is_system"`
	InternalNumber         string     `json:"internalNumber" db:"internal_number"`
	Source                 UserSource `json:"source" db:"source"`
	CreatedAt              time.Time  `json:"createdAt" db:"created_at"`

	Realms []*UserRealm `json:"realms,omitempty"`
}

type UserDataDTO struct {
	ID             uuid.UUID  `json:"id" db:"id"`
	MattermostID   *string    `json:"mattermostId" db:"mattermost_id"`
	Username       string     `json:"username" db:"username" binding:"required"`
	FirstName      string     `json:"firstName" db:"first_name"`
	LastName       string     `json:"lastName" db:"last_name"`
	Email          string     `json:"email" db:"email"`
	SiteID         *uuid.UUID `json:"siteId" db:"site_id"`
	IsActive       bool       `json:"isActive" db:"is_active"`
	IsSystem       bool       `json:"isSystem" db:"is_system"`
	InternalNumber string     `json:"internalNumber" db:"internal_number"`
	// Source — происхождение пользователя. Пустое значение при вставке
	// нормализуется в 'keycloak' (см. postgres.userRepo.CreateSeveral).
	Source UserSource `json:"source" db:"source"`
	Actor  *Actor
	Realms []*UserRealmDTO `json:"realms"`
}

type UpdateAccountDTO struct {
	ID             uuid.UUID `json:"id"`
	IsActive       bool      `json:"isActive"`
	MattermostID   *string   `json:"mattermostId"`
	InternalNumber string    `json:"internalNumber"`
	Actor          *Actor
	Realms         []*UserRealmDTO `json:"realms,omitempty"`
	// RealmID — realm запроса (заголовок realm), выставляется хендлером из контекста.
	// Привязки ролей в dto.Realms допустимы только внутри этого realm: защита от
	// кросс-реалмовой эскалации (users:write проверяется Casbin по домену запроса).
	RealmID uuid.UUID `json:"-"`
}

type UserRole struct {
	UserID   uuid.UUID
	RoleName string
	Realm    string
}

type UserRoleDTO struct {
	UserID  uuid.UUID `json:"userId" db:"user_id"`
	RoleID  uuid.UUID `json:"roleId" db:"role_id"`
	ActorID uuid.UUID `json:"actorId" db:"actor_id"`
}
