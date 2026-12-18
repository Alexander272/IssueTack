package notifications

import (
	"context"
	"fmt"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	json "github.com/goccy/go-json"
	"github.com/google/uuid"
)

// TicketCreated оповещает менеджера, ответственного за категорию (менеджера группы) и
// исполнителя о создании тикета, а также авто-подписывает на заявку надзителей реалма и
// менеджера группы (с включёнными уведомлениями), чтобы они получали дальнейшие события
// через подписку. Все участники группы тикета получают уведомление о создании тикета
// (даже если у них не включено событие подписки; создатель исключается ниже).
// Создатель тикета уведомление о собственном действии не получает.
func (s *NotificationService) TicketCreated(ctx context.Context, ticket *models.Ticket, actorID uuid.UUID) error {
	recipients := make(map[uuid.UUID]struct{})

	if ticket.Manager != nil {
		recipients[ticket.Manager.ID] = struct{}{}
	}

	if ticket.Assignee != nil {
		recipients[ticket.Assignee.ID] = struct{}{}
	}

	if ticket.Category != nil {
		responsible, err := s.repo.GetResponsibleByCategory(ctx, ticket.Category.ID)
		if err != nil {
			return fmt.Errorf("failed to get responsible by category: %w", err)
		}
		for _, id := range responsible {
			recipients[id] = struct{}{}
		}
	}

	// Авто-подписка на заявку: начальник области и менеджер группы с включёнными уведомлениями.
	auto, err := s.autoSubscribeOnCreate(ctx, ticket)
	if err != nil {
		return err
	}
	for _, id := range auto {
		recipients[id] = struct{}{}
	}

	// Пользователи, подписавшиеся на новые задачи в категории тикета (добровольная подписка).
	if ticket.Category != nil {
		subscribers, err := s.repo.GetCategoryEventSubscribers(ctx, ticket.Category.ID, models.EventFieldName(models.EventNewTask))
		if err != nil {
			return fmt.Errorf("failed to get new-task subscribers by category: %w", err)
		}
		for _, id := range subscribers {
			recipients[id] = struct{}{}
		}
	}

	// Участники группы тикета, подписавшиеся на новые задачи этой группы.
	if ticket.Group != nil {
		groupSubscribers, err := s.repo.GetGroupEventSubscribers(ctx, ticket.Group.ID, models.EventFieldName(models.EventNewTask))
		if err != nil {
			return fmt.Errorf("failed to get new-task group subscribers: %w", err)
		}
		for _, id := range groupSubscribers {
			recipients[id] = struct{}{}
		}

		// Все участники группы получают уведомление о создании тикета, даже
		// если у них не включено событие подписки (без исполнителя у заявки
		// с группой участники не видят её иначе).
		groupMembers, err := s.repo.GetGroupMembersByGroupID(ctx, ticket.Group.ID)
		if err != nil {
			return fmt.Errorf("failed to get group members: %w", err)
		}
		for _, id := range groupMembers {
			recipients[id] = struct{}{}
		}
	}

	// Владелец (заказчик) и наблюдатели («Уведомлять»), если указаны при создании,
	// получают уведомление о новой заявке.
	addOwnerAndNotifiers(recipients, ticket, &actorID)

	// Создатель тикета не уведомляется о собственном действии.
	delete(recipients, actorID)

	if len(recipients) == 0 {
		return nil
	}

	data, err := json.Marshal(map[string]any{
		"ticket_id": ticket.ID.String(),
		"title":     ticket.Title,
	})
	if err != nil {
		return fmt.Errorf("failed to marshal notification data: %w", err)
	}

	dto := &models.CreateNotificationDTO{
		Type:  string(models.NotificationTicketCreated),
		Title: "Новая задача",
		Body:  ticket.Title,
		Data:  data,
	}
	delivered := s.deliver(ctx, ticket, recipientsToSlice(recipients), dto)
	s.persistForUsers(ctx, delivered, dto)

	return nil
}

