package mattermost

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/services/catalog"
	"github.com/Alexander272/IssueTrack/backend/internal/services/tickets"
	"github.com/Alexander272/IssueTrack/backend/pkg/logger"
	"github.com/google/uuid"
)

// pluginDeepLink возвращает site-relative ссылку на заявку внутри плагина.
// Абсолютный URL здесь не используется намеренно: site URL сервера MM
// бэкенду неизвестен (см. models.RealmMattermost), а относительный путь
// Mattermost помечает как data-link и открывает через SPA-роутер.
func pluginDeepLink(ticketID uuid.UUID) string {
	return fmt.Sprintf("%s/ticket/%s", models.PluginRoutePrefix, ticketID)
}

func pluginUserName(u models.UserShort) string {
	name := strings.TrimSpace(u.FirstName + " " + u.LastName)
	if name == "" {
		return u.Username
	}
	return name
}

func (s *MattermostService) pluginAttachmentDTO(a *models.Attachment) *models.PluginAttachment {
	if a == nil {
		return nil
	}
	return &models.PluginAttachment{
		ID:       a.ID,
		FileName: a.FileName,
		FileSize: a.FileSize,
		MimeType: a.MimeType,
	}
}

// resolvePluginSettings определяет настройки интеграции Mattermost по контексту
// запроса плагина. Обычный канал ищется по привязке channel_id, а личный диалог
// с ботом (scope.BotUserID) — по боту реалма, с которым переписывается
// пользователь: такие каналы привязки не имеют. Для диалога дополнительно
// проверяется состав участников, т.к. BotUserID приходит от клиента.
// Положительный результат кэшируется на минуту, чтобы шапка канала не била в
// БД и Mattermost API при каждом запросе.
func (s *MattermostService) resolvePluginSettings(ctx context.Context, scope models.PluginScope) (*models.RealmMattermost, error) {
	cacheKey := pluginScopeCacheKey(scope)
	if settings, ok := s.pluginCache.getSettings(cacheKey); ok {
		return settings, nil
	}
	settings, err := s.resolvePluginSettingsUncached(ctx, scope)
	if err != nil {
		return nil, err
	}
	s.pluginCache.setSettings(cacheKey, settings)
	return settings, nil
}

func (s *MattermostService) resolvePluginSettingsUncached(ctx context.Context, scope models.PluginScope) (*models.RealmMattermost, error) {
	if scope.ChannelID != "" {
		if settings, err := s.repo.GetByChannelID(ctx, scope.ChannelID); err == nil {
			if !settings.IsActive {
				return nil, models.ErrChannelNotBound
			}
			return settings, nil
		}
	}
	if scope.BotUserID != "" {
		settings, err := s.repo.GetByBotUserID(ctx, scope.BotUserID)
		if err != nil {
			return nil, models.ErrChannelNotBound
		}
		if !settings.IsActive {
			return nil, models.ErrChannelNotBound
		}
		if err := s.verifyDMScope(settings, scope); err != nil {
			return nil, err
		}
		return settings, nil
	}
	return nil, models.ErrChannelNotBound
}

// verifyDMScope подтверждает, что канал из scope — именно личный диалог бота
// реалма с заявителем: в нём состоят ровно эти двое. Проверка защищает от
// подстановки чужого botUserId или userId в запрос плагина.
func (s *MattermostService) verifyDMScope(settings *models.RealmMattermost, scope models.PluginScope) error {
	if s.most == nil || s.most.Client == nil {
		return models.ErrChannelNotBound
	}
	members, err := s.most.Client.GetChannelMemberIDs(settings.BotToken, scope.ChannelID, settings.BotUserID, scope.MmUserID)
	if err != nil {
		logger.Warn("failed to verify plugin dm scope", logger.ErrAttr(err))
		return models.ErrChannelNotBound
	}
	if len(members) != 2 {
		return models.ErrChannelNotBound
	}
	return nil
}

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

