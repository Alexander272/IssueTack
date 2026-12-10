package mattermost

import (
	"context"
	"fmt"
	"strings"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/pkg/logger"
	"github.com/Alexander272/IssueTrack/backend/pkg/mattermost"
	"github.com/google/uuid"
	"github.com/mattermost/mattermost/server/public/model"
)

// changeTicketStatus переводит заявку в новый статус от имени пользователя
// Mattermost. Права на переход, терминальные статусы и прочие правила
// проверяет TicketService.Update.
func (s *MattermostService) changeTicketStatus(ctx context.Context, user *models.UserData, realmID, ticketID uuid.UUID, status models.TicketStatus) error {
	dto := &models.TicketDTO{
		ID:      &ticketID,
		Status:  status,
		Actor:   &models.Actor{ID: user.ID, Name: user.Username},
		RealmID: &realmID,
	}
	dto.MarkProvided("status")
	return s.tickets.Update(ctx, dto)
}

// changeTicketModifier меняет подкатегорию через тот же TicketService.Update,
// что использует веб: там проверяется open-статус, роль исполнителя/начальника
// области и разовая подстановка срока/приоритета. DTO собран вручную, поэтому
// поле помечается Provided — иначе сервис не увидит изменение.
func (s *MattermostService) changeTicketModifier(ctx context.Context, user *models.UserData, realmID, ticketID uuid.UUID, modifierID *uuid.UUID) error {
	dto := &models.TicketDTO{
		ID:                 &ticketID,
		CategoryModifierID: modifierID,
		Actor:              &models.Actor{ID: user.ID, Name: user.Username},
		RealmID:            &realmID,
	}
	dto.MarkProvided("categoryModifierId")
	return s.tickets.Update(ctx, dto)
}

// handleModifierSubmission применяет выбор из диалога подкатегории. Выбранное
// значение приходит из клиента, поэтому недоверенный id не разбирается здесь
// «на administered»: валидацию существования, активности и принадлежности
// категории делает TicketService.Update. Отказ показывается в диалоге (хендлер
// вернёт 200 с error), карточку при этом не трогаем.
func (s *MattermostService) handleModifierSubmission(ctx context.Context, submission *model.SubmitDialogRequest, ticketID uuid.UUID) error {
	realmID, err := s.tickets.GetRealmIDByTicketID(ctx, ticketID)
	if err != nil {
		return fmt.Errorf("failed to resolve ticket realm: %w", err)
	}
	user, err := s.resolveOrCreateUser(ctx, realmID, submission.UserId, nil)
	if err != nil {
		return fmt.Errorf("failed to resolve user: %w", err)
	}

	var modifierID *uuid.UUID
	switch raw, _ := submission.Submission["categoryModifierId"].(string); raw {
	case "", modifierNoneValue:
		// Снятие подкатегории — сообщение об этом уходит отдельным постом.
	default:
		id, err := uuid.Parse(raw)
		if err != nil {
			return models.ErrInvalidInput
		}
		modifierID = &id
	}

	if err := s.changeTicketModifier(ctx, user, realmID, ticketID, modifierID); err != nil {
		logger.Info("mattermost modifier submission rejected",
			logger.StringAttr("ticket_id", ticketID.String()),
			logger.ErrAttr(err),
		)
		return err
	}

	settings, err := s.repo.GetByRealm(ctx, realmID)
	if err != nil || settings == nil || settings.BotToken == "" {
		return nil
	}

	// Заявка осталась в активном списке: перерисовываем карточку на месте,
	// чтобы в ней сразу отразились подкатегория и подставленные срок/приоритет.
	state := parseDialogState(submission.State)
	if err := s.applyListEdit(ctx, settings, realmID, user, state, false); err != nil {
		logger.Warn("failed to update list post after modifier change",
			logger.StringAttr("post_id", state.PostID),
			logger.ErrAttr(err),
		)
	}

	msg := "Подкатегория обновлена."
	if modifierID == nil {
		msg = "Подкатегория снята."
	}
	if _, err := s.most.Post.Create(settings.BotToken, mattermost.CreatePostDTO{
		ChannelID: submission.ChannelId,
		Message:   msg,
	}); err != nil {
		logger.Warn("failed to send modifier confirmation", logger.ErrAttr(err))
	}
	return nil
}

