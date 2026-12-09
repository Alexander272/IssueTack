package services

import (
	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
	"github.com/Alexander272/IssueTrack/backend/internal/config"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/Alexander272/IssueTrack/backend/internal/services/authz"
	"github.com/Alexander272/IssueTrack/backend/internal/services/catalog"
	"github.com/Alexander272/IssueTrack/backend/internal/services/notifications"
	"github.com/Alexander272/IssueTrack/backend/internal/services/tickets"
	"github.com/Alexander272/IssueTrack/backend/internal/services/txmanager"
	"github.com/Alexander272/IssueTrack/backend/internal/services/users"
)

// Алиасы домена тикетов. Сервисы тикетов вынесены в services/tickets,
// но потребители (handlers, mattermost, equipment, scheduler) ещё живут
// в корневом пакете; алиасы позволяют им не меняться в этом шаге.
// Убираются на шаге очистки вместе с переездом потребителей на прямой импорт.
type (
	Tickets                    = tickets.Tickets
	TicketAccessChecker        = tickets.TicketAccessChecker
	Attachments                = tickets.Attachments
	Comments                   = tickets.Comments
	Subtasks                   = tickets.Subtasks
	Checklists                 = tickets.Checklists
	TicketFavorites            = tickets.TicketFavorites
	ActivityLog                = tickets.ActivityLog
	Statistics                 = tickets.Statistics
	TicketDeps                 = tickets.TicketDeps
	FavoriteCleaner            = tickets.FavoriteCleaner
	MattermostSender           = tickets.MattermostSender
	TicketService              = tickets.TicketService
	ActivityLogService         = tickets.ActivityLogService
	SubtaskService             = tickets.SubtaskService
	AttachmentService          = tickets.AttachmentService
	ChecklistService           = tickets.ChecklistService
	CommentService             = tickets.CommentService
	TicketFavoritesService     = tickets.TicketFavoritesService
	StatisticsService          = tickets.StatisticsService
	TicketAccessService        = tickets.TicketAccessService
)

func NewTicketService(deps *TicketDeps) *tickets.TicketService {
	return tickets.NewTicketService((*tickets.TicketDeps)(deps))
}

func NewActivityLogService(repo repository.ActivityLog, txManager txmanager.Manager) *tickets.ActivityLogService {
	return tickets.NewActivityLogService(repo, txManager)
}

func NewSubtaskService(repo repository.Subtasks, logs ActivityLog, usersSvc users.Users, ticketAccess TicketAccessChecker) *tickets.SubtaskService {
	return tickets.NewSubtaskService(repo, logs, usersSvc, ticketAccess)
}

func NewStatisticsService(repo repository.Statistics, groups catalog.Groups, access TicketAccessChecker) *tickets.StatisticsService {
	return tickets.NewStatisticsService(repo, groups, access)
}

func NewAttachmentService(repo repository.Attachments, conf *config.FileServerConfig, ticketAccess TicketAccessChecker, subtasks Subtasks) *tickets.AttachmentService {
	return tickets.NewAttachmentService(repo, conf, ticketAccess, subtasks)
}

func NewChecklistService(repo repository.Checklists, subtasks Subtasks, policies authz.AccessPolicies) *tickets.ChecklistService {
	return tickets.NewChecklistService(repo, subtasks, policies)
}

func NewTicketFavoritesService(repo repository.TicketFavorites, ticketsSvc Tickets, ticketAccess TicketAccessChecker) *tickets.TicketFavoritesService {
	return tickets.NewTicketFavoritesService(repo, ticketsSvc, ticketAccess)
}

func NewCommentService(repo repository.Comments, ticketAccess TicketAccessChecker, ticketsSvc Tickets, usersSvc users.Users, mmRepo repository.Mattermost, mmSender MattermostSender, notificationsSvc notifications.Notifications, txManager txmanager.Manager, attachments Attachments) *tickets.CommentService {
	return tickets.NewCommentService(repo, ticketAccess, ticketsSvc, usersSvc, mmRepo, mmSender, notificationsSvc, txManager, attachments)
}

func NewTicketAccessService(repo repository.Tickets, groups catalog.Groups, policies authz.AccessPolicies) *tickets.TicketAccessService {
	return tickets.NewTicketAccessService(repo, groups, policies)
}

func OwnerDecisions(ticket *models.Ticket, userID uuid.UUID) (canCancel, canConfirm, canReopen bool) {
	return tickets.OwnerDecisions(ticket, userID)
}
