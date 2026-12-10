package mattermost

import (
	"context"
	"fmt"
	"strings"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/pkg/logger"
	"github.com/google/uuid"
)

// PluginPreviewModifier отдаёт форме создания тот же выбор подкатегории, который
// TicketService.Create сделает при сохранении. Реалм берётся из scope плагина,
// а не из тела запроса: client не может подсунуть чужой реалм.
func (s *MattermostService) PluginPreviewModifier(ctx context.Context, scope models.PluginScope, dto *models.ModifierPreviewDTO) (*models.CategoryModifierShort, error) {
	settings, err := s.resolvePluginSettings(ctx, scope)
	if err != nil {
		return nil, err
	}
	preview := *dto
	preview.RealmID = settings.RealmID
	return s.tickets.PreviewModifierByKeywords(ctx, &preview)
}

// PluginCreateTicket создаёт заявку из формы плагина (аналог
// HandleDialogSubmission) и прикрепляет загруженные файлы. Возвращает результат
// с ID, номером и ссылкой на страницу заявки.
func (s *MattermostService) PluginCreateTicket(ctx context.Context, input *models.PluginCreateTicketInput) (*models.PluginCreateTicketResult, error) {
	settings, err := s.resolvePluginSettings(ctx, input.PluginScope)
	if err != nil {
		return nil, err
	}

	var siteID *uuid.UUID
	if input.SiteID != uuid.Nil {
		siteID = &input.SiteID
	}

	creator, err := s.resolveOrCreateUser(ctx, settings.RealmID, input.MmUserID, siteID)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve user: %w", err)
	}

	dto := &models.TicketDTO{
		Title:     input.Title,
		Status:    models.StatusOpen,
		RealmID:   &settings.RealmID,
		CreatorID: creator.ID,
		Actor:     &models.Actor{ID: creator.ID, Name: creator.Username},
	}
	if input.Description != "" {
		dto.Description = input.Description
	}

	// Категория подставляет группу и приоритет по умолчанию, но только если
	// менеджер не выбрал их явно в форме. Дальше ролевые ограничения применяет
	// TicketService.Create: для пользователя без полных прав группа/приоритет
	// берутся из категории, заказчик необязателен (по умолчанию им становится
	// создатель), а исполнителем можно назначить любого активного исполнителя
	// реалма (в т.ч. себя — «беру заявку на себя», даже если категория ведёт в
	// чужую группу).
	if input.CategoryID != uuid.Nil {
		dto.CategoryID = input.CategoryID
		cat, err := s.categories.GetByID(ctx, &models.GetCategoryByIdDTO{ID: input.CategoryID, RealmID: settings.RealmID})
		if err != nil {
			return nil, fmt.Errorf("invalid category: %w", err)
		}
		if input.GroupID == uuid.Nil {
			groupID := cat.GroupID
			dto.GroupID = &groupID
		}
		if input.Priority == "" && cat.Priority != "" {
			dto.Priority = cat.Priority
		}
	}
	if input.CategoryModifierID != uuid.Nil {
		// Подкатегория приходит из формы плагина, но решает всё TicketService.Create:
		// он проверит роль, статус, принадлежность к категории и разово подставит
		// срок/приоритет. MarkProvided обязателен — DTO собран вручную, а не из JSON.
		dto.CategoryModifierID = &input.CategoryModifierID
		dto.MarkProvided("categoryModifierId")
	}
	if input.GroupID != uuid.Nil {
		dto.GroupID = &input.GroupID
	}
	if input.Priority != "" {
		dto.Priority = models.Priority(input.Priority)
		// DTO собран вручную, а не из JSON: без MarkProvided TicketService
		// не отличит явный выбор от дефолта и заменит его значением
		// подкатегории (см. applyModifierValues).
		dto.MarkProvided("priority")
	}
	if input.AssigneeID != uuid.Nil {
		dto.AssigneeID = &input.AssigneeID
	}
	if input.OwnerID != uuid.Nil {
		dto.OwnerID = &input.OwnerID
	}
	if input.DueDate != nil {
		dto.DueDate = input.DueDate
		// То же для срока: подкатегория не должна затирать явно выбранную дату.
		dto.MarkProvided("dueDate")
	}
	dto.OwnerMuted = input.OwnerMuted
	// Наблюдатели («Уведомлять»). Поле передаётся только менеджеру и
	// исполнителю; у «чистого» заявителя его нет. Право менять список
	// проверяет validateAndPrepareNotifiers внутри TicketService.Create —
	// заявитель-заказчик получит ErrPermissionDenied, как и в вебе.
	// MarkProvided нужен потому, что DTO собирается вручную, а не из JSON:
	// без него Create не увидит поле и не синхронизирует наблюдателей.
	if len(input.NotifierIDs) > 0 {
		dto.NotifierIDs = input.NotifierIDs
		dto.MarkProvided("notifierIds")
	}

	if dto.GroupID != nil {
		group, err := s.groups.GetByID(ctx, &models.GetGroupDTO{ID: *dto.GroupID})
		if err == nil {
			if dto.AssigneeID == nil && group.DefaultAssigneeID != nil {
				dto.AssigneeID = group.DefaultAssigneeID
			}
			if dto.ManagerID == nil && group.ManagerID != nil {
				dto.ManagerID = group.ManagerID
			}
		}
	}
	if siteID != nil {
		dto.SiteID = *siteID
	}

	if err := s.tickets.Create(ctx, dto); err != nil {
		return nil, fmt.Errorf("failed to create ticket: %w", err)
	}

	logger.Info("ticket created from mm plugin",
		logger.StringAttr("ticket_id", dto.ID.String()),
		logger.StringAttr("mm_user", input.MmUserID),
		logger.StringAttr("channel_id", input.ChannelID),
		logger.IntAttr("files", len(input.Files)),
	)

	for _, f := range input.Files {
		att, err := s.tickets.UploadAttachment(ctx, nil, &models.UploadAttachmentDTO{
			EntityType: "ticket",
			EntityID:   *dto.ID,
			FileName:   f.FileName,
			FileSize:   f.FileSize,
			MimeType:   f.MimeType,
			File:       f.Content,
			UploadedBy: dto.CreatorID,
			Realm:      dto.RealmID.String(),
		})
		if err != nil {
			logger.Warn("failed to upload plugin attachment",
				logger.StringAttr("ticket_id", dto.ID.String()),
				logger.StringAttr("file_name", f.FileName),
				logger.ErrAttr(err),
			)
			continue
		}
		logger.Info("attachment created from plugin file",
			logger.StringAttr("ticket_id", dto.ID.String()),
			logger.StringAttr("attachment_id", att.ID.String()),
			logger.StringAttr("file_name", f.FileName),
		)
	}

	result := &models.PluginCreateTicketResult{
		ID:    *dto.ID,
		Title: dto.Title,
	}
	if dto.TicketNumber > 0 {
		result.Number = dto.TicketNumber
	}
	if s.baseURL != "" {
		result.Link = fmt.Sprintf("%s/tasks/%s", s.baseURL, dto.ID)
	}
	result.DeepLink = pluginDeepLink(*dto.ID)

	return result, nil
}

