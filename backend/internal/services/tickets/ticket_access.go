package tickets

import (
	"context"
	"fmt"

	"github.com/Alexander272/IssueTrack/backend/internal/access"
	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/Alexander272/IssueTrack/backend/internal/services/authz"
	"github.com/Alexander272/IssueTrack/backend/internal/services/catalog"
	"github.com/Alexander272/IssueTrack/backend/pkg/logger"
	"github.com/google/uuid"
)

// TicketAccessChecker реализует модель доступа к тикетам (read/write/delete/work-доступ).
type TicketAccessChecker interface {
	// CheckAccess проверяет право пользователя на заданное действие над тикетом
	// (read/write/delete) согласно модели доступа: решение принимают атрибуты тикета,
	// а отказ по ним компенсирует IsRealmSupervisor. Realm-wide ticket:read/write
	// на результат не влияют.
	CheckAccess(ctx context.Context, dto *models.AccessCheckDTO) error
	// CheckWorkAccess проверяет право на "рабочий" доступ к тикету:
	// write-доступ или пользователь является исполнителем (assignee).
	CheckWorkAccess(ctx context.Context, dto *models.AccessCheckDTO) error
	// CheckInternalAssigneeAccess проверяет право писать внутренние комментарии
	// на замороженной заявке: исполнитель (assignee) тикета, менеджер его группы
	// или начальник области (supervisor, в т.ч. root) в реалме тикета.
	CheckInternalAssigneeAccess(ctx context.Context, dto *models.AccessCheckDTO) error
	// CanSeeInternalComments проверяет видимость внутренних комментариев и их
	// вложений: исполнитель, менеджер или участник группы тикета, либо
	// начальник области в реалме тикета. Круг видимости шире круга создания
	// (CheckInternalAssigneeAccess): участник группы видит внутренние заметки,
	// но писать внутренние на замороженной заявке не может.
	CanSeeInternalComments(ctx context.Context, dto *models.AccessCheckDTO) bool
	// CheckAccessOnTicket выполняет проверку доступа по уже загруженному тикету —
	// общая основа для CheckAccess и логики статусов. Атрибуты тикета решают всегда,
	// а отказ по ним компенсирует только IsRealmSupervisor; realm-wide
	// ticket:read/write в проверке не участвуют.
	//
	// Реалм берётся из самого тикета (ticket.RealmID), а не извне: тикет грузится
	// по id без фильтра по реалму, поэтому клиентский «realm» из заголовка в решении
	// о доступе означал бы, что supervisor одного реалма проходит проверку на тикет
	// другого (см. ticketRealm).
	CheckAccessOnTicket(ctx context.Context, ticket *models.Ticket, userID uuid.UUID, action string) error
	// IsRealmSupervisor определяет, является ли пользователь «начальником области» в реалме:
	// ему выданы realm-wide пермишены управления областью (category:write или site:write).
	// Единственная точка владения этой проверкой — через policies.enforcer.
	IsRealmSupervisor(ctx context.Context, userID uuid.UUID, realm string) (bool, error)
	// CanManage проверяет, может ли пользователь «управлять» тикетом: является ли он
	// начальником области (realm supervisor) или менеджером группы, к которой относится
	// тикет. Используется для админских операций поверх тикета (подписки и т.п.).
	CanManage(ctx context.Context, userID uuid.UUID, ticket *models.Ticket) (bool, error)
	// CanEditSubtask проверяет, может ли пользователь править содержимое подзадачи
	// (все поля кроме status): автор подзадачи (created_by) или «управление» тикетом
	// (CanManage — менеджер группы или realm supervisor). Смена статуса подзадачи этим
	// методом не гейтится — она остаётся за work-доступом (CheckWorkAccess на тикете).
	CanEditSubtask(ctx context.Context, userID uuid.UUID, subtask *models.Subtask) (bool, error)
	// CanCreateSubtask проверяет, может ли пользователь создавать подзадачи в тикете:
	// создатель тикета, исполнитель (assignee) или «управление» тикетом (CanManage —
	// менеджер группы / realm supervisor). В отличие от CheckWorkAccess, realm-wide
	// политика ticket:write сама по себе права на создание подзадач не даёт: иначе
	// пользователь мог бы создать подзадачу, но не отредактировать/удалить её.
	// Реалм не передаётся: он берётся из загруженного тикета (см. CanManage).
	CanCreateSubtask(ctx context.Context, userID uuid.UUID, ticketID uuid.UUID) (bool, error)
	// CanCreateTicket проверяет наличие realm-wide write-политики на ресурсе тикетов —
	// достаточно ли прав создать заявку напрямую (без ограничений «рабочего» режима).
	// Реалм здесь берётся извне (тикета ещё нет): корректность значения обеспечивает
	// проверка членства в реалме в middleware (см. middleware.CheckPermissions).
	CanCreateTicket(ctx context.Context, userID uuid.UUID, realm string) (bool, error)
	// CanAdministerTickets проверяет право на операции «поверх» тикета, доступные
	// только начальнику области (realm supervisor): смена группы заявки и передача
	// исполнителя мимо менеджера группы. Намеренно не опирается на ticket:write —
	// realm-wide право работать с заявками есть у рядовых пользователей, и по нему
	// они не должны ни переносить заявку в другую группу, ни переназначать чужую.
	// Реалм берётся из тикета, а не извне — оба вызывающих места тикет уже загрузили.
	CanAdministerTickets(ctx context.Context, userID uuid.UUID, ticket *models.Ticket) (bool, error)
	// OwnerReadOnly сообщает, что доступ пользователя к заявке держится только на
	// владении (заказчик): он не автор, не исполнитель, не участник/менеджер группы
	// и не начальник области. Нужен, чтобы заказчик не получал «взять в работу».
	OwnerReadOnly(ctx context.Context, ticket *models.Ticket, userID uuid.UUID) (bool, error)
	// NotifierReadOnly сообщает, что доступ пользователя к заявке держится только на
	// членстве в списке «Уведомлять». Наблюдатель не получает «взять в работу».
	NotifierReadOnly(ctx context.Context, ticket *models.Ticket, userID uuid.UUID) (bool, error)
	// IsCustomer сообщает, что пользователь в области тикета — «заказчик», а не
	// «рабочий»: у него нет ни управляемых, ни членских групп, и он не начальник
	// области. Такой пользователь не становится рабочим даже будучи автором заявки —
	// его роль ограничена просмотром, внешними комментариями и решениями владельца.
	IsCustomer(ctx context.Context, ticket *models.Ticket, userID uuid.UUID) (bool, error)
	// CanAttachToTicket проверяет право прикрепить файл к заявке: «рабочий» доступ
	// (CheckWorkAccess) или роль заказчика — автор-без-групп/владелец активной заявки.
	// Вложение к своей заявке — часть сценария заказчика, поэтому здесь он не отсекается,
	// в отличие от подзадач и внутренних комментариев. Замороженные заявки запрещены.
	CanAttachToTicket(ctx context.Context, dto *models.AccessCheckDTO) error
}

