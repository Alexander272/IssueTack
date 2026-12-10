package tickets

import (
	"context"
	"errors"
	"strings"

	"github.com/Alexander272/IssueTrack/backend/internal/access"
	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
)

// duplicateActionAllowedStatuses — обычные статусы, из которых можно пометить
// заявку дублем. closed/cancelled здесь исключены: дубль закрывается самой
// операцией link. Исключение для уже привязанного (закрытого) дубля делает
// duplicateSourceAllowed — иначе перенаправление было бы недостижимо.
func duplicateActionAllowedStatuses(status models.TicketStatus) bool {
	switch status {
	case models.StatusOpen, models.StatusInProgress, models.StatusPending, models.StatusOnHold, models.StatusResolved:
		return true
	}
	return false
}

// duplicateSourceAllowed пускает в link активные заявки и уже привязанные дубли.
// Произвольная закрытая заявка остаётся запрещённой: её нельзя «оживить» снятием
// связи, а у дубля для этого есть previous_status.
func duplicateSourceAllowed(ticket *models.Ticket) bool {
	if duplicateActionAllowedStatuses(ticket.Status) {
		return true
	}
	return ticket.Status == models.StatusClosed && ticket.DuplicateOf != nil
}

// duplicatePrimaryAllowed — основную можно выбрать в любом статусе, кроме
// отменённой. Решённая и закрытая допустимы; закрытый дубль как основная
// сплющивается в корень цепочки.
func duplicatePrimaryAllowed(ticket *models.Ticket) bool {
	return ticket.Status != models.StatusCancelled
}

// duplicateUserLabel — короткая подпись человека в карточке дубля. Пустой
// (незаполненный) UserShort не должен превращаться в «  » в ответе API.
func duplicateUserLabel(user *models.UserShort) string {
	if user == nil || user.ID == uuid.Nil {
		return ""
	}
	name := models.PersonName(user.LastName, user.FirstName)
	if name == "" {
		name = strings.TrimSpace(user.Username)
	}
	return name
}

// canWorkDuplicate — рабочий доступ к дублю: исполнитель/менеджер/начальник области.
// Автор-заказчик без групп сюда не попадает (IsCustomer), так как решение о дубле
// принимает тот, кто ведёт заявку. Намеренно не используем CheckWorkAccess: он
// запрещает любые рабочие операции на resolved/closed, а resolved-заявку
// разрешено связывать (иначе исполнитель потерял бы эту возможность).
func (s *TicketService) canWorkDuplicate(ctx context.Context, ticket *models.Ticket, userID uuid.UUID) (bool, error) {
	err := s.access.CheckAccessOnTicket(ctx, ticket, userID, string(access.Write))
	if err != nil && !errors.Is(err, models.ErrPermissionDenied) {
		return false, err
	}
	worker := err == nil || (ticket.Assignee != nil && ticket.Assignee.ID == userID)
	if !worker {
		return s.access.CanManage(ctx, userID, ticket)
	}
	customer, err := s.access.IsCustomer(ctx, ticket, userID)
	if err != nil {
		return false, err
	}
	return !customer, nil
}

// canUnlinkDuplicate — та же формула, по которой UnlinkDuplicate принимает решение.
// Используется и при отдаче списка дублей, чтобы кнопка «Отвязать» показывалась
// только там, где сервис действительно разрешит операцию.
func (s *TicketService) canUnlinkDuplicate(ctx context.Context, duplicate, primary *models.Ticket, userID uuid.UUID) (bool, error) {
	worker, err := s.canWorkDuplicate(ctx, duplicate, userID)
	if err != nil {
		return false, err
	}
	if worker {
		return true, nil
	}
	manager, err := s.access.CanManage(ctx, userID, primary)
	if err != nil {
		return false, err
	}
	if manager {
		return true, nil
	}
	return duplicate.Creator.ID == userID, nil
}

// duplicateAccess проверяет доступ к паре «дубль — основная». На основную
// требуется read-доступ: ссылку на чужую заявку пользователь не должен ни
// увидеть, ни получить наблюдателя через неё.
func (s *TicketService) duplicateAccess(ctx context.Context, duplicate, primary *models.Ticket, userID uuid.UUID) error {
	allowed, err := s.canWorkDuplicate(ctx, duplicate, userID)
	if err != nil {
		return err
	}
	if !allowed {
		return models.ErrPermissionDenied
	}
	if primary != nil {
		if !sameRealm(duplicate, primary) {
			return models.ErrInvalidInput
		}
		if err := s.access.CheckAccessOnTicket(ctx, primary, userID, string(access.Read)); err != nil {
			return err
		}
	}
	return nil
}
