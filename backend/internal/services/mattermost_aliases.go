package services

import (
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/Alexander272/IssueTrack/backend/internal/services/authz"
	"github.com/Alexander272/IssueTrack/backend/internal/services/mattermost"
	"github.com/Alexander272/IssueTrack/backend/internal/services/notifications"
	"github.com/Alexander272/IssueTrack/backend/internal/services/tickets"
	"github.com/Alexander272/IssueTrack/backend/internal/services/users"
)

// Алиасы домена Mattermost. Фасад вынесен в services/mattermost,
// корневой пакет хранит совместимые имена для композиционного корня,
// планировщика и HTTP-обработчиков. Убираются на шаге очистки.
type (
	MattermostService = mattermost.MattermostService
	MattermostDeps    = mattermost.MattermostDeps
	Mattermost        = mattermost.Mattermost
	ActionResult      = mattermost.ActionResult
	SyncUsersResult   = mattermost.SyncUsersResult
)

func NewMattermostService(deps *MattermostDeps) *MattermostService {
	return mattermost.NewMattermostService(deps)
}

func NewMattermostNotifier(mmRepo repository.Mattermost, userSvc users.Users, sender tickets.MattermostSender, policies authz.AccessPolicies, baseURL string) notifications.Notifier {
	return mattermost.NewMattermostNotifier(mmRepo, userSvc, sender, policies, baseURL)
}
