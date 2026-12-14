package tickets

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/Alexander272/IssueTrack/backend/internal/services/notifications"
	"github.com/Alexander272/IssueTrack/backend/internal/services/txmanager"
	"github.com/Alexander272/IssueTrack/backend/internal/services/users"
	"github.com/Alexander272/IssueTrack/backend/pkg/logger"
	"github.com/google/uuid"
)

const commentDeleteWindow = 15 * time.Minute

// MattermostSender — минимальный интерфейс отправки личного сообщения
// Mattermost. Реализуется типом *mattermost.Most (через встраиваемый DM).
type MattermostSender interface {
	Send(botToken, botUserID, targetUserID, message string) error
}

// CommentService — сервис работы с комментариями к тикетам.
type CommentService struct {
	repo          repository.Comments
	ticketAccess  TicketAccessChecker
	tickets       Tickets
	users         users.Users
	mmRepo        repository.Mattermost
	mmSender      MattermostSender
	notifications notifications.Notifications
	txManager     txmanager.Manager
	attachments   Attachments
}

// NewCommentService создаёт CommentService.
func NewCommentService(repo repository.Comments, ticketAccess TicketAccessChecker, tickets Tickets, users users.Users, mmRepo repository.Mattermost, mmSender MattermostSender, notifications notifications.Notifications, txManager txmanager.Manager, attachments Attachments) *CommentService {
	return &CommentService{
		repo:          repo,
		ticketAccess:  ticketAccess,
		tickets:       tickets,
		users:         users,
		mmRepo:        mmRepo,
		mmSender:      mmSender,
		notifications: notifications,
		txManager:     txManager,
		attachments:   attachments,
	}
}

// Comments — интерфейс работы с комментариями.
type Comments interface {
	// GetByTicket возвращает комментарии тикета с проверкой доступа.
	GetByTicket(ctx context.Context, ticketID uuid.UUID, userID uuid.UUID, realm string) ([]*models.Comment, error)
	// Create создаёт комментарий к тикету.
	Create(ctx context.Context, tx repository.Tx, dto *models.CreateCommentDTO) (*models.Comment, error)
	// Delete удаляет комментарий.
	Delete(ctx context.Context, tx repository.Tx, dto *models.DeleteCommentDTO) error
}

// GetByTicket возвращает комментарии тикета с проверкой доступа и видимостью внутренних комментариев.
func (s *CommentService) GetByTicket(ctx context.Context, ticketID uuid.UUID, userID uuid.UUID, realm string) ([]*models.Comment, error) {
	if err := s.ticketAccess.CheckAccess(ctx, &models.AccessCheckDTO{
		TicketID: ticketID,
		UserID:   userID,
		Action:   "read",
	}); err != nil {
		return nil, err
	}

	showAllInternal := s.ticketAccess.CanSeeInternalComments(ctx, &models.AccessCheckDTO{
		TicketID: ticketID,
		UserID:   userID,
	})

	data, err := s.repo.GetByTicket(ctx, ticketID, userID, showAllInternal)
	if err != nil {
		return nil, fmt.Errorf("failed to get comments: %w", err)
	}

	if s.attachments != nil {
		commentAtts, attsErr := s.attachments.GetForComments(ctx, ticketID, showAllInternal)
		if attsErr != nil {
			return nil, fmt.Errorf("failed to get comment attachments: %w", attsErr)
		}
		for _, c := range data {
			c.Attachments = commentAtts[c.ID]
		}
	}
	return data, nil
}

