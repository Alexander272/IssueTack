package tickets

import (
	"context"
	"fmt"
	"strings"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/pkg/error_bot"
	"github.com/Alexander272/IssueTrack/backend/pkg/logger"
	"github.com/google/uuid"
)

// hasActiveRealmMembership — есть ли у пользователя активное членство в области.
func hasActiveRealmMembership(u *models.UserData, realmID uuid.UUID) bool {
	for _, membership := range u.Realms {
		if membership != nil && membership.RealmID == realmID && membership.IsActive {
			return true
		}
	}
	return false
}

// validateAndPrepareNotifiers проверяет и нормализует список наблюдателей
// («Уведомлять») заявки: поле обрабатывается как полная замена только если оно
// передано в запросе. При создании заявки начальных наблюдателей может задать
// любой пользователь, которому разрешено создание (право на создание уже
// проверено до вызова). При редактировании менять список могут только
// «исполнитель и выше» (участник группы, менеджер группы или начальник области)
// — то есть пользователь, который в области тикета не является «заказчиком»
// (IsCustomer == false). Каждый наблюдатель должен быть активным пользователем
// и активным участником области тикета. Дубликаты и пустые id отбрасываются.
func (s *TicketService) validateAndPrepareNotifiers(ctx context.Context, dto *models.TicketDTO, oldTicket *models.Ticket) error {
	if !dto.HasField("notifierIds") {
		return nil
	}
	if dto.Actor == nil {
		return models.ErrPermissionDenied
	}

	var realmID uuid.UUID
	switch {
	case oldTicket != nil && oldTicket.RealmID != nil:
		realmID = *oldTicket.RealmID
	case dto.RealmID != nil:
		realmID = *dto.RealmID
	default:
		return models.ErrInvalidInput
	}

	checkTicket := oldTicket
	if checkTicket == nil {
		// На создании тикета ещё нет — достаточно знать область для проверки роли
		// «заказчик/не заказчик» (IsCustomer смотрит на группы/членство в реалме).
		checkTicket = &models.Ticket{RealmID: &realmID}
	} else if checkTicket.RealmID == nil {
		t := *checkTicket
		t.RealmID = &realmID
		checkTicket = &t
	}

	customer, err := s.access.IsCustomer(ctx, checkTicket, dto.Actor.ID)
	if err != nil {
		return fmt.Errorf("failed to check notifier edit permission: %w", err)
	}
	// При создании заявки право задать начальных наблюдателей следует из права
	// на создание самой заявки (уже проверено выше); на редактировании список
	// наблюдателей по-прежнему меняют только «исполнитель и выше» (не заказчик).
	if customer && oldTicket != nil {
		return models.ErrPermissionDenied
	}

	if len(dto.NotifierIDs) == 0 {
		dto.NotifierIDs = []uuid.UUID{}
		return nil
	}

	seen := make(map[uuid.UUID]struct{}, len(dto.NotifierIDs))
	uniq := make([]uuid.UUID, 0, len(dto.NotifierIDs))
	for _, id := range dto.NotifierIDs {
		if id == uuid.Nil {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}

		u, err := s.users.GetByID(ctx, id)
		if err != nil || u == nil || !u.IsActive {
			return models.ErrInvalidInput
		}
		if !hasActiveRealmMembership(u, realmID) {
			return models.ErrInvalidInput
		}
		uniq = append(uniq, id)
	}

	dto.NotifierIDs = uniq
	return nil
}

func formatNotifierIDs(ids []uuid.UUID) string {
	if len(ids) == 0 {
		return "none"
	}
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		out = append(out, id.String())
	}
	return strings.Join(out, ",")
}

func notifierIDsChange(old []models.UserShort, newIDs []uuid.UUID) (*models.FieldChange, bool) {
	oldSet := make(map[string]struct{}, len(old))
	for _, u := range old {
		oldSet[u.ID.String()] = struct{}{}
	}
	newSet := make(map[string]struct{}, len(newIDs))
	for _, id := range newIDs {
		newSet[id.String()] = struct{}{}
	}
	if len(oldSet) == len(newSet) {
		same := true
		for id := range oldSet {
			if _, ok := newSet[id]; !ok {
				same = false
				break
			}
		}
		if same {
			return nil, false
		}
	}

	oldIDs := make([]uuid.UUID, 0, len(old))
	for _, u := range old {
		oldIDs = append(oldIDs, u.ID)
	}
	return &models.FieldChange{
		Tag:    models.ActionNotifiersChanged,
		OldVal: formatNotifierIDs(oldIDs),
		NewVal: formatNotifierIDs(newIDs),
	}, true
}

// notifyTicketUpdated — уведомление об изменениях заявки. Вызывается только после
// коммита: получатели не должны узнать об изменении, которое откатилось.
func (s *TicketService) notifyTicketUpdated(ctx context.Context, dto *models.TicketDTO, changes []*models.FieldChange) {
	if len(changes) == 0 {
		return
	}
	updated, err := s.repo.GetByID(ctx, &models.GetTicketByIdDTO{ID: *dto.ID})
	if err != nil {
		s.notifyBestEffort("update", *dto.ID, dto.Title, err)
		return
	}
	if err := s.notifications.TicketUpdated(ctx, updated, dto.Actor.ID, changes); err != nil {
		s.notifyBestEffort("update", *dto.ID, dto.Title, err)
	}
}

// notifyBestEffort отправляет уведомление после фикса тикета. Ошибки
// уведомления не должны превращать уже совершённую операцию в 500 для клиента,
// но обязательно сигнализируются разработчику (error_bot) и в лог.
func (s *TicketService) notifyBestEffort(action string, entityID uuid.UUID, entity string, notifyErr error) {
	if notifyErr == nil {
		return
	}
	errMsg := fmt.Sprintf("failed to send notification (%s): %v", action, notifyErr)
	logger.Error(errMsg,
		logger.StringAttr("entity_id", entityID.String()),
		logger.StringAttr("entity", entity),
	)
	error_bot.Send(nil, errMsg, map[string]string{
		action:      entity,
		"entity_id": entityID.String(),
	})
}