// TicketUpdated оповещает менеджера и новых исполнителей об обновлении тикета.
func (s *NotificationService) TicketUpdated(ctx context.Context, ticket *models.Ticket, actorID uuid.UUID, changes []*models.FieldChange) error {
	recipients := make(map[uuid.UUID]struct{})

	if ticket.Manager != nil {
		recipients[ticket.Manager.ID] = struct{}{}
	}

	// Подписанные на заявку, у которых включено событие «Изменение статуса» для категории.
	statusSubs, err := s.subscribersByEvent(ctx, ticket, models.EventStatus)
	if err != nil {
		return err
	}
	for _, id := range statusSubs {
		recipients[id] = struct{}{}
	}

	for _, change := range changes {
		switch change.Tag {
		case models.ActionAssigned:
			newAssigneeID, err := uuid.Parse(change.NewVal)
			if err != nil {
				continue
			}
			if newAssigneeID == actorID {
				responsible, err := s.repo.GetResponsibleByCategory(ctx, ticket.Category.ID)
				if err != nil {
					return fmt.Errorf("failed to get responsible by category: %w", err)
				}
				for _, id := range responsible {
					recipients[id] = struct{}{}
				}
			} else {
				recipients[newAssigneeID] = struct{}{}
			}

		case models.ActionAssignChanged:
			// Уведомляем нового исполнителя о назначении.
			if change.NewVal != "" && change.NewVal != "none" {
				newAssigneeID, err := uuid.Parse(change.NewVal)
				if err == nil {
					recipients[newAssigneeID] = struct{}{}
				}
			}
			// Уведомляем прежнего исполнителя, что заявку переназначили/взял другой.
			if change.OldVal != "" && change.OldVal != "none" {
				oldAssigneeID, err := uuid.Parse(change.OldVal)
				if err == nil {
					recipients[oldAssigneeID] = struct{}{}
				}
			}
		}
	}

	// При смене статуса (в т.ч. отмена/возврат в работу) исполнитель уведомляется всегда,
	// кроме случая, когда исполнитель — сам автор изменения.
	if hasStatusChange(changes) && ticket.Assignee != nil && ticket.Assignee.ID != actorID {
		recipients[ticket.Assignee.ID] = struct{}{}
	}

	// При смене статуса заказчик (owner) и наблюдатели («Уведомлять») получают
	// уведомление об изменении заявки. Автор изменения исключается ниже.
	if hasStatusChange(changes) {
		addOwnerAndNotifiers(recipients, ticket, &actorID)
	}

	// Если изменён статус задачи — уведомляем подписчиков категории на событие «Изменение статуса».
	if ticket.Category != nil && hasStatusChange(changes) {
		statusSubscribers, err := s.repo.GetCategoryEventSubscribers(ctx, ticket.Category.ID, models.EventFieldName(models.EventStatus))
		if err != nil {
			return fmt.Errorf("failed to get status-change subscribers by category: %w", err)
		}
		for _, id := range statusSubscribers {
			recipients[id] = struct{}{}
		}
	}

	// Автор изменения не уведомляется о собственном действии.
	delete(recipients, actorID)

	if len(recipients) == 0 {
		return nil
	}

	changesData, err := json.Marshal(changes)
	if err != nil {
		return fmt.Errorf("failed to marshal changes: %w", err)
	}
	data, err := json.Marshal(map[string]any{
		"ticket_id": ticket.ID.String(),
		"title":     ticket.Title,
		"changes":   string(changesData),
	})
	if err != nil {
		return fmt.Errorf("failed to marshal notification data: %w", err)
	}

	dto := &models.CreateNotificationDTO{
		Type:  string(models.NotificationTicketUpdated),
		Title: "Задача обновлена",
		Body:  ticket.Title,
		Data:  data,
	}
	delivered := s.deliver(ctx, ticket, recipientsToSlice(recipients), dto)
	s.persistForUsers(ctx, delivered, dto)

	return nil
}