// TicketAccessService реализует проверку прав доступа к тикетам.
type TicketAccessService struct {
	repo     repository.Tickets
	groups   catalog.Groups
	policies authz.AccessPolicies
}

// NewTicketAccessService создаёт TicketAccessService.
func NewTicketAccessService(repo repository.Tickets, groups catalog.Groups, policies authz.AccessPolicies) *TicketAccessService {
	return &TicketAccessService{
		repo:     repo,
		groups:   groups,
		policies: policies,
	}
}

// CheckAccessOnTicket — сердце модели доступа к тикету, работает по уже загруженному тикету
// (общая основа для CheckAccess и проверок способностей в TicketService.Update).
//
// Правило: атрибуты тикета решают всегда, а отказ по ним компенсирует только IsRealmSupervisor —
// «начальник области видит всё». Realm-wide ticket:read/write в этой проверке не участвуют.
//
// Так выглядит заявленная модель доступа:
//
//   - участник группы тикета сохраняет доступ, даже если у него нет realm-wide ticket:read —
//     атрибуты не зависят от coarse-прав;
//   - начальник области (IsRealmSupervisor) обходит атрибуты, поэтому зрительная модель
//     «супервизор видит всё» одинакова в CheckAccessOnTicket, CanManage, canChangeStatus,
//     isAdmin и во фронтенде (capabilities.isRealmAdmin).
//
// Раньше здесь стоял Enforce(user, realm, ticket, action), но обе его ветки сводились к одному
// и тому же вызову checkTicketAttributes, поэтому результат проверки ни на что не влиял: доступ
// определялся формулой «атрибуты ИЛИ (супервизор И coarse)». Право ticket:write есть у рядовых
// пользователей, а CanManage/canChangeStatus смотрели только на супервизора, из-за чего
// supervisor без coarse-прав получал CanManage=true, но CheckAccess(Write) отказывал —
// фронтенд показывал кнопки, которых бэкенд не пропускал. Отказ по Casbin убран целиком:
// coarse-права на тикет ничего не решают, поэтому платить за них проверкой не нужно.
//
// Атрибутная модель (первый шаг; поверх неё для любого действия может пройти
// начальник области — см. ниже):
//   - Read: создатель, исполнитель, заказчик (owner), участник группы тикета или её менеджер;
//   - Write: создатель тикета или менеджер группы;
//   - Delete: атрибутно только менеджер группы (создатель удалять не может),
//     но supervisor обходит это так же, как Read/Write.
//
// Менеджер группы определяется перебором GetManagedGroups, поэтому на одно действие
// управляемые группы запрашиваются один раз. Если ни одно из правил не сработало — отказ.
//
// Реалм для обхода «видно всё» берётся из ticket.RealmID, а не из аргумента вызывающего.
// Тикет загружается по id без фильтра по реалму (TicketRepo.GetByID → WHERE t.id = $1),
// поэтому realm, пришедший от клиента, не имеет отношения к тому, чей это тикет: supervisor
// реалма A подставил бы свой realm и получил доступ к тикету реалма B. Аргумент realm
// поэтому убран из сигнатуры, а не просто проигнорирован.
func (s *TicketAccessService) CheckAccessOnTicket(ctx context.Context, ticket *models.Ticket, userID uuid.UUID, action string) error {
	if err := s.checkTicketAttributes(ctx, ticket, userID, action); err == nil {
		return nil
	}

	// Обход «видно всё» для начальника области. Проверяется только на пути отказа, чтобы
	// горячий путь «своя заявка» не платил лишние Enforce за category/site.
	supervisor, err := s.IsRealmSupervisor(ctx, userID, ticketRealm(ticket))
	if err != nil {
		return err
	}
	if supervisor {
		return nil
	}

	return models.ErrPermissionDenied
}

