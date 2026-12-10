package mattermost

import (
	"context"
	"fmt"
	"strconv"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/pkg/logger"
	"github.com/Alexander272/IssueTrack/backend/pkg/mattermost"
	"github.com/google/uuid"
	"github.com/mattermost/mattermost/server/public/model"
)

// HandleInteractiveAction обрабатывает нажатия интерактивных кнопок Mattermost:
// показывает список «Мои заявки» и меняет статус заявки по кнопке карточки.
// Возвращает ответ на нажатие (или nil, если ответ не нужен).
func (s *MattermostService) HandleInteractiveAction(ctx context.Context, input *models.InteractiveActionDTO) (*ActionResult, error) {
	if s.baseURL == "" {
		return nil, fmt.Errorf("failed to handle action: http.base_url is not configured")
	}

	action := input.Context["action"]

	switch action {
	case "my_tickets":
		// Кнопка «Мои заявки»: отвечаем тем же списком карточек, что и команда
		// «мои», но отдельным сообщением в диалоге — ответ action'а вида
		// {"update": post} заменил бы собой пост с кнопками, и меню пропало бы.
		if err := s.sendMyTickets(ctx, input); err != nil {
			return nil, err
		}
		return nil, nil

	case actionCancel, actionConfirm, actionReopen:
		return s.handleTicketStatusAction(ctx, action, input)

	case actionModifier:
		return s.handleModifierAction(ctx, input)

	default:
		return nil, nil
	}
}

// handleTicketStatusAction отвечает на кнопку действия в карточке заявки из
// списка «Мои заявки». Все три действия необратимы (cancelled и closed —
// терминальные статусы), поэтому бот не меняет статус сразу: сначала открывает
// диалог, а переход делает уже обработчик сабмита — handleCancelSubmission или
// handleReopenSubmission. Правила перехода применяет TicketService.Update, здесь
// только оркестрация: резолв реалма и открытие диалога.
func (s *MattermostService) handleTicketStatusAction(ctx context.Context, action string, input *models.InteractiveActionDTO) (*ActionResult, error) {
	ticketID, err := uuid.Parse(input.Context["ticket_id"])
	if err != nil {
		return nil, fmt.Errorf("invalid ticket_id: %w", err)
	}
	from, _ := strconv.Atoi(input.Context["from"])

	realmID, err := s.tickets.GetRealmIDByTicketID(ctx, ticketID)
	if err != nil {
		logger.Warn("mattermost action: failed to resolve ticket realm", logger.ErrAttr(err))
		return &ActionResult{Ephemeral: "Заявка не найдена"}, nil
	}
	settings, err := s.repo.GetByRealm(ctx, realmID)
	if err != nil || settings == nil {
		return nil, fmt.Errorf("failed to find realm settings: %w", err)
	}

	p := &models.TicketDialogDTO{
		Settings: settings,
		TicketID: ticketID,
		RealmID:  realmID,
		From:     from,
		Input:    input,
	}

	if action == actionReopen {
		return s.openReopenDialog(ctx, p)
	}
	return s.openCancelDialog(ctx, p, action)
}

// handleModifierAction отвечает на кнопку «Подкатегория» в карточке заявки.
// В отличие от действий владельца, смена подкатегории не необратима, но и не
// делается сразу: пользователь должен увидеть список активных подкатегорий и
// явно выбрать одну (или снять ранее выбранную) в нативном диалоге Mattermost.
//
// Право и категорию берём из ticketDetail — он прогоняет атрибутную модель
// доступа и заполняет CanPickModifier из того же AccessFlags, что и веб. Клиент
// не может подсунуть свою категорию или роль через контекст кнопки.
func (s *MattermostService) handleModifierAction(ctx context.Context, input *models.InteractiveActionDTO) (*ActionResult, error) {
	ticketID, err := uuid.Parse(input.Context["ticket_id"])
	if err != nil {
		return nil, fmt.Errorf("invalid ticket_id: %w", err)
	}
	from, _ := strconv.Atoi(input.Context["from"])

	realmID, err := s.tickets.GetRealmIDByTicketID(ctx, ticketID)
	if err != nil {
		logger.Warn("mattermost action: failed to resolve ticket realm", logger.ErrAttr(err))
		return &ActionResult{Ephemeral: "Заявка не найдена"}, nil
	}
	settings, err := s.repo.GetByRealm(ctx, realmID)
	if err != nil || settings == nil {
		return nil, fmt.Errorf("failed to find realm settings: %w", err)
	}

	detail, err := s.ticketDetail(ctx, settings, input.UserID, ticketID)
	if err != nil {
		logger.Info("mattermost modifier action rejected",
			logger.StringAttr("ticket_id", ticketID.String()),
			logger.ErrAttr(err),
		)
		return &ActionResult{Ephemeral: "Не удалось открыть выбор подкатегории"}, nil
	}
	if !detail.CanPickModifier || detail.Category == nil {
		return &ActionResult{Ephemeral: "Подкатегорию можно выбирать, пока заявка открыта: исполнителю или начальнику области."}, nil
	}

	p := &models.TicketDialogDTO{
		Settings: settings,
		TicketID: ticketID,
		RealmID:  realmID,
		From:     from,
		Input:    input,
	}
	return s.openModifierDialog(ctx, p, detail)
}

