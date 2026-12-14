package models

import (
	"time"

	json "github.com/goccy/go-json"
	"github.com/google/uuid"
)

type TicketDTO struct {
	ID          *uuid.UUID `json:"id" db:"id"`
	Actor       *Actor     `json:"actor"`
	Title       string     `json:"title" db:"title"`
	Description string     `json:"description" db:"description"`

	// Статусы и приоритеты
	Status   TicketStatus `json:"status" db:"status"`
	Priority Priority     `json:"priority" db:"priority"`

	TicketNumber       int        `json:"ticketNumber,omitempty"`
	RealmID            *uuid.UUID `json:"realmId"`
	SiteID             uuid.UUID  `json:"siteId"`                                       // Площадка выполнения
	CategoryID         uuid.UUID  `json:"categoryId"`                                   // Категория
	CategoryModifierID *uuid.UUID `json:"categoryModifierId" db:"category_modifier_id"` // Подкатегория (модификатор)

	// Кто участвует
	CreatorID  uuid.UUID  `json:"creatorId" db:"creator_id"`   // Кто фактически создал (может быть Manager)
	OwnerID    *uuid.UUID `json:"ownerId" db:"owner_id"`       // Для кого выполняется (Клиент/Заявитель)
	GroupID    *uuid.UUID `json:"groupId" db:"group_id"`       // На какую группу назначен (напр. IT-отдел)
	AssigneeID *uuid.UUID `json:"assigneeId" db:"assignee_id"` // Конкретный агент-исполнитель
	ManagerID  *uuid.UUID `json:"managerId" db:"manager_id"`   // Начальник, контролирующий задачу

	// Сроки и планирование
	DueDate    *time.Time `json:"dueDate" db:"due_date"`
	ClosedAt   *time.Time `json:"closedAt" db:"closed_at"`
	ResolvedAt *time.Time `json:"resolvedAt" db:"resolved_at"`

	// Подзадачи, создаваемые вместе с заявкой (используется только при Create;
	// при Update — запланированные значения игнорируются).
	Subtasks []*SubtaskDTO `json:"subtasks,omitempty"`

	EquipmentID *uuid.UUID `json:"equipmentId" db:"equipment_id"`
	LicenseID   *uuid.UUID `json:"licenseId" db:"license_id"`

	// Наблюдатели заявки (список «Уведомлять»): получают уведомления по ключевым
	// событиям как владелец и получают read-доступ к заявке. При Update
	// обрабатывается как полная замена, если поле передано в запросе.
	NotifierIDs []uuid.UUID `json:"notifierIds,omitempty"`

	// OwnerMuted отключает уведомления заказчику и скрывает заявку из его списка заявок.
	OwnerMuted bool `json:"ownerMuted" db:"owner_muted"`

	// Поля, переданные в запросе (заполняется при UnmarshalJSON). Позволяет делать partial update.
	Provided map[string]bool `json:"-"`
}

func (dto *TicketDTO) UnmarshalJSON(data []byte) error {
	type Alias TicketDTO
	aux := &struct {
		*Alias
	}{Alias: (*Alias)(dto)}
	if err := json.Unmarshal(data, aux); err != nil {
		return err
	}

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	dto.Provided = make(map[string]bool, len(raw))
	for key := range raw {
		dto.Provided[key] = true
	}
	return nil
}

func (dto *TicketDTO) HasField(key string) bool {
	return dto.Provided != nil && dto.Provided[key]
}

func (dto *TicketDTO) MarkProvided(key string) {
	if dto.Provided == nil {
		dto.Provided = make(map[string]bool)
	}
	dto.Provided[key] = true
}

type DeleteTicketDTO struct {
	ID      uuid.UUID `json:"id" db:"id"`
	Actor   *Actor    `json:"actor"`
	RealmID string    `json:"realmId"`
}

// TakeTicketDTO описывает «взятие заявки в работу»: пользователь назначает себя
// исполнителем и переводит заявку в статус in_progress.
type TakeTicketDTO struct {
	ID      uuid.UUID `json:"id" db:"id"`
	Actor   *Actor    `json:"actor"`
	RealmID string    `json:"realmId"`
}

// TransferTicketDTO описывает передачу заявки от текущего исполнителя другому
// участнику той же группы. Меняется только исполнитель, статус не затрагивается.
type TransferTicketDTO struct {
	ID         *uuid.UUID `json:"id" db:"id"`
	Actor      *Actor     `json:"actor"`
	AssigneeID *uuid.UUID `json:"assigneeId" db:"assignee_id"`
	RealmID    string     `json:"realmId"`
}

// LinkDuplicateDTO — привязка заявки к основной. ID (дубль) берётся из URL,
// PrimaryID — из тела; realm и актор добавляет хендлер.
type LinkDuplicateDTO struct {
	ID        uuid.UUID `json:"-" db:"id"`
	PrimaryID uuid.UUID `json:"primaryId" db:"primary_id"`
	Actor     *Actor    `json:"-"`
	RealmID   string    `json:"-"`
}

// UnlinkDuplicateDTO — осознанная отвязка дубля от основной заявки.
type UnlinkDuplicateDTO struct {
	ID      uuid.UUID `json:"-" db:"id"`
	Actor   *Actor    `json:"-"`
	RealmID string    `json:"-"`
}

// DuplicateLinkResult — результат привязки/отвязки: корень цепочки и путь от
// дубля к корню (включая оба конца), чтобы фронт мог показать, куда именно
// переехала или вернулась заявка.
type DuplicateLinkResult struct {
	RootID           uuid.UUID   `json:"rootId"`
	RootTicketNumber *int        `json:"rootTicketNumber,omitempty"`
	Chain            []uuid.UUID `json:"chain"`
}

// GetDuplicatesDTO — запрос списка дублей со стороны основной заявки.
// Actor обязателен: каждая найденная заявка проходит проверку read-доступа,
// иначе список раскрывал бы чужие дубли из других групп.
type GetDuplicatesDTO struct {
	ID    uuid.UUID `json:"-"`
	Actor *Actor    `json:"-"`
}
