package mattermost

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/services/tickets"
	"github.com/google/uuid"
)

// PluginGetTicket возвращает заявку по ID с проверкой права чтения.
// Пользователь, не имеющий доступа к заявке, получает ErrPermissionDenied.
func (s *MattermostService) PluginGetTicket(ctx context.Context, scope models.PluginScope, ticketID string) (*models.PluginTicketDetail, error) {
	settings, err := s.resolvePluginSettings(ctx, scope)
	if err != nil {
		return nil, err
	}

	id, err := uuid.Parse(ticketID)
	if err != nil {
		return nil, models.ErrInvalidInput
	}

	return s.ticketDetail(ctx, settings, scope.MmUserID, id)
}

// ticketDetail собирает полный портрет заявки для клиента Mattermost (плагин или
// бот). Проверка права чтения — не отдельный шаг, а следствие вызова
// Tickets.GetByID от имени пользователя: он гоняет атрибутную модель доступа.
// Поэтому вызывающий не может отрисовать чужую заявку, даже разыскав её по номеру.
//
// Вынесено из PluginGetTicket, чтобы плагин и бот читали заявку одним кодом:
// набор полей и правила кнопок владельца тогда не могут разойтись.
func (s *MattermostService) ticketDetail(ctx context.Context, settings *models.RealmMattermost, mmUserID string, id uuid.UUID) (*models.PluginTicketDetail, error) {
	user, err := s.resolveOrCreateUser(ctx, settings.RealmID, mmUserID, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve user: %w", err)
	}

	ticket, err := s.tickets.GetByID(ctx, &models.GetTicketByIdDTO{
		ID:      id,
		Actor:   &models.Actor{ID: user.ID, Name: user.Username},
		RealmID: settings.RealmID.String(),
	})
	if err != nil {
		return nil, err
	}

	detail := &models.PluginTicketDetail{
		ID:                ticket.ID,
		Title:             ticket.Title,
		Description:       ticket.Description,
		Status:            ticket.Status,
		Priority:          ticket.Priority,
		CreatedAt:         ticket.CreatedAt,
		DueDate:           ticket.DueDate,
		Category:          ticket.Category,
		CategoryModifier:  ticket.CategoryModifier,
		Site:              ticket.Site,
		Creator:           ticket.Creator,
		Owner:             ticket.Owner,
		Assignee:          ticket.Assignee,
		Notifiers:         ticket.Notifiers,
		DuplicateOfNumber: ticket.DuplicateOfNumber,
	}
	if ticket.TicketNumber != nil {
		detail.Number = *ticket.TicketNumber
	}
	for _, att := range ticket.Attachments {
		if att == nil || att.CommentID != nil {
			continue
		}
		detail.Attachments = append(detail.Attachments, s.pluginAttachmentDTO(att))
	}
	if s.baseURL != "" {
		detail.Link = fmt.Sprintf("%s/tasks/%s", s.baseURL, ticket.ID)
	}
	detail.DeepLink = pluginDeepLink(ticket.ID)

	// Решения владельца — из общей формулы ownerDecisions, чтобы плагин и веб
	// (AccessFlags) не разъезжались в наборе кнопок.
	detail.CanCancel, detail.CanConfirm, detail.CanReopen = tickets.OwnerDecisions(ticket, user.ID)
	if ticket.Access != nil {
		detail.CanPickModifier = ticket.Access.CanPickModifier
	}

	return detail, nil
}

// PluginGetTicketLinkContext отдаёт заявку для страницы, открытой по deep-link
// ссылке вида /plug/issuetrack/ticket/<uuid>. В отличие от PluginGetTicket
// канал не принимается: реалм определяется по самой заявке, из него берётся
// привязанный канал, который возвращается клиенту для остальных запросов.
// Проверка прав не дублируется — её выполняет PluginGetTicket внутри.
func (s *MattermostService) PluginGetTicketLinkContext(ctx context.Context, mmUserID, ticketID string) (*models.PluginTicketLinkContext, error) {
	id, err := uuid.Parse(ticketID)
	if err != nil {
		return nil, models.ErrInvalidInput
	}

	realmID, err := s.tickets.GetRealmIDByTicketID(ctx, id)
	if err != nil {
		return nil, err
	}

	settings, err := s.repo.GetByRealm(ctx, realmID)
	if err != nil {
		return nil, err
	}
	if !settings.IsActive {
		return nil, models.ErrChannelNotBound
	}

	detail, err := s.PluginGetTicket(ctx, models.PluginScope{
		ChannelID: settings.ChannelID,
		MmUserID:  mmUserID,
	}, ticketID)
	if err != nil {
		return nil, err
	}

	return &models.PluginTicketLinkContext{
		ChannelID: settings.ChannelID,
		Detail:    detail,
	}, nil
}