// denyTicketAccess логирует причину отказа в доступе к тикету и возвращает
// единый ErrPermissionDenied: наружу отказы одинаковы (AU002), но без причины
// разбор инцидентов вида «почему 403 у root» невозможен. reason — короткий
// машинный код гейта (read_access, owner_readonly, assigned_to_other, ...).
func denyTicketAccess(operation, reason string, actorID, ticketID uuid.UUID) error {
	args := []any{
		logger.StringAttr("operation", operation),
		logger.StringAttr("reason", reason),
		logger.StringAttr("actor_id", actorID.String()),
	}
	if ticketID != uuid.Nil {
		args = append(args, logger.StringAttr("ticket_id", ticketID.String()))
	}
	logger.Warn("ticket access denied", args...)
	return models.ErrPermissionDenied
}

// ticketRealm возвращает реалм тикета строкой для Casbin-домена. Тикет без реалма
// (внегрупповая заявка) даёт пустой домен — как и раньше в CanManage.
func ticketRealm(ticket *models.Ticket) string {
	if ticket.RealmID == nil {
		return ""
	}
	return ticket.RealmID.String()
}

// checkTicketAttributes применяет модель доступа по атрибутам тикета: ни realm-wide
// ticket:read/write, ни роль в области на неё не влияют.
func (s *TicketAccessService) checkTicketAttributes(ctx context.Context, ticket *models.Ticket, userID uuid.UUID, action string) error {
	isCreator := ticket.Creator.ID == userID
	isAssignee := ticket.Assignee != nil && ticket.Assignee.ID == userID
	// Заказчик (owner) — полноправный участник заявки: он видит свою заявку и может
	// комментировать её/принимать решения. Чтение owner'у даётся здесь, а вот Write
	// и Delete — нет: иначе owner прошёл бы общие проверки прав и смог бы выставлять
	// произвольные статусы в обход строгих переходов ownerTransitionAllowed (см.
	// TicketService.Update). Право на комментарий owner'у выдаётся отдельно в
	// CommentService.Create, чтобы не расширять CheckWorkAccess. Если заявка скрыта
	// от заказчика (OwnerMuted), доступ по роли заказчика не предоставляется.
	isOwner := ticket.Owner != nil && ticket.Owner.ID == userID && !ticket.OwnerMuted
	// Наблюдатели (список «Уведомлять») получают read-доступ к заявке как заказчик.
	// Право вести заявку (write/delete/work) им не даётся.
	isNotifier := ticket.HasNotifier(userID)

	// Тикет без группы: группа не может ни расширить, ни сузить доступ, поэтому
	// решение принимается по автору, исполнителю, заказчику и наблюдателям. Создателю
	// доступны и чтение, и правка — иначе он не смог бы отредактировать собственную
	// внегрупповую заявку; заказчику/наблюдателю — только чтение. Автор-«заказчик»
	// (без групп) правку не получает: его роль в work-модели — не рабочая (см. IsCustomer).
	if ticket.Group == nil {
		switch action {
		case string(access.Read):
			if isCreator || isAssignee || isOwner || isNotifier {
				return nil
			}
		case string(access.Write):
			if isCreator {
				customer, err := s.IsCustomer(ctx, ticket, userID)
				if err != nil {
					return err
				}
				if !customer {
					return nil
				}
			}
			if isAssignee {
				return nil
			}
		}
		return models.ErrPermissionDenied
	}

	switch action {
	case string(access.Read):
		if isCreator || isAssignee || isOwner || isNotifier {
			return nil
		}
		isMember, err := s.groups.IsMember(ctx, ticket.Group.ID, userID)
		if err != nil {
			return fmt.Errorf("failed to check membership: %w", err)
		}
		if isMember {
			return nil
		}
		return s.checkGroupManager(ctx, ticket.Group.ID, userID)
	case string(access.Write):
		if isCreator {
			customer, err := s.IsCustomer(ctx, ticket, userID)
			if err != nil {
				return err
			}
			if !customer {
				return nil
			}
		}
		return s.checkGroupManager(ctx, ticket.Group.ID, userID)
	case string(access.Delete):
		return s.checkGroupManager(ctx, ticket.Group.ID, userID)
	}
	return models.ErrPermissionDenied
}