// PluginContext возвращает контекст канала плагина: реалм (по привязке канала
// либо по боту личного диалога), справочники и пользователя (с автосозданием
// при первом обращении). Канал, не привязанный ни к одному реалму (или с
// неактивной привязкой), — не ошибка: возвращается ответ с Bound=false, чтобы
// webapp просто скрыл иконку.
func (s *MattermostService) PluginContext(ctx context.Context, scope models.PluginScope) (*models.PluginContextResult, error) {
	settings, err := s.resolvePluginSettings(ctx, scope)
	if err != nil {
		return &models.PluginContextResult{Bound: false}, nil
	}

	realmName, categories, sites, groups, err := s.pluginRealmData(ctx, settings.RealmID)
	if err != nil {
		return nil, err
	}

	user, err := s.resolveOrCreateUser(ctx, settings.RealmID, scope.MmUserID, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve user: %w", err)
	}

	// Роли и списки — зеркало веб-формы создания: isManager (начальник области
	// ИЛИ управляет группой) открывает «Расширенные настройки», наличие групп
	// членства — секцию исполнителя «Заказчик». Ошибки загрузки не роняют
	// контекст: пользователь просто увидит базовую форму (права всё равно
	// финально проверяет TicketService.Create). Исполнитель (участник групп)
	// теперь может выбрать исполнителя, приоритет и срок — как в веб-форме.
	supervisor := s.isRealmSupervisor(ctx, user.ID, settings.RealmID)
	isManager := supervisor
	memberGroups, err := s.groups.GetMemberGroups(ctx, user.ID, &settings.RealmID)
	if err != nil {
		logger.Warn("plugin context: failed to get member groups",
			logger.StringAttr("user_id", user.ID.String()),
			logger.StringAttr("realm_id", settings.RealmID.String()),
			logger.ErrAttr(err))
		memberGroups = nil
	}
	managedGroups, err := s.groups.GetManagedGroups(ctx, user.ID, &settings.RealmID)
	if err != nil {
		logger.Warn("plugin context: failed to get managed groups",
			logger.StringAttr("user_id", user.ID.String()),
			logger.StringAttr("realm_id", settings.RealmID.String()),
			logger.ErrAttr(err))
		managedGroups = nil
	}
	if len(managedGroups) > 0 {
		isManager = true
	}

	// Список категорий в контексте кэшируется на реалм целиком (вместе со
	// скрытыми). Безгрупповому заказчику сужаем его здесь: скрытые категории и
	// категории скрытых разделов ему не показываем.
	if !isManager && len(memberGroups) == 0 {
		categories = catalog.FilterVisibleCategories(categories)
	}

	executors := s.pluginMembers(ctx, settings.RealmID, models.MembershipExecutors)
	customers := s.pluginMembers(ctx, settings.RealmID, models.MembershipAll)

	var calData *models.CalendarData
	if s.calendar != nil {
		var err error
		calData, err = s.calendar.Data(ctx, nil)
		if err != nil {
			logger.Warn("plugin context: failed to get production calendar",
				logger.StringAttr("realm_id", settings.RealmID.String()),
				logger.ErrAttr(err))
			calData = nil
		}
	}

	return &models.PluginContextResult{
		Bound:          true,
		RealmID:        settings.RealmID,
		RealmName:      realmName,
		User:           models.PluginUser{ID: user.ID, Username: user.Username, SiteID: user.SiteID},
		Categories:     categories,
		Sites:          sites,
		IsManager:      isManager,
		IsRealmAdmin:   supervisor,
		MemberGroupIds: memberGroups,
		Groups:         groups,
		Executors:      executors,
		Customers:      customers,
		Calendar:       calData,
	}, nil
}

// PluginDM возвращает личный диалог Mattermost-пользователя с ботом реалма.
// Нужен иконке в App Bar: её модалка открывается из любого канала, а работает с
// DM-каналом бота, id которого клиент не знает (в отличие от id пользователя).
//
// Реалм определяется по боту, а не по пользователю: у свежего сотрудника
// системной учётки ещё нет, и она появится только при следующем обращении к
// /plugin/context (там её создаёт resolveOrCreateUser). DM-канал создаётся
// идемпотентно (CreateDirectChannel возвращает существующий).
func (s *MattermostService) PluginDM(ctx context.Context, mmUserID string) (*models.PluginDMResult, error) {
	if mmUserID == "" {
		return nil, models.ErrInvalidInput
	}
	if s.most == nil || s.most.Client == nil {
		return nil, models.ErrChannelNotBound
	}

	settings, err := s.resolveDMIntegration(ctx, mmUserID)
	if err != nil {
		return nil, err
	}

	channelID, err := s.most.Client.GetDMChannel(settings.BotToken, settings.BotUserID, mmUserID)
	if err != nil {
		return nil, fmt.Errorf("failed to get dm channel: %w", err)
	}

	return &models.PluginDMResult{ChannelID: channelID, BotUserID: settings.BotUserID}, nil
}