// TicketDeleted оповещает менеджера, ответственного за категорию и подписанных об удалении тикета.
func (s *NotificationService) TicketDeleted(ctx context.Context, ticket *models.Ticket) error {
	recipients := make(map[uuid.UUID]struct{})

	if ticket.Manager != nil {
		recipients[ticket.Manager.ID] = struct{}{}
	}

	responsible, err := s.repo.GetResponsibleByCategory(ctx, ticket.Category.ID)
	if err != nil {
		return fmt.Errorf("failed to get responsible by category: %w", err)
	}
	for _, id := range responsible {
		recipients[id] = struct{}{}
	}

	subscribers, err := s.subscriptions.GetByTicket(ctx, ticket.ID)
	if err != nil {
		return fmt.Errorf("failed to get ticket subscribers: %w", err)
	}
	for _, id := range subscribers {
		recipients[id] = struct{}{}
	}

	// Заказчик (owner) и наблюдатели («Уведомлять») получают уведомление об удалении заявки.
	addOwnerAndNotifiers(recipients, ticket, nil)

	if len(recipients) == 0 {
		return nil
	}

	data, err := json.Marshal(map[string]any{
		"ticket_id": ticket.ID.String(),
		"title":     ticket.Title,
	})
	if err != nil {
		return fmt.Errorf("failed to marshal notification data: %w", err)
	}

	dto := &models.CreateNotificationDTO{
		Type:  string(models.NotificationTicketDeleted),
		Title: "Задача удалена",
		Body:  ticket.Title,
		Data:  data,
	}
	delivered := s.deliver(ctx, ticket, recipientsToSlice(recipients), dto)
	s.persistForUsers(ctx, delivered, dto)

	return nil
}

// TicketCommented оповещает исполнителя и подписанных о новом комментарии по заявке.
// Самому автору комментария уведомление не отправляется. Внутренний комментарий
// оповещает только команду: заказчик (owner) и наблюдатели («Уведомлять») в него
// не попадают, внешний — оповещает всех участников заявки.
func (s *NotificationService) TicketCommented(ctx context.Context, c *models.NotificationCommentDTO) error {
	if c == nil || c.Ticket == nil {
		return nil
	}
	ticket := c.Ticket
	recipients := make(map[uuid.UUID]struct{})

	if ticket.Assignee != nil && ticket.Assignee.ID != c.ActorID {
		recipients[ticket.Assignee.ID] = struct{}{}
	}

	// Подписанные на заявку, у которых включено событие «Комментарий» для категории тикета.
	commentSubs, err := s.subscribersByEvent(ctx, ticket, models.EventComment)
	if err != nil {
		return err
	}
	for _, id := range commentSubs {
		if id != c.ActorID {
			recipients[id] = struct{}{}
		}
	}

	// Подписчики категории на событие «Комментарий».
	if ticket.Category != nil {
		commentSubscribers, err := s.repo.GetCategoryEventSubscribers(ctx, ticket.Category.ID, models.EventFieldName(models.EventComment))
		if err != nil {
			return fmt.Errorf("failed to get comment subscribers by category: %w", err)
		}
		for _, id := range commentSubscribers {
			recipients[id] = struct{}{}
		}
	}

	// Заказчик (owner) и наблюдатели («Уведомлять») получают уведомление о новом комментарии.
	// Внутренний комментарий — команда только: заказчика и наблюдателей он не обсуждает,
	// поэтому уведомление им не отправляем (исполняющий и подписанные уже в получателях).
	if !c.IsInternal {
		addOwnerAndNotifiers(recipients, ticket, &c.ActorID)
	}

	delete(recipients, c.ActorID)

	if len(recipients) == 0 {
		return nil
	}

	data, err := json.Marshal(map[string]any{
		"ticket_id": ticket.ID.String(),
		"title":     ticket.Title,
		"comment": map[string]string{
			"text":   c.CommentText,
			"author": c.AuthorLabel,
		},
	})
	if err != nil {
		return fmt.Errorf("failed to marshal notification data: %w", err)
	}

	dto := &models.CreateNotificationDTO{
		Type:  string(models.NotificationTicketComment),
		Title: "Новый комментарий",
		Body:  ticket.Title,
		Data:  data,
	}
	delivered := s.deliver(ctx, ticket, recipientsToSlice(recipients), dto)
	s.persistForUsers(ctx, delivered, dto)

	return nil
}

