package tickets

import (
	"context"
	"fmt"

	"github.com/Alexander272/IssueTrack/backend/internal/access"
	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
)

// CheckInternalAssigneeAccess — гейт создания внутреннего комментария на
// замороженной заявке: исполнитель (assignee) тикета, менеджер его группы или
// начальник области (supervisor, в т.ч. глобальный root) в реалме тикета.
// Видимость уже включённых комментариев — CanSeeInternalComments ниже, круг там
// шире (добавлены участники группы).
func (s *TicketAccessService) CheckInternalAssigneeAccess(ctx context.Context, dto *models.AccessCheckDTO) error {
	ticket, err := s.repo.GetByID(ctx, &models.GetTicketByIdDTO{ID: dto.TicketID})
	if err != nil {
		return fmt.Errorf("failed to load ticket: %w", err)
	}

	if ticket.Assignee != nil && ticket.Assignee.ID == dto.UserID {
		return nil
	}

	if ticket.Group != nil {
		managed, err := s.groups.GetManagedGroups(ctx, dto.UserID, nil)
		if err != nil {
			return fmt.Errorf("failed to check managed groups: %w", err)
		}
		for _, gid := range managed {
			if gid == ticket.Group.ID {
				return nil
			}
		}
	}

	supervisor, err := s.IsRealmSupervisor(ctx, dto.UserID, ticketRealm(ticket))
	if err != nil {
		return err
	}
	if supervisor {
		return nil
	}

	return models.ErrPermissionDenied
}

// CanSeeInternalComments сообщает, видны ли пользователю внутренние комментарии
// тикета (и их вложения): исполнитель, менеджер или участник группы тикета,
// либо начальник области (supervisor, в т.ч. глобальный root) в реалме тикета.
// Создатель сам по себе чужие внутренние не видит — только свои (фильтр
// репозитория по user_id при showAllInternal=false). Ошибки зависимостей —
// fail-closed (false): скрытое остаётся скрытым.
func (s *TicketAccessService) CanSeeInternalComments(ctx context.Context, dto *models.AccessCheckDTO) bool {
	ticket, err := s.repo.GetByID(ctx, &models.GetTicketByIdDTO{ID: dto.TicketID})
	if err != nil {
		return false
	}

	if ticket.Assignee != nil && ticket.Assignee.ID == dto.UserID {
		return true
	}

	if ticket.Group != nil {
		member, err := s.groups.IsMember(ctx, ticket.Group.ID, dto.UserID)
		if err != nil {
			return false
		}
		if member {
			return true
		}
		managed, err := s.groups.GetManagedGroups(ctx, dto.UserID, nil)
		if err != nil {
			return false
		}
		for _, gid := range managed {
			if gid == ticket.Group.ID {
				return true
			}
		}
	}

	supervisor, err := s.IsRealmSupervisor(ctx, dto.UserID, ticketRealm(ticket))
	return err == nil && supervisor
}

// IsRealmSupervisor определяет, является ли пользователь «начальником области» в реалме:
// ему выданы realm-wide пермишены управления областью (category:write или site:write).
// Это ролево-настраиваемый критерий (через выдачу прав ролям в БД), без хардкода конкретных ролей.
func (s *TicketAccessService) IsRealmSupervisor(ctx context.Context, userID uuid.UUID, realm string) (bool, error) {
	ok, err := s.policies.Enforce(userID.String(), realm, string(access.ResourceCategory), string(access.Write))
	if err != nil {
		return false, fmt.Errorf("policy check failed: %w", err)
	}
	if ok {
		return true, nil
	}
	ok, err = s.policies.Enforce(userID.String(), realm, string(access.ResourceSite), string(access.Write))
	if err != nil {
		return false, fmt.Errorf("policy check failed: %w", err)
	}
	return ok, nil
}