// PluginChangeStatus меняет статус заявки из плагина MM. Используется для
// действий владельца: «Подтвердить решение» (resolved → closed), «Вернуть в
// работу» (resolved → in_progress), «Отменить заявку» (активный → cancelled).
// Все правила перехода и прав доступа (canChangeStatus / ownerTransitionAllowed,
// терминальные статусы, закрытие только из resolved и т.д.) применяет
// TicketService.Update.
func (s *MattermostService) PluginChangeStatus(ctx context.Context, scope models.PluginScope, ticketID, status string) error {
	settings, err := s.resolvePluginSettings(ctx, scope)
	if err != nil {
		return err
	}
	mmUserID := scope.MmUserID

	id, err := uuid.Parse(ticketID)
	if err != nil {
		return models.ErrInvalidInput
	}

	next := models.TicketStatus(status)
	if !next.IsValid() {
		return models.ErrInvalidInput
	}

	user, err := s.resolveOrCreateUser(ctx, settings.RealmID, mmUserID, nil)
	if err != nil {
		return fmt.Errorf("failed to resolve user: %w", err)
	}

	return s.changeTicketStatus(ctx, user, settings.RealmID, id, next)
}

// PluginGetComments возвращает общедоступные комментарии заявки (в порядке
// создания — как диалог). Внутренние комментарии плагину не отдаются.
func (s *MattermostService) PluginGetComments(ctx context.Context, scope models.PluginScope, ticketID string) ([]models.PluginComment, error) {
	settings, err := s.resolvePluginSettings(ctx, scope)
	if err != nil {
		return nil, err
	}
	mmUserID := scope.MmUserID

	id, err := uuid.Parse(ticketID)
	if err != nil {
		return nil, models.ErrInvalidInput
	}

	user, err := s.resolveOrCreateUser(ctx, settings.RealmID, mmUserID, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve user: %w", err)
	}

	comments, err := s.comments.GetByTicket(ctx, id, user.ID, settings.RealmID.String())
	if err != nil {
		return nil, err
	}

	out := make([]models.PluginComment, 0, len(comments))
	for _, c := range comments {
		if c == nil || c.IsInternal {
			continue
		}
		item := models.PluginComment{
			ID:        c.ID,
			Text:      c.Text,
			CreatedAt: c.CreatedAt,
		}
		if c.User != nil {
			item.User = &models.PluginCommentUser{ID: c.User.ID, Name: pluginUserName(*c.User)}
		}
		for _, att := range c.Attachments {
			if att == nil {
				continue
			}
			item.Attachments = append(item.Attachments, &models.PluginCommentAttachment{
				ID:       att.ID,
				FileName: att.FileName,
				FileSize: att.FileSize,
				MimeType: att.MimeType,
			})
		}
		out = append(out, item)
	}

	return out, nil
}

// PluginCreateComment создаёт общедоступный комментарий к заявке (проверка
// work-доступа и файлы — через CommentService.Create, атомарно). Требуется
// текст или хотя бы один файл.
func (s *MattermostService) PluginCreateComment(ctx context.Context, input *models.PluginCreateCommentInput) (*models.PluginComment, error) {
	settings, err := s.resolvePluginSettings(ctx, input.PluginScope)
	if err != nil {
		return nil, err
	}

	ticketID, err := uuid.Parse(input.TicketID)
	if err != nil {
		return nil, models.ErrInvalidInput
	}

	text := strings.TrimSpace(input.Text)
	if text == "" && len(input.Files) == 0 {
		return nil, models.ErrInvalidInput
	}

	user, err := s.resolveOrCreateUser(ctx, settings.RealmID, input.MmUserID, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve user: %w", err)
	}

	files := make([]*models.UploadAttachmentDTO, 0, len(input.Files))
	for i := range input.Files {
		f := input.Files[i]
		files = append(files, &models.UploadAttachmentDTO{
			EntityType: "ticket",
			EntityID:   ticketID,
			FileName:   f.FileName,
			FileSize:   f.FileSize,
			MimeType:   f.MimeType,
			File:       f.Content,
			UploadedBy: user.ID,
			Realm:      settings.RealmID.String(),
		})
	}

	comment, err := s.comments.Create(ctx, nil, &models.CreateCommentDTO{
		Text:       text,
		TicketID:   ticketID,
		IsInternal: false,
		Type:       "",
		UserID:     user.ID,
		Realm:      settings.RealmID.String(),
		Files:      files,
	})
	if err != nil {
		return nil, err
	}

	return &models.PluginComment{
		ID:        comment.ID,
		Text:      text,
		CreatedAt: comment.CreatedAt,
		User:      &models.PluginCommentUser{ID: user.ID, Name: pluginUserName(models.UserShort{ID: user.ID, Username: user.Username, FirstName: user.FirstName, LastName: user.LastName})},
	}, nil
}

// PluginGetAttachmentContent возвращает вложение заявки и поток его файла
// (доступ проверяется внутри AttachmentService.GetContent).
func (s *MattermostService) PluginGetAttachmentContent(ctx context.Context, scope models.PluginScope, attachmentID string) (*models.Attachment, io.ReadCloser, error) {
	settings, err := s.resolvePluginSettings(ctx, scope)
	if err != nil {
		return nil, nil, err
	}
	mmUserID := scope.MmUserID

	id, err := uuid.Parse(attachmentID)
	if err != nil {
		return nil, nil, models.ErrInvalidInput
	}

	user, err := s.resolveOrCreateUser(ctx, settings.RealmID, mmUserID, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to resolve user: %w", err)
	}

	return s.attachments.GetContent(ctx, id, user.ID, settings.RealmID.String())
}