// PluginListMine возвращает заявки пользователя в реалме канала: активные
// (open/in_progress/pending/on_hold/resolved) либо архив (closed/cancelled).
// Вкладка «Мои заявки» всегда ограничена заявками, где пользователь автор или
// заказчик, — включая начальника области, иначе архив отдавал бы всю закрытую
// историю реалма.
func (s *MattermostService) PluginListMine(ctx context.Context, query *models.PluginTicketListQuery) (*models.PluginTicketListResult, error) {
	settings, err := s.resolvePluginSettings(ctx, query.PluginScope)
	if err != nil {
		return nil, err
	}
	mmUserID := query.PluginScope.MmUserID

	user, err := s.resolveOrCreateUser(ctx, settings.RealmID, mmUserID, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve user: %w", err)
	}

	statuses := []models.TicketStatus{
		models.StatusOpen,
		models.StatusInProgress,
		models.StatusPending,
		models.StatusOnHold,
		// resolved показываем владельцу, чтобы можно было «подтвердить решение»
		// или «вернуть в работу» прямо из плагина.
		models.StatusResolved,
	}
	if query.Archived {
		statuses = []models.TicketStatus{models.StatusClosed, models.StatusCancelled}
	}

	mode := "created_or_owned"

	filter := &models.TicketFilter{
		RealmID:  &settings.RealmID,
		Statuses: statuses,
		Actor:    &models.Actor{ID: user.ID, Name: user.Username},
		// «Мои заявки» строго по атрибутам: mode=created_or_owned сервис не
		// применяет к начальнику области, поэтому фильтр ставим явно.
		Mode:             &mode,
		CreatedOrOwnedBy: &user.ID,
		ClosedAtFrom:     query.ClosedAtFrom,
		ClosedAtTo:       query.ClosedAtTo,
	}
	if query.Archived {
		archived := true
		filter.Archived = &archived
		filter.Limit = pluginPageLimit(query.Limit)
		filter.Offset = query.Offset
		if filter.Offset < 0 {
			filter.Offset = 0
		}
	}
	if search := strings.TrimSpace(query.Search); search != "" {
		filter.Search = &search
	}

	tickets, total, err := s.tickets.Get(ctx, filter)
	if err != nil {
		return nil, fmt.Errorf("failed to get user tickets: %w", err)
	}

	list := make([]models.PluginTicketShort, 0, len(tickets))
	for _, t := range tickets {
		item := models.PluginTicketShort{
			ID:          t.ID,
			Title:       t.Title,
			Description: t.Description,
			Status:      t.Status,
			Priority:    t.Priority,
			CreatedAt:   t.CreatedAt,
			Category:    t.Category,
			Site:        t.Site,
		}
		if t.TicketNumber != nil {
			item.Number = *t.TicketNumber
		}
		if s.baseURL != "" {
			item.Link = fmt.Sprintf("%s/tasks/%s", s.baseURL, t.ID)
		}
		item.DeepLink = pluginDeepLink(t.ID)
		list = append(list, item)
	}

	return &models.PluginTicketListResult{Items: list, Total: total}, nil
}