// Create создаёт комментарий к тикету с проверкой work-доступа.
// Для активных тикетов допускаются как внешние, так и внутренние комментарии
// (при work-доступе); внешний комментарий дополнительно разрешён заказчику (owner)
// даже без work-доступа — это его способ общаться по заявке. Для «замороженных»
// (resolved/closed/cancelled) внешние комментарии запрещены — допустимы только
// внутренние, и только от исполнителя/менеджера группы/начальника области (CheckInternalAssigneeAccess).
// Если транзакция не передана, открывает собственную (owner-tx), чтобы
// запись комментария была атомарной; side-эффекты (Mattermost, уведомления)
// выполняются уже после фикса транзакции.
func (s *CommentService) Create(ctx context.Context, tx repository.Tx, dto *models.CreateCommentDTO) (*models.Comment, error) {
	check := &models.AccessCheckDTO{
		TicketID: dto.TicketID,
		UserID:   dto.UserID,
	}

	ticket, err := s.tickets.GetSummary(ctx, dto.TicketID)
	if err != nil {
		return nil, fmt.Errorf("failed to load ticket for comment access: %w", err)
	}

	if ticket.Status.IsInactive() {
		// «Замороженная» заявка: только внутренние комментарии, внешние запрещены.
		if !dto.IsInternal {
			return nil, models.ErrTicketFrozen
		}
		if err := s.ticketAccess.CheckInternalAssigneeAccess(ctx, check); err != nil {
			if errors.Is(err, models.ErrPermissionDenied) {
				return nil, denyTicketAccess("comment_create", "internal_on_frozen", dto.UserID, dto.TicketID)
			}
			return nil, err
		}
	} else {
		if err := s.ticketAccess.CheckWorkAccess(ctx, check); err != nil {
			// Заказчик (owner) и наблюдатель («Уведомлять») — полноправные участники
			// заявки по чтению, но не «рабочие»: они могут оставлять внешний комментарий
			// к активной заявке, не получая work-доступа (иначе получили бы и смену
			// статусов в обход ownerTransitionAllowed). Внутренние комментарии остаются
			// за исполнителем/менеджером группы. Если заявка скрыта от заказчика
			// (OwnerMuted), доступ по роли заказчика не предоставляется.
			isOwner := ticket.Owner != nil && ticket.Owner.ID == dto.UserID && !ticket.OwnerMuted
			isNotifier := ticket.HasNotifier(dto.UserID)
			if dto.IsInternal || (!isOwner && !isNotifier) {
				if errors.Is(err, models.ErrPermissionDenied) {
					return nil, denyTicketAccess("comment_create", "work_access", dto.UserID, dto.TicketID)
				}
				return nil, err
			}
		}
	}

	comment := &models.Comment{
		ID:         uuid.New(),
		Text:       dto.Text,
		UserID:     &dto.UserID,
		TicketID:   dto.TicketID,
		IsInternal: dto.IsInternal,
		Type:       dto.Type,
	}

	// Создание комментария и привязанных вложений выполняется атомарно в одной
	// транзакции: либо сохраняются все файлы (с comment_id), либо никакие.
	createErr := s.createWithAttachments(ctx, tx, comment, dto.Files)
	if createErr != nil {
		return nil, fmt.Errorf("failed to create comment: %w", createErr)
	}

	// Side-эффекты выполняются только после фикса транзакции и не влияют на сам
	// факт создания комментария — их сбои только логируются.
	s.notifyOwnerViaMattermost(ctx, comment)
	if s.notifications != nil {
		authorLabel := s.commentAuthorLabel(ctx, comment.UserID)
		var actorID uuid.UUID
		if comment.UserID != nil {
			actorID = *comment.UserID
		}
		err := s.notifications.TicketCommented(ctx, &models.NotificationCommentDTO{
			Ticket:      ticket,
			ActorID:     actorID,
			CommentText: comment.Text,
			AuthorLabel: authorLabel,
			IsInternal:  comment.IsInternal,
		})
		if err != nil {
			logger.Warn("failed to notify about comment", logger.StringAttr("ticket_id", comment.TicketID.String()), logger.ErrAttr(err))
		}
	}
	return comment, nil
}

// createWithAttachments создаёт комментарий и, если переданы dto.Files, привязанные
// к нему вложения — атомарно в одной транзакции. Каждый файл создаётся через
// AttachmentService.Upload с проставленным comment_id, так что комментарий и файлы
// сохраняются вместе либо вовсе не сохраняются.
func (s *CommentService) createWithAttachments(ctx context.Context, tx repository.Tx, comment *models.Comment, files []*models.UploadAttachmentDTO) error {
	if tx == nil {
		return s.txManager.WithinTransaction(ctx, func(newTx repository.Tx) error {
			return s.persistCommentAndFiles(ctx, newTx, comment, files)
		})
	}
	return s.persistCommentAndFiles(ctx, tx, comment, files)
}