// openReopenDialog спрашивает причину возврата заявки в работу. Порядок как в
// плагине: сначала меняем статус, потом пишем комментарий с причиной — на
// «решённой» заявке внешний комментарий запрещён.
func (s *MattermostService) openReopenDialog(ctx context.Context, p *models.TicketDialogDTO) (*ActionResult, error) {
	if p.Input.TriggerID == "" {
		return &ActionResult{Ephemeral: "Не удалось открыть диалог: Mattermost не передал trigger_id"}, nil
	}

	intro := "Укажите причину возврата заявки в работу."
	if subject := s.ticketSubject(ctx, p.TicketID); subject != "" {
		intro = subject + ". " + intro
	}

	err := s.most.Dialog.Open(p.Settings.BotToken, mattermost.OpenRequest{
		TriggerID:    p.Input.TriggerID,
		RealmID:      p.RealmID.String(),
		CallbackID:   reopenCallbackPrefix + p.TicketID.String(),
		Title:        "Вернуть заявку в работу",
		Introduction: intro,
		SubmitLabel:  "Вернуть в работу",
		Elements: []mattermost.DialogElement{{
			DisplayName: "Причина",
			Name:        "reason",
			Type:        "textarea",
			MaxLength:   1000,
			Placeholder: "Например: причина обращения не устранена",
		}},
		// post_id кладём в State: в SubmitDialogRequest его нет, а после
		// возврата в работу карточку в списке надо перерисовать.
		State: fmt.Sprintf(`{"from":%d,"post_id":%q}`, p.From, p.Input.PostID),
	})
	if err != nil {
		logger.Warn("failed to open reopen dialog", logger.ErrAttr(err))
		return &ActionResult{Ephemeral: "Не удалось открыть диалог"}, nil
	}
	return nil, nil
}

// handleReopenSubmission обрабатывает отправку диалога «Вернуть в работу»:
// переводит заявку в работу и сохраняет причину комментарием от владельца.
func (s *MattermostService) handleReopenSubmission(ctx context.Context, submission *model.SubmitDialogRequest, ticketID uuid.UUID) error {
	reason, _ := submission.Submission["reason"].(string)
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return models.ErrReasonRequired
	}

	realmID, err := s.tickets.GetRealmIDByTicketID(ctx, ticketID)
	if err != nil {
		return fmt.Errorf("failed to resolve ticket realm: %w", err)
	}
	user, err := s.resolveOrCreateUser(ctx, realmID, submission.UserId, nil)
	if err != nil {
		return fmt.Errorf("failed to resolve user: %w", err)
	}

	if err := s.changeTicketStatus(ctx, user, realmID, ticketID, models.StatusInProgress); err != nil {
		return fmt.Errorf("failed to reopen ticket: %w", err)
	}

	// Комментарий с причиной — отдельным шагом: если он не прошёл, заявка всё
	// равно уже в работе, и молчаливую потерю причины лучше залогировать.
	if _, err := s.comments.Create(ctx, nil, &models.CreateCommentDTO{
		Text:     "Заявка возвращена в работу: " + reason,
		TicketID: ticketID,
		UserID:   user.ID,
		Realm:    realmID.String(),
	}); err != nil {
		logger.Warn("failed to save reopen reason comment",
			logger.StringAttr("ticket_id", ticketID.String()),
			logger.ErrAttr(err),
		)
	}

	settings, err := s.repo.GetByRealm(ctx, realmID)
	if err != nil || settings == nil || settings.BotToken == "" {
		return nil
	}

	msg := "Заявка возвращена в работу. Причина: " + reason
	if _, err := s.most.Post.Create(settings.BotToken, mattermost.CreatePostDTO{
		ChannelID: submission.ChannelId,
		Message:   msg,
	}); err != nil {
		logger.Warn("failed to send reopen confirmation", logger.ErrAttr(err))
	}

	// Заявка осталась в списке активных: обновляем её карточку на месте —
	// снятые после возврата кнопки с «решённого» статуса больше не нажмут.
	state := parseDialogState(submission.State)
	if err := s.applyListEdit(ctx, settings, realmID, user, state, false); err != nil {
		logger.Warn("failed to update list post after reopen",
			logger.StringAttr("post_id", state.PostID),
			logger.ErrAttr(err),
		)
	}
	return nil
}