// hasTicketNotifier сообщает, есть ли пользователь среди наблюдателей заявки —
// явных (список «Уведомлять») или неявных (автор/заказчик её дублей). Оба набора
// дают одинаковый read-доступ, но только первый редактируется формой.
// checkGroupManager возвращает nil, если пользователь управляет группой тикета.
func (s *TicketAccessService) checkGroupManager(ctx context.Context, groupID uuid.UUID, userID uuid.UUID) error {
	managed, err := s.groups.GetManagedGroups(ctx, userID, nil)
	if err != nil {
		return fmt.Errorf("failed to check managed groups: %w", err)
	}
	for _, gid := range managed {
		if gid == groupID {
			return nil
		}
	}
	return models.ErrPermissionDenied
}

// OwnerReadOnly сообщает, что доступ пользователя к заявке держится только на
// владении (он заказчик): пользователь не автор, не исполнитель, не участник и
// не менеджер группы, не начальник области. Заказчику доступны просмотр,
// комментарии и решения владельца, но не «взять в работу» — работа не его роль.
// Read-доступ при этом owner'у уже выдан в checkTicketAttributes, а вот Take
// гейтится этим методом: иначе заказчик подхватывал бы чужую заявку в исполнители.
// Если заявка скрыта от заказчика (OwnerMuted), роль владельца не активна.
func (s *TicketAccessService) OwnerReadOnly(ctx context.Context, ticket *models.Ticket, userID uuid.UUID) (bool, error) {
	if ticket.Owner == nil || ticket.Owner.ID != userID || ticket.OwnerMuted {
		return false, nil
	}
	if ticket.Creator.ID == userID {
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