func (s *CommentService) persistCommentAndFiles(ctx context.Context, tx repository.Tx, comment *models.Comment, files []*models.UploadAttachmentDTO) error {
	if err := s.repo.Create(ctx, tx, comment); err != nil {
		return err
	}
	if len(files) == 0 || s.attachments == nil {
		return nil
	}
	for _, file := range files {
		commentID := comment.ID
		file.CommentID = &commentID
		if _, err := s.attachments.Upload(ctx, tx, file); err != nil {
			return fmt.Errorf("failed to create attachment for comment: %w", err)
		}
	}
	return nil
}

// commentAuthorLabel возвращает «Фамилия Имя» автора комментария для Mattermost.
// Пустая строка — автора не удалось загрузить (best-effort: само сообщение при этом
// доставляется, просто без фразы об авторе).
func (s *CommentService) commentAuthorLabel(ctx context.Context, userID *uuid.UUID) string {
	if userID == nil {
		return ""
	}
	author, err := s.users.GetByID(ctx, *userID)
	if err != nil || author == nil {
		logger.Warn("failed to load comment author", logger.StringAttr("user_id", userID.String()), logger.ErrAttr(err))
		return ""
	}
	return models.UserShortLabel(&models.UserShort{
		ID:        author.ID,
		LastName:  author.LastName,
		FirstName: author.FirstName,
		Username:  author.Username,
	})
}

// notifyOwnerViaMattermost дублирует публичный (не внутренний) комментарий из
// программы владельцу заявки в личном сообщении Mattermost. Сбои интеграции не
// влияют на сам факт создания комментария — они только логируются.
func (s *CommentService) notifyOwnerViaMattermost(ctx context.Context, comment *models.Comment) {
	if comment.IsInternal {
		return
	}
	if s.mmSender == nil || s.users == nil || s.mmRepo == nil {
		return
	}

	ticket, err := s.tickets.GetSummary(ctx, comment.TicketID)
	if err != nil {
		logger.Warn("failed to load ticket for mattermost comment notify", logger.StringAttr("ticket_id", comment.TicketID.String()), logger.ErrAttr(err))
		return
	}
	if ticket.Owner == nil || ticket.RealmID == nil || ticket.OwnerMuted {
		return
	}
	if comment.UserID != nil && ticket.Owner.ID == *comment.UserID {
		return
	}

	ownerUser, err := s.users.GetByID(ctx, ticket.Owner.ID)
	if err != nil || ownerUser.MattermostID == nil || *ownerUser.MattermostID == "" {
		return
	}

	settings, err := s.mmRepo.GetByRealm(ctx, *ticket.RealmID)
	if err != nil || !settings.IsActive {
		return
	}

	title := ticket.Title
	var number string
	if ticket.TicketNumber != nil {
		number = fmt.Sprintf("№%d", *ticket.TicketNumber)
	} else {
		number = "заявка"
	}

	text := fmt.Sprintf("**%s: %s**", number, title)
	if authorLabel := s.commentAuthorLabel(ctx, comment.UserID); authorLabel != "" {
		text += fmt.Sprintf("\n\nКомментарий пользователя %s:\n%s", authorLabel, comment.Text)
	} else {
		text += "\n\n" + comment.Text
	}
	if err := s.mmSender.Send(settings.BotToken, settings.BotUserID, *ownerUser.MattermostID, text); err != nil {
		logger.Warn("failed to send mattermost comment notify", logger.StringAttr("ticket_id", comment.TicketID.String()), logger.ErrAttr(err))
	}
}

// Delete удаляет комментарий; разрешено только автору в течение окна удаления.
func (s *CommentService) Delete(ctx context.Context, tx repository.Tx, dto *models.DeleteCommentDTO) error {
	comment, err := s.repo.GetByID(ctx, dto.ID)
	if err != nil {
		return fmt.Errorf("failed to load comment: %w", err)
	}

	if comment.UserID == nil || *comment.UserID != dto.ActorID {
		return denyTicketAccess("comment_delete", "not_author", dto.ActorID, comment.TicketID)
	}
	if time.Since(comment.CreatedAt) > commentDeleteWindow {
		return models.ErrCommentExpired
	}

	if err := s.repo.Delete(ctx, tx, dto.ID); err != nil {
		return fmt.Errorf("failed to delete comment: %w", err)
	}
	return nil
}