// CanManage проверяет, может ли пользователь «управлять» тикетом: начальник области
// (realm supervisor) или менеджер группы, к которой относится тикет.
func (s *TicketAccessService) CanManage(ctx context.Context, userID uuid.UUID, ticket *models.Ticket) (bool, error) {
	supervisor, err := s.IsRealmSupervisor(ctx, userID, ticketRealm(ticket))
	if err != nil {
		return false, err
	}
	if supervisor {
		return true, nil
	}

	if ticket.Group != nil {
		managed, err := s.groups.GetManagedGroups(ctx, userID, ticket.RealmID)
		if err != nil {
			return false, err
		}
		for _, gid := range managed {
			if gid == ticket.Group.ID {
				return true, nil
			}
		}
	}
	return false, nil
}

// CanCreateTicket проверяет наличие realm-wide write-политики на ресурс тикетов.
func (s *TicketAccessService) CanCreateTicket(ctx context.Context, userID uuid.UUID, realm string) (bool, error) {
	ok, err := s.policies.Enforce(userID.String(), realm, string(access.ResourceTicket), string(access.Write))
	if err != nil {
		return false, fmt.Errorf("policy check failed: %w", err)
	}
	return ok, nil
}

// CanAdministerTickets проверяет, является ли пользователь начальником области тикета.
// Основание то же, что и у CanManage; тикет передаётся, чтобы реалм для Casbin-домена
// был взят из него, а не из клиентского realm-заголовка.
func (s *TicketAccessService) CanAdministerTickets(ctx context.Context, userID uuid.UUID, ticket *models.Ticket) (bool, error) {
	return s.IsRealmSupervisor(ctx, userID, ticketRealm(ticket))
}

// canCreateSubtaskByAttributes — чистая формула права создавать подзадачи по уже
// загруженному тикету. isCustomer/canManage передаются вызывающим, чтобы AccessFlags
// не делал лишние запросы: оба значения он уже вычисляет для других флагов.
func canCreateSubtaskByAttributes(ticket *models.Ticket, userID uuid.UUID, isCustomer, canManage bool) bool {
	if ticket.Status.IsInactive() {
		return false
	}
	if ticket.Creator.ID == userID && !isCustomer {
		return true
	}
	if ticket.Assignee != nil && ticket.Assignee.ID == userID {
		return true
	}
	return canManage
}

// CanCreateSubtask — создание подзадач доступно только пользователям с «атрибутной»
// ролью в тикете: создатель, исполнитель либо «управление» тикетом (CanManage —
// менеджер группы / realm supervisor). Realm-wide политика ticket:write (Casbin) права
// на создание не даёт, чтобы не было разрыва «могу создать, но не могу править/удалить».
// На замороженных заявках (resolved/closed/cancelled) создание запрещено всегда —
// как и в CheckWorkAccess.
func (s *TicketAccessService) CanCreateSubtask(ctx context.Context, userID uuid.UUID, ticketID uuid.UUID) (bool, error) {
	ticket, err := s.repo.GetByID(ctx, &models.GetTicketByIdDTO{ID: ticketID})
	if err != nil {
		return false, fmt.Errorf("failed to load ticket: %w", err)
	}
	if ticket.Status.IsInactive() {
		return false, nil
	}

	isCustomer := false
	if ticket.Creator.ID == userID {
		isCustomer, err = s.IsCustomer(ctx, ticket, userID)
		if err != nil {
			return false, err
		}
	}
	if canCreateSubtaskByAttributes(ticket, userID, isCustomer, false) {
		return true, nil
	}
	return s.CanManage(ctx, userID, ticket)
}

// CanEditSubtask — автор подзадачи может править её содержимое всегда; в противном случае
// нужно «управление» тикетом (CanManage: менеджер группы или realm supervisor).
// Ошибки работы с таблицами (поиск автора, загрузка тикета) не приравниваются к отказу
// в доступе — они возвращаются как ошибки, чтобы отличать неполадки от запрета.
func (s *TicketAccessService) CanEditSubtask(ctx context.Context, userID uuid.UUID, subtask *models.Subtask) (bool, error) {
	if subtask.CreatedBy != nil && *subtask.CreatedBy == userID {
		return true, nil
	}

	ticket, err := s.repo.GetByID(ctx, &models.GetTicketByIdDTO{ID: subtask.TicketID})
	if err != nil {
		return false, fmt.Errorf("failed to load ticket for subtask edit check: %w", err)
	}
	return s.CanManage(ctx, userID, ticket)
}
