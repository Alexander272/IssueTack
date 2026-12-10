package models

import (
	"github.com/google/uuid"
)

type AccessFlags struct {
	CanRead       bool `json:"canRead"`
	CanWrite      bool `json:"canWrite"`
	CanDelete     bool `json:"canDelete"`
	CanWork       bool `json:"canWork"`
	CanTake       bool `json:"canTake"`
	CanEditFields bool `json:"canEditFields"`
	IsAdmin       bool `json:"isAdmin"`
	IsManager     bool `json:"isManager"`
	// CanCancel/CanConfirm/CanReopen — «решения владельца»: отмена новой заявки,
	// подтверждение решения и возврат в работу. Считаются одной формулой
	// (TicketService.ownerDecisions), той же, что отдаёт плагин Mattermost
	// (PluginTicketDetail), — чтобы веб и плагин не разъезжались.
	CanCancel  bool `json:"canCancel"`
	CanConfirm bool `json:"canConfirm"`
	CanReopen  bool `json:"canReopen"`
	// CanRequestDueDate — исполнитель может запросить перенос срока (при установленном сроке).
	CanRequestDueDate bool `json:"canRequestDueDate"`
	// CanDecideDueDate — менеджер группы/начальник области может утверждать/отклонять запросы переноса срока.
	CanDecideDueDate bool `json:"canDecideDueDate"`
	// CanPickModifier — исполнитель или начальник области может выбрать подкатегорию
	// на открытой заявке; при создании право то же (prepareCreateModifier), но без
	// привязки к конкретному assignee. Формула повторяет prepareUpdateModifier, чтобы
	// фронт не дублировал серверные правила и не показывал контрол там, где его не пропустят.
	CanPickModifier bool `json:"canPickModifier"`

	// CanCreateSubtask/CanAttachToTicket/CanManage — «тонкие» права, которые фронт
	// раньше вычислял сам по access.isManager/isAssignee/isCreator. Считаются теми же
	// формулами, что и сервисные проверки (TicketAccessService), чтобы кнопки не
	// расходились с тем, что бэкенд действительно пропустит.
	CanCreateSubtask  bool `json:"canCreateSubtask"`
	CanAttachToTicket bool `json:"canAttachToTicket"`
	CanManage         bool `json:"canManage"`

	// CanLinkDuplicate/CanUnlinkDuplicate — работа с дублями: связывать может
	// исполнитель/менеджер (рабочий доступ, не заказчик); отвязывать — тот же круг
	// плюс создатель основной заявки, чтобы можно было исправить ошибочную привязку.
	CanLinkDuplicate   bool `json:"canLinkDuplicate"`
	CanUnlinkDuplicate bool `json:"canUnlinkDuplicate"`

	AllowedStatuses []TicketStatus `json:"allowedStatuses"`
}

type GetTicketByIdDTO struct {
	ID      uuid.UUID `json:"id" db:"id"`
	Actor   *Actor    `json:"actor"`
	RealmID string    `json:"realmId"`
}
