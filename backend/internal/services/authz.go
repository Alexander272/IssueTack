package services

import "github.com/Alexander272/IssueTrack/backend/internal/services/authz"

// Алиасы на доменный пакет authz. Авторизация (Casbin, роли, права, сессии)
// вынесена, но потребители (tickets, checklists, mattermost, handlers) ещё живут
// в корневом пакете; алиасы позволяют им не меняться в этом шаге. Убираются на
// шаге очистки вместе с переездом потребителей на прямой импорт.
type (
	AccessPolicies = authz.AccessPolicies
	Permissions    = authz.Permissions
	Roles          = authz.Roles
	RoleHierarchy  = authz.RoleHierarchy
	Realms         = authz.Realms
	UserRealms     = authz.UserRealms
	Session        = authz.Session
)
