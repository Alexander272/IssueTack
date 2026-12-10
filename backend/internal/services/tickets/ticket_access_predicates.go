package tickets

import (
	"context"
	"fmt"

	"github.com/Alexander272/IssueTrack/backend/internal/access"
	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
)

// NotifierReadOnly сообщает, что доступ пользователя к заявке держится только на
// членстве в списке «Уведомлять»: не автор, не исполнитель, не владелец, не участник
// и не менеджер группы, не начальник области. Как и заказчик с read-only доступом,
// наблюдатель не может «взять в работу» заявку — это рабочая роль.
func (s *TicketAccessService) NotifierReadOnly(ctx context.Context, ticket *models.Ticket, userID uuid.UUID) (bool, error) {
	if !ticket.HasNotifier(userID) {
		return false, nil
	}
	if ticket.Creator.ID == userID {
		return false, nil
	}
	if ticket.Owner != nil && ticket.Owner.ID == userID {
		return false, nil
	}
	if ticket.Assignee != nil && ticket.Assignee.ID == userID {
		return false, nil
	}
	if ticket.Group != nil {
		member, err := s.groups.IsMember(ctx, ticket.Group.ID, userID)
		if err != nil {
			return false, fmt.Errorf("failed to check membership: %w", err)
		}
		if member || s.checkGroupManager(ctx, ticket.Group.ID, userID) == nil {
			return false, nil
		}
	}
	supervisor, err := s.IsRealmSupervisor(ctx, userID, ticketRealm(ticket))
	if err != nil {
		return false, err
	}
	return !supervisor, nil
}

// IsCustomer сообщает, что пользователь в области тикета — «заказчик»: у него нет
// ни управляемых, ни членских групп в этой области, и он не начальник области.
// Такой пользователь не является «рабочим» даже если он автор заявки: создатель
// с группами — сотрудник, а безгрупповой создатель — внешний заказчик, чья роль
// ограничена просмотром, внешними комментариями и решениями владельца. Именно
// поэтому checkTicketAttributes не выдаёт заказчику Write (см. там), а «взять в
// работу»/подзадачи/внутренние комментарии для него отсекаются производно.
func (s *TicketAccessService) IsCustomer(ctx context.Context, ticket *models.Ticket, userID uuid.UUID) (bool, error) {
	supervisor, err := s.IsRealmSupervisor(ctx, userID, ticketRealm(ticket))
	if err != nil {
		return false, err
	}
	if supervisor {
		return false, nil
	}

	managed, err := s.groups.GetManagedGroups(ctx, userID, ticket.RealmID)
	if err != nil {
		return false, fmt.Errorf("failed to get managed groups: %w", err)
	}
	if len(managed) > 0 {
		return false, nil
	}

	member, err := s.groups.GetMemberGroups(ctx, userID, ticket.RealmID)
	if err != nil {
		return false, fmt.Errorf("failed to get member groups: %w", err)
	}
	return len(member) == 0, nil
}

// canAttachByAttributes — чистая формула права приложить файл к уже загруженной заявке.
// hasWork — результат «рабочего» доступа (CheckWorkAccess без проверки замороженности;
// эта проверка делается здесь). Вынесена, чтобы AccessFlags и ручка вложений считали
// одно и то же и не перезагружали тикет.
func canAttachByAttributes(ticket *models.Ticket, userID uuid.UUID, hasWork bool) bool {
	if ticket.Status.IsInactive() {
		return false
	}
	if hasWork {
		return true
	}
	isCreator := ticket.Creator.ID == userID
	isOwner := ticket.Owner != nil && ticket.Owner.ID == userID && !ticket.OwnerMuted
	return isCreator || isOwner || ticket.HasNotifier(userID)
}

// CanAttachToTicket проверяет право прикрепить файл к заявке. Кроме «рабочего»
// доступа (CheckWorkAccess) вложение разрешено заказчику — автору-без-групп,
// владельцу (если заявка не скрыта от него, OwnerMuted) или наблюдателю из списка
// «Уведомлять»: приложить файл к своей активной заявке — часть сценария
// заинтересованного участника, поэтому здесь он не отсекается, в отличие от подзадач
// и внутренних комментариев. Замороженные заявки (resolved/closed/cancelled) закрыты и для них.
func (s *TicketAccessService) CanAttachToTicket(ctx context.Context, dto *models.AccessCheckDTO) error {
	ticket, err := s.repo.GetByID(ctx, &models.GetTicketByIdDTO{ID: dto.TicketID})
	if err != nil {
		return fmt.Errorf("failed to load ticket: %w", err)
	}

	workErr := s.checkWorkOnTicket(ctx, ticket, dto.UserID)
	if workErr == nil || canAttachByAttributes(ticket, dto.UserID, false) {
		return nil
	}
	return workErr
}

// CheckAccess — точка входа проверки доступа по DTO. Загружает тикет и делегирует
// единой логике CheckAccessOnTicket, чтобы вся модель доступа по атрибутам была
// описана в одном месте. Раньше здесь стоял собственный Enforce с коротким замыканием:
// при coarse-разрешении тикет даже не грузился, а при провале шаг вхождения повторялся
// внутри CheckAccessOnTicket. Теперь шаг ровно один.
func (s *TicketAccessService) CheckAccess(ctx context.Context, dto *models.AccessCheckDTO) error {
	ticket, err := s.repo.GetByID(ctx, &models.GetTicketByIdDTO{ID: dto.TicketID})
	if err != nil {
		return fmt.Errorf("failed to load ticket for access check: %w", err)
	}
	return s.CheckAccessOnTicket(ctx, ticket, dto.UserID, dto.Action)
}

// CheckWorkAccess — "рабочий" доступ к тикету: либо write-доступ (по модели CheckAccess),
// либо пользователь является исполнителем. Исполнителю разрешены операции ведения тикета —
// смена статуса, подзадачи, вложения, комментарии — даже без прав создателя/менеджера.
//
// Тикет загружается один раз в начале метода, чтобы:
//   - запретить любые "рабочие" операции (комментарии, вложения, подзадачи) для заявок
//     в неактивном статусе (resolved/closed/cancelled) — независимо от прав пользователя;
//   - затем проверить доступ по атрибутам загруженного тикета (write или исполнитель),
//     не выполняя двойную загрузку.
func (s *TicketAccessService) CheckWorkAccess(ctx context.Context, dto *models.AccessCheckDTO) error {
	ticket, err := s.repo.GetByID(ctx, &models.GetTicketByIdDTO{ID: dto.TicketID})
	if err != nil {
		return fmt.Errorf("failed to load ticket: %w", err)
	}
	return s.checkWorkOnTicket(ctx, ticket, dto.UserID)
}

// checkWorkOnTicket — «рабочий» доступ по уже загруженному тикету. query не делает:
// используется и ручками (после одной загрузки), и при сборке AccessFlags.
func (s *TicketAccessService) checkWorkOnTicket(ctx context.Context, ticket *models.Ticket, userID uuid.UUID) error {
	if ticket.Status.IsInactive() {
		return models.ErrTicketFrozen
	}
	if s.CheckAccessOnTicket(ctx, ticket, userID, string(access.Write)) == nil {
		return nil
	}
	if ticket.Assignee != nil && ticket.Assignee.ID == userID {
		return nil
	}
	return models.ErrPermissionDenied
}