// AttachmentAdded оповещает исполнителя и подписанных о новом вложении по заявке.
// Самому автору вложения уведомление не отправляется.
func (s *NotificationService) AttachmentAdded(ctx context.Context, ticket *models.Ticket, actorID uuid.UUID) error {
	recipients := make(map[uuid.UUID]struct{})

	if ticket.Assignee != nil && ticket.Assignee.ID != actorID {
		recipients[ticket.Assignee.ID] = struct{}{}
	}

	// Подписанные на заявку, у которых включено событие «Комментарий» для категории тикета.
	commentSubs, err := s.subscribersByEvent(ctx, ticket, models.EventComment)
	if err != nil {
		return err
	}
	for _, id := range commentSubs {
		if id != actorID {
			recipients[id] = struct{}{}
		}
	}

	// Заказчик (owner) и наблюдатели («Уведомлять») получают уведомление о новом вложении.
	addOwnerAndNotifiers(recipients, ticket, &actorID)

	delete(recipients, actorID)

	if len(recipients) == 0 {
		return nil
	}

	data, err := json.Marshal(map[string]any{
		"ticket_id": ticket.ID.String(),
		"title":     ticket.Title,
	})
	if err != nil {
		return fmt.Errorf("failed to marshal notification data: %w", err)
	}

	dto := &models.CreateNotificationDTO{
		Type:  string(models.NotificationTicketAttachment),
		Title: "Новое вложение",
		Body:  ticket.Title,
		Data:  data,
	}
	delivered := s.deliver(ctx, ticket, recipientsToSlice(recipients), dto)
	s.persistForUsers(ctx, delivered, dto)

	return nil
}

// hasStatusChange возвращает true, если среди изменений тикета есть смена статуса.
func hasStatusChange(changes []*models.FieldChange) bool {
	for _, ch := range changes {
		if ch.Tag == models.ActionStatusChanged || ch.Tag == models.ActionClosed {
			return true
		}
	}
	return false
}

// addOwnerAndNotifiers добавляет заказчика (owner) и наблюдателей («Уведомлять»)
// в набор получателей, исключая автора действия (если передан). Используется для
// событий, по которым владелец и наблюдатели получают уведомления как заинтересованные
// участники заявки. Если для заявки отключены уведомления заказчика (OwnerMuted),
// владелец в получатели не попадает.
func addOwnerAndNotifiers(recipients map[uuid.UUID]struct{}, ticket *models.Ticket, exclude *uuid.UUID) {
	if ticket == nil {
		return
	}
	if ticket.Owner != nil && !ticket.OwnerMuted {
		if exclude == nil || ticket.Owner.ID != *exclude {
			recipients[ticket.Owner.ID] = struct{}{}
		}
	}
	// Неявные наблюдатели дублей получают те же уведомления, что и явные, но
	// хранятся отдельно и в списке «Уведомлять» формы не показываются.
	for _, observers := range [][]models.UserShort{ticket.Notifiers, ticket.DuplicateNotifiers} {
		for i := range observers {
			id := observers[i].ID
			if exclude != nil && id == *exclude {
				continue
			}
			recipients[id] = struct{}{}
		}
	}
}

func recipientsToSlice(recipients map[uuid.UUID]struct{}) []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(recipients))
	for id := range recipients {
		ids = append(ids, id)
	}
	return ids
}
