package mattermost

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/pkg/logger"
	"github.com/Alexander272/IssueTrack/backend/pkg/mattermost"
	"github.com/goccy/go-json"
	"github.com/google/uuid"
	"github.com/mattermost/mattermost/server/public/model"
)

// HandleDialogOpen открывает диалог создания заявки для пользователя,
// нажавшего кнопку «Создать заявку». Подгружает категории/площадки realm
// и формирует поля диалога; в State передаёт канал и id кнопочного поста,
// чтобы после создания оповестить пользователя и удалить кнопку.
func (s *MattermostService) HandleDialogOpen(ctx context.Context, input *models.DialogOpenDTO) error {
	if input.TriggerID == "" {
		return fmt.Errorf("missing trigger_id")
	}
	if s.baseURL == "" {
		return fmt.Errorf("failed to open dialog: http.base_url is not configured")
	}

	realmID, err := uuid.Parse(input.Context["realm_id"])
	if err != nil {
		return fmt.Errorf("invalid realm_id: %w", err)
	}

	settings, err := s.repo.GetByRealm(ctx, realmID)
	if err != nil {
		return fmt.Errorf("failed to get mattermost settings: %w", err)
	}

	categories, err := s.categories.Get(ctx, &models.GetCategoriesDTO{
		RealmID:       realmID,
		IncludeHidden: s.canSeeHiddenCategories(ctx, input.UserID, realmID),
	})
	if err != nil {
		logger.Warn("failed to load categories for dialog", logger.ErrAttr(err))
	}

	sites, err := s.sites.Get(ctx, &models.GetSitesDTO{})
	if err != nil {
		logger.Warn("failed to load sites for dialog", logger.ErrAttr(err))
	}

	// Порядок полей повторяет форму создания заявки (веб TaskCreateForm и
	// плагин CreateTab): сначала «что и где» (категория, площадка), затем
	// «описание», и в конце заказчик. Пользователи не путаются при переходе
	// между диалогом бота и формой.
	elements := make([]mattermost.DialogElement, 0, 5)

	if len(categories) > 0 {
		opts := make([]*model.PostActionOptions, 0, len(categories))
		for _, c := range categories {
			// У диалогов Mattermost нет группировки опций, поэтому подпись
			// остаётся именем категории: без префикса раздела (в форме веба
			// категории сгруппированы по разделам, здесь — плоский список).
			opts = append(opts, &model.PostActionOptions{Text: c.Name, Value: c.ID.String()})
		}
		elements = append(elements, mattermost.DialogElement{
			DisplayName: "Категория", Name: "categoryId", Type: "select", Options: opts,
		})
	}

	if len(sites) > 0 {
		opts := make([]*model.PostActionOptions, 0, len(sites))
		for _, st := range sites {
			opts = append(opts, &model.PostActionOptions{Text: st.Name, Value: st.ID.String()})
		}
		elements = append(elements, mattermost.DialogElement{
			DisplayName: "Площадка", Name: "siteId", Type: "select", Options: opts,
		})
	}

	elements = append(elements,
		mattermost.DialogElement{DisplayName: "Заголовок", Name: "title", Type: "text", MaxLength: 150},
		mattermost.DialogElement{DisplayName: "Описание", Name: "description", Type: "textarea", MaxLength: 3000},
	)

	if ownerEl := s.ownerSelectElement(ctx, realmID, input.UserID); ownerEl != nil {
		elements = append(elements, *ownerEl)
	}

	// Приоритет и исполнитель — менеджерам (начальнику области и управляющим
	// группами) и исполнителям (участникам групп): зеркало веб-формы создания
	// (TaskCreateForm — секция «Расширенные настройки» у менеджера,
	// «Настройки заявки» у исполнителя). У чистого заявителя без групп полей
	// нет — заявка создаётся на него с дефолтами категории.
	isManager, isExecutor, err := s.dialogManagerState(ctx, realmID, input.UserID)
	if err != nil {
		return fmt.Errorf("failed resolve dialog user: %w", err)
	}
	if isManager || isExecutor {
		if priorityEl := s.dialogPriorityElement(); priorityEl != nil {
			elements = append(elements, *priorityEl)
		}
	}
	if isManager || isExecutor {
		if assigneeEl := s.dialogAssigneeElement(ctx, realmID); assigneeEl != nil {
			elements = append(elements, *assigneeEl)
		}
	}

	if err := s.most.Dialog.Open(settings.BotToken, mattermost.OpenRequest{
		TriggerID:   input.TriggerID,
		RealmID:     realmID.String(),
		Title:       "Новая заявка",
		SubmitLabel: "Создать",
		Elements:    elements,
		State:       fmt.Sprintf(`{"channelId":"%s","buttonPostId":"%s"}`, input.ChannelID, input.ButtonPostID),
	}); err != nil {
		return fmt.Errorf("failed to open dialog: %w", err)
	}
	return nil
}

