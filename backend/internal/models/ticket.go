package models

import (
	"fmt"
	"time"

	"github.com/google/uuid"
)

type Ticket struct {
	ID          uuid.UUID `json:"id" db:"id"`
	Title       string    `json:"title" db:"title"`
	Description string    `json:"description" db:"description"`

	// Статусы и приоритеты
	Status   TicketStatus `json:"status" db:"status"`
	Priority Priority     `json:"priority" db:"priority"`

	TicketNumber *int       `json:"ticketNumber,omitempty"`
	RealmID      *uuid.UUID `json:"realmId,omitempty"`

	Site             *SiteShort             `json:"site"`             // Площадка выполнения
	Category         *CategoryShort         `json:"category"`         // Категория
	CategoryModifier *CategoryModifierShort `json:"categoryModifier"` // Подкатегория (модификатор)

	// Кто участвует
	Creator  UserShort   `json:"creator"`  // Кто фактически создал (может быть Manager)
	Owner    *UserShort  `json:"owner"`    // Для кого выполняется (Клиент/Заявитель)
	Group    *GroupShort `json:"group"`    // На какую группу назначен (напр. IT-отдел)
	Assignee *UserShort  `json:"assignee"` // Конкретный агент-исполнитель
	Manager  *UserShort  `json:"manager"`  // Начальник, контролирующий задачу

	// OwnerMuted отключает уведомления заказчику и скрывает заявку из его списка заявок.
	OwnerMuted bool `json:"ownerMuted" db:"owner_muted"`

	// DuplicateOf — основная заявка, для которой эта заявка помечена дублем.
	// PreviousStatus — статус дубля на момент привязки; нужен, чтобы осознанная
	// отвязка вернула заявку в работу, а не оставила её закрытой навсегда.
	DuplicateOf       *uuid.UUID    `json:"duplicateOf,omitempty" db:"duplicate_of"`
	DuplicateOfNumber *int          `json:"duplicateOfNumber,omitempty" db:"-"`
	PreviousStatus    *TicketStatus `json:"previousStatus,omitempty" db:"previous_status"`

	// Сроки и планирование
	DueDate    *time.Time `json:"dueDate" db:"due_date"`
	ClosedAt   *time.Time `json:"closedAt" db:"closed_at"`
	ResolvedAt *time.Time `json:"resolvedAt" db:"resolved_at"`
	CreatedAt  time.Time  `json:"createdAt" db:"created_at"`
	UpdatedAt  time.Time  `json:"updatedAt" db:"updated_at"`

	Subtasks    []*Subtask    `json:"subtasks,omitempty"`
	Attachments []*Attachment `json:"attachments,omitempty"`

	// Notifiers — явный список «Уведомлять», который редактирует пользователь.
	// DuplicateNotifiers — неявные наблюдатели (автор/заказчик дублей этой заявки):
	// они получают доступ и уведомления, но не должны попадать в форму редактирования
	// и не копируются в ticket_notifiers при SyncNotifiers.
	Notifiers          []UserShort     `json:"notifiers,omitempty"`
	DuplicateNotifiers []UserShort     `json:"-"`
	Access             *AccessFlags    `json:"access,omitempty"`
	Equipment          *EquipmentShort `json:"equipment,omitempty"`
	License            *LicenseShort   `json:"license,omitempty"`
}

// Ref — человекочитаемая ссылка на заявку: «№N», а если номера ещё нет — id.
func (t *Ticket) Ref() string {
	if t == nil {
		return "none"
	}
	if t.TicketNumber != nil {
		return fmt.Sprintf("№%d", *t.TicketNumber)
	}
	return t.ID.String()
}

// TicketRef — nil-безопасная обёртка над (*Ticket).Ref.
func TicketRef(t *Ticket) string {
	return t.Ref()
}

// HasNotifier сообщает, что пользователь получает уведомления по заявке: он в
// явном списке «Уведомлять» или в неявных наблюдателях дублей.
func (t *Ticket) HasNotifier(userID uuid.UUID) bool {
	if t == nil {
		return false
	}
	for i := range t.Notifiers {
		if t.Notifiers[i].ID == userID {
			return true
		}
	}
	for i := range t.DuplicateNotifiers {
		if t.DuplicateNotifiers[i].ID == userID {
			return true
		}
	}
	return false
}