// handleCancelSubmission обрабатывает подтверждение необратимого перехода:
// отмены заявки (ticket_cancel) или подтверждения её решения (ticket_confirm).
// Полей в этом диалоге нет, поэтому кроме состояния диалога проверять нечего:
// меняем статус и убираем карточку из списка.
func (s *MattermostService) handleCancelSubmission(ctx context.Context, submission *model.SubmitDialogRequest, action string, ticketID uuid.UUID) error {
	realmID, err := s.tickets.GetRealmIDByTicketID(ctx, ticketID)
	if err != nil {
		return fmt.Errorf("failed to resolve ticket realm: %w", err)
	}
	user, err := s.resolveOrCreateUser(ctx, realmID, submission.UserId, nil)
	if err != nil {
		return fmt.Errorf("failed to resolve user: %w", err)
	}

	// Отказ сервиса тикетов (заявку уже закрыли, сняли права и т.п.) показываем
	// в диалоге: карточку в ленте не трогаем, список обновится при следующем
	// «Мои заявки».
	if err := s.changeTicketStatus(ctx, user, realmID, ticketID, actionTargetStatus(action)); err != nil {
		logger.Info("mattermost ticket action rejected",
			logger.StringAttr("action", action),
			logger.StringAttr("ticket_id", ticketID.String()),
			logger.ErrAttr(err),
		)
		return err
	}

	settings, err := s.repo.GetByRealm(ctx, realmID)
	if err != nil || settings == nil || settings.BotToken == "" {
		return nil
	}

	// Отменённая и закрытая заявка уходят из активного списка: карточка
	// убирается из своего сообщения.
	state := parseDialogState(submission.State)
	if err := s.applyListEdit(ctx, settings, realmID, user, state, true); err != nil {
		logger.Warn("failed to update list post after cancel",
			logger.StringAttr("action", action),
			logger.StringAttr("post_id", state.PostID),
			logger.ErrAttr(err),
		)
	}

	// Ответ диалога не умеет отправлять сообщения нажавшему, поэтому итог
	// подтверждения уходит обычным постом в канал — как при возврате в работу.
	if _, err := s.most.Post.Create(settings.BotToken, mattermost.CreatePostDTO{
		ChannelID: submission.ChannelId,
		Message:   actionDoneText(action),
	}); err != nil {
		logger.Warn("failed to send cancel confirmation",
			logger.StringAttr("action", action),
			logger.ErrAttr(err),
		)
	}
	return nil
}

// applyListEdit приводит сообщение списка «Мои заявки» в соответствие с новым
// составом заявок пользователя. Общий путь для сабмитов диалогов: ответ диалога
// не умеет обновлять посты (SubmitDialogResponse знает только error), поэтому
// карточку правим сами.
//
// removed=true — заявка ушла из активных (отмена, подтверждение решения):
// карточка убирается из своего сообщения, соседи остаются на местах, ничего из
// следующего сообщения не подтягивается; если карточка была единственной,
// сообщение удаляется. removed=false — заявка осталась в списке (возврат в
// работу): срез перерисовывается целиком, карточка получает новый статус.
func (s *MattermostService) applyListEdit(ctx context.Context, settings *models.RealmMattermost, realmID uuid.UUID, user *models.UserData, state dialogState, removed bool) error {
	if state.PostID == "" {
		// Диалог мог быть открыт до того, как бот начал класть post_id в State.
		return nil
	}

	tickets, err := s.myActiveTickets(ctx, realmID, user)
	if err != nil {
		return fmt.Errorf("failed to reload user tickets: %w", err)
	}

	chunk, ok := s.myTicketsChunkAfterEdit(tickets, state.From, removed, user)
	if !ok {
		// Сообщение опустело только когда карточка была в нём единственной,
		// то есть смещение ровно совпало с новым концом списка. Смещение больше
		// конца списка — это битое значение в State, удалять по нему пост нельзя:
		// показываем начало списка.
		if state.From == len(tickets) {
			return s.most.Post.Delete(settings.BotToken, state.PostID)
		}
		chunk, ok = s.myTicketsChunkAt(tickets, 0, user)
		if !ok {
			return nil
		}
	}
	return s.most.Post.UpdateCards(settings.BotToken, state.PostID, chunk.message, chunk.cards)
}