// HandleDialogSubmission обрабатывает отправку диалога: создание заявки либо
// возврат заявки в работу (callback_id «reopen:<ticket_id>»). При создании
// резолвит пользователя Mattermost в систему, прикрепляет загруженные файлы и
// удаляет исходный кнопочный пост. Отмена диалога ничего не делает.
func (s *MattermostService) HandleDialogSubmission(ctx context.Context, submission *model.SubmitDialogRequest) error {
	if submission.Cancelled {
		return nil
	}

	// Не наш диалог создания заявки — callback_id несёт действие над заявкой.
	if action, ticketID, ok := parseTicketActionCallback(submission.CallbackId); ok {
		switch action {
		case actionReopen:
			return s.handleReopenSubmission(ctx, submission, ticketID)
		case actionModifier:
			return s.handleModifierSubmission(ctx, submission, ticketID)
		default:
			return s.handleCancelSubmission(ctx, submission, action, ticketID)
		}
	}

	realmID, err := uuid.Parse(submission.CallbackId)
	if err != nil {
		return fmt.Errorf("invalid callback_id: %w", err)
	}

	var (
		creator *models.UserData
		siteID  *uuid.UUID
		ownerID *uuid.UUID
	)
	if rawSite, ok := submission.Submission["siteId"].(string); ok && rawSite != "" {
		if id, err := uuid.Parse(rawSite); err == nil {
			siteID = &id
		}
	}

	creator, err = s.resolveOrCreateUser(ctx, realmID, submission.UserId, siteID)
	if err != nil {
		return fmt.Errorf("failed to resolve user: %w", err)
	}

	// ownerId приходит из диалога, поэтому значение можно подделать запросом: проверяем
	// и право выбирать заказчика (как в HandleDialogOpen), и членство в realm.
	ownerID = s.dialogOwnerID(ctx, realmID, creator.ID, submission.Submission["ownerId"])

	title, _ := submission.Submission["title"].(string)
	dto := &models.TicketDTO{
		Title:     title,
		Status:    models.StatusOpen,
		RealmID:   &realmID,
		CreatorID: creator.ID,
		Actor:     &models.Actor{ID: creator.ID, Name: creator.Username},
	}

	if ownerID != nil {
		dto.OwnerID = ownerID
	}

	if desc, ok := submission.Submission["description"].(string); ok && desc != "" {
		dto.Description = desc
	}
	if catID, ok := submission.Submission["categoryId"].(string); ok && catID != "" {
		id, err := uuid.Parse(catID)
		if err == nil {
			dto.CategoryID = id

			cat, err := s.categories.GetByID(ctx, &models.GetCategoryByIdDTO{ID: id, RealmID: realmID})
			if err == nil {
				groupID := cat.GroupID
				dto.GroupID = &groupID
				if cat.Priority != "" {
					dto.Priority = cat.Priority
				}
			}
		}
	}

	// Приоритет и исполнитель приходят из диалога только у менеджера/исполнителя;
	// проверка прав/валидности выполняется в TicketService.Create (при отсутствии
	// coarse-прав — через applyExecutorCreateRestrictions/validateRealmExecutor).
	if rawPriority, ok := submission.Submission["priority"].(string); ok && rawPriority != "" {
		dto.Priority = models.Priority(rawPriority)
	}
	if rawAssignee, ok := submission.Submission["assigneeId"].(string); ok && rawAssignee != "" {
		if id, err := uuid.Parse(rawAssignee); err == nil {
			dto.AssigneeID = &id
		}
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

	err = s.tickets.Create(ctx, dto)
	if err != nil {
		return fmt.Errorf("failed to create ticket: %w", err)
	}

	logger.Info("ticket created from mattermost",
		logger.StringAttr("ticket_id", dto.ID.String()),
		logger.StringAttr("mm_user", submission.UserId),
	)

	s.recentTickets.Store(submission.UserId+":"+submission.ChannelId, &recentTicket{
		id:        *dto.ID,
		createdAt: time.Now(),
	})

	settings, err := s.repo.GetByRealm(ctx, realmID)
	if err == nil {
		s.sendTicketCreatedDM(settings, submission.UserId, dto, creator)
		s.deleteButtonPost(settings, submission)
		s.processPendingFiles(ctx, settings.BotToken, submission, dto)
	}

	return nil
}

// dialogState — то, что бот кладёт в State диалога: смещение среза списка и id
// сообщения, из которого диалог открыт.
type dialogState struct {
	From   int    `json:"from"`
	PostID string `json:"post_id"`
}

func parseDialogState(raw string) dialogState {
	var state dialogState
	if raw == "" {
		return state
	}
	if err := json.Unmarshal([]byte(raw), &state); err != nil {
		logger.Warn("invalid dialog state", logger.StringAttr("state", raw), logger.ErrAttr(err))
		return dialogState{}
	}
	return state
}

// parseTicketActionCallback разбирает callback_id диалогов над заявкой:
// «ticket_cancel:<id>», «ticket_confirm:<id>», «ticket_reopen:<id>»,
// «ticket_modifier:<id>».
func parseTicketActionCallback(callbackID string) (string, uuid.UUID, bool) {
	action, raw, ok := strings.Cut(callbackID, ":")
	if !ok {
		return "", uuid.Nil, false
	}
	switch action {
	case actionCancel, actionConfirm, actionReopen, actionModifier:
	default:
		return "", uuid.Nil, false
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return "", uuid.Nil, false
	}
	return action, id, true
}