// resolveDMIntegration выбирает интеграцию, к боту которой относится диалог.
// Сначала — реалм известного пользователя (мультиреалм). Затем — единственная
// активная интеграция: у свежего пользователя системной учётки нет, и реалм
// берётся по боту. Несколько активных интеграций при неизвестном пользователе
// неоднозначны — считаем канал непривязанным.
func (s *MattermostService) resolveDMIntegration(ctx context.Context, mmUserID string) (*models.RealmMattermost, error) {
	if user, err := s.users.GetByMattermostID(ctx, mmUserID); err == nil {
		if settings, err := s.repo.GetByUserID(ctx, user.ID); err == nil && settings.IsActive {
			return settings, nil
		}
	}

	active, err := s.repo.GetActive(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get active integrations: %w", err)
	}
	if len(active) != 1 {
		return nil, models.ErrChannelNotBound
	}
	return active[0], nil
}

// pluginMembers возвращает пользователей реалма по членству для селектов формы
// плагина (исполнители/заказчики). Ошибка не роняет контекст — список пуст.
func (s *MattermostService) pluginMembers(ctx context.Context, realmID uuid.UUID, membership models.MembershipFilter) []models.PluginMemberShort {
	users, err := s.users.GetByMembership(ctx, realmID, membership)
	if err != nil {
		logger.Warn("plugin context: failed to get members",
			logger.StringAttr("realm_id", realmID.String()),
			logger.StringAttr("membership", string(membership)),
			logger.ErrAttr(err))
		return nil
	}
	list := make([]models.PluginMemberShort, 0, len(users))
	for _, u := range users {
		if u == nil {
			continue
		}
		var mmID string
		if u.MattermostID != nil {
			mmID = *u.MattermostID
		}
		list = append(list, models.PluginMemberShort{
			ID:             u.ID,
			Username:       u.Username,
			FirstName:      u.FirstName,
			LastName:       u.LastName,
			Email:          u.Email,
			InternalNumber: u.InternalNumber,
			MattermostID:   mmID,
		})
	}
	return list
}

// pluginRealmData отдаёт название реалма и его общие справочники (категории,
// площадки, группы). Они одинаковы для всех пользователей реалма, поэтому
// кэшируются, чтобы всплеск /plugin/context не перечитывал их из БД на каждый запрос.
func (s *MattermostService) pluginRealmData(ctx context.Context, realmID uuid.UUID) (string, []*models.Category, []*models.Site, []models.GroupShort, error) {
	if ent, ok := s.pluginCache.getRealm(realmID); ok {
		return ent.realmName, ent.categories, ent.sites, ent.groups, nil
	}

	realm, err := s.realms.GetByID(ctx, &models.GetRealmByIdDTO{ID: realmID})
	if err != nil {
		return "", nil, nil, nil, fmt.Errorf("failed to get realm: %w", err)
	}

	categories, err := s.categories.Get(ctx, &models.GetCategoriesDTO{RealmID: realmID, IncludeHidden: true})
	if err != nil {
		return "", nil, nil, nil, fmt.Errorf("failed to get categories: %w", err)
	}

	sites, err := s.sites.Get(ctx, &models.GetSitesDTO{})
	if err != nil {
		return "", nil, nil, nil, fmt.Errorf("failed to get sites: %w", err)
	}

	groups, err := s.groups.Get(ctx, &models.GetGroupsDTO{RealmID: &realmID})
	if err != nil {
		return "", nil, nil, nil, fmt.Errorf("failed to get groups: %w", err)
	}
	groupShorts := make([]models.GroupShort, 0, len(groups))
	for _, g := range groups {
		if g == nil {
			continue
		}
		groupShorts = append(groupShorts, models.GroupShort{ID: g.ID, Name: g.Name, DefaultAssigneeID: g.DefaultAssigneeID})
	}

	s.pluginCache.setRealm(realmID, realm.Name, categories, sites, groupShorts)
	return realm.Name, categories, sites, groupShorts, nil
}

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

const (
	// pluginTicketPageSize — размер страницы архива по умолчанию.
	pluginTicketPageSize = 10
	// pluginTicketPageMax — верхняя граница limit из запроса.
	pluginTicketPageMax = 50
)

// pluginPageLimit клампит размер страницы: 0/отрицательное — дефолт, больше
// максимума — максимум.
func pluginPageLimit(limit int) int {
	if limit <= 0 {
		return pluginTicketPageSize
	}
	if limit > pluginTicketPageMax {
		return pluginTicketPageMax
	}
	return limit
}