// openModifierDialog открывает селект подкатегорий категории заявки. Список
// берётся из CategoryService.GetByID — репозиторий приклеивает подкатегории к
// категории, поэтому отдельная зависимость CategoryModifiers боту не нужна.
// Неактивные подкатегории и подкатегории другой категории отсекаются: сервис
// заявок отклонил бы их на сабмите, пользователю нечего предлагать.
func (s *MattermostService) openModifierDialog(ctx context.Context, p *models.TicketDialogDTO, detail *models.PluginTicketDetail) (*ActionResult, error) {
	if p.Input.TriggerID == "" {
		return &ActionResult{Ephemeral: "Не удалось открыть диалог: Mattermost не передал trigger_id"}, nil
	}
	if s.categories == nil {
		return &ActionResult{Ephemeral: "Не удалось загрузить подкатегории"}, nil
	}

	category, err := s.categories.GetByID(ctx, &models.GetCategoryByIdDTO{ID: detail.Category.ID, RealmID: p.RealmID})
	if err != nil || category == nil {
		logger.Warn("failed to load category modifiers for dialog",
			logger.StringAttr("category_id", detail.Category.ID.String()),
			logger.ErrAttr(err),
		)
		return &ActionResult{Ephemeral: "Не удалось загрузить подкатегории"}, nil
	}

	opts := []*model.PostActionOptions{{Text: "Без подкатегории", Value: modifierNoneValue}}
	for _, m := range category.Modifiers {
		if m == nil || !m.IsActive || m.CategoryID != category.ID {
			continue
		}
		opts = append(opts, &model.PostActionOptions{Text: m.Name, Value: m.ID.String()})
	}
	if len(opts) == 1 {
		return &ActionResult{Ephemeral: "У этой категории нет доступных подкатегорий."}, nil
	}

	intro := "Выберите подкатегорию — срок и приоритет будут подставлены из неё."
	if detail.Number > 0 {
		intro = fmt.Sprintf("Заявка №%d. ", detail.Number) + intro
	}
	err = s.most.Dialog.Open(p.Settings.BotToken, mattermost.OpenRequest{
		TriggerID:    p.Input.TriggerID,
		RealmID:      p.RealmID.String(),
		CallbackID:   modifierCallbackPrefix + p.TicketID.String(),
		Title:        "Подкатегория заявки",
		Introduction: intro,
		SubmitLabel:  "Сохранить",
		Elements: []mattermost.DialogElement{{
			DisplayName: "Подкатегория",
			Name:        "categoryModifierId",
			Type:        "select",
			Options:     opts,
		}},
		State: fmt.Sprintf(`{"from":%d,"post_id":%q}`, p.From, p.Input.PostID),
	})
	if err != nil {
		logger.Warn("failed to open modifier dialog", logger.ErrAttr(err))
		return &ActionResult{Ephemeral: "Не удалось открыть диалог"}, nil
	}
	return nil, nil
}

// openCancelDialog просит подтвердить необратимый переход: отмену заявки или
// подтверждение её решения. Полей в диалоге нет — Mattermost сам показывает
// пару Submit/Cancel, поэтому подтверждение выглядит так же, как модалка в
// веб-плагине. Смещение среза и id сообщения едут в State: ответ диалога не
// умеет обновлять посты, карточку правит сам handleCancelSubmission.
// Сам `action` (отмена/подтверждение) остаётся отдельным аргументом: диалог
// возврата в работу его не использует.
func (s *MattermostService) openCancelDialog(ctx context.Context, p *models.TicketDialogDTO, action string) (*ActionResult, error) {
	if p.Input.TriggerID == "" {
		return &ActionResult{Ephemeral: "Не удалось открыть диалог: Mattermost не передал trigger_id"}, nil
	}

	req := mattermost.OpenRequest{
		TriggerID:   p.Input.TriggerID,
		RealmID:     p.RealmID.String(),
		Title:       "Отменить заявку",
		SubmitLabel: "Отменить заявку",
		State:       fmt.Sprintf(`{"from":%d,"post_id":%q}`, p.From, p.Input.PostID),
	}
	switch action {
	case actionConfirm:
		req.CallbackID = confirmCallbackPrefix + p.TicketID.String()
		req.Title = "Подтвердить решение"
		req.SubmitLabel = "Закрыть заявку"
		req.Introduction = "Подтвердить решение и закрыть заявку? Действие необратимо."
	default:
		req.CallbackID = cancelCallbackPrefix + p.TicketID.String()
		req.Introduction = "Отменить заявку? Действие необратимо."
	}
	if subject := s.ticketSubject(ctx, p.TicketID); subject != "" {
		req.Introduction = subject + ". " + req.Introduction
	}

	if err := s.most.Dialog.Open(p.Settings.BotToken, req); err != nil {
		logger.Warn("failed to open confirmation dialog",
			logger.StringAttr("action", action),
			logger.ErrAttr(err),
		)
		return &ActionResult{Ephemeral: "Не удалось открыть диалог"}, nil
	}
	return nil, nil
}

// ticketSubject — «Заявка №12. Не открывается 1С» для диалогов над заявкой:
// пользователь подтверждает необратимое действие и должен видеть, о какой
// заявке речь, даже если карточка уже уехала из экрана.
func (s *MattermostService) ticketSubject(ctx context.Context, ticketID uuid.UUID) string {
	ticket, err := s.tickets.GetSummary(ctx, ticketID)
	if err != nil || ticket == nil {
		return ""
	}
	switch {
	case ticket.TicketNumber != nil && cardSummary(ticket.Title) != "":
		return fmt.Sprintf("Заявка №%d. %s", *ticket.TicketNumber, cardSummary(ticket.Title))
	case ticket.TicketNumber != nil:
		return fmt.Sprintf("Заявка №%d", *ticket.TicketNumber)
	case cardSummary(ticket.Title) != "":
		return fmt.Sprintf("Заявка «%s»", cardSummary(ticket.Title))
	}
	return ""
}

// actionDoneText — подтверждение выполненного действия для нажавшего.
func actionDoneText(action string) string {
	if action == actionConfirm {
		return "Заявка закрыта."
	}
	return "Заявка отменена."
}
