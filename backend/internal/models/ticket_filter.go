package models

import (
	"time"

	"github.com/google/uuid"
)

type TicketFilter struct {
	Actor                      *Actor         `json:"actor"`
	Number                     *int           `form:"number" json:"number"`
	RealmID                    *uuid.UUID     `form:"realmId,parser=encoding.TextUnmarshaler" json:"realmId"`
	SiteIDs                    []string       `form:"siteIds" json:"siteIds"`
	Status                     *TicketStatus  `form:"status" json:"status" db:"status" binding:"omitempty,enum"`
	Statuses                   []TicketStatus `form:"statuses" json:"statuses"`
	OwnerID                    *uuid.UUID     `form:"ownerId,parser=encoding.TextUnmarshaler" json:"ownerId" db:"owner_id"`
	AssigneeID                 *uuid.UUID     `form:"assigneeId,parser=encoding.TextUnmarshaler" json:"assigneeId" db:"assignee_id"`
	GroupIDs                   []uuid.UUID    `json:"-"`
	IncludeUngroupedAssignedTo *uuid.UUID     `json:"-"`
	Priorities                 []Priority     `form:"priorities" json:"priorities"`
	Search                     *string        `form:"search" json:"search"`
	DueDateFrom                *time.Time     `form:"dueDateFrom" json:"dueDateFrom" time_format:"2006-01-02"`
	DueDateTo                  *time.Time     `form:"dueDateTo" json:"dueDateTo" time_format:"2006-01-02"`
	Sort                       *string        `form:"sort" json:"sort"`
	Mode                       *string        `form:"mode" json:"mode"`
	CreatorID                  *uuid.UUID     `json:"-"`
	// CreatedOrOwnedBy — внутренний фильтр «автор ИЛИ заказчик» (для Mattermost-плагина):
	// тикеты, где пользователь является creator_id ИЛИ owner_id.
	CreatedOrOwnedBy *uuid.UUID `json:"-"`
	// ReadableBy — внутренний фильтр поиска заявки по номеру (Mattermost-бот):
	// тикеты, доступные пользователю на чтение по атрибутам — автор, заказчик,
	// исполнитель ИЛИ группа тикета входит в GroupIDs. Обычный списочный scope
	// «группы актора + внегрупповые назначенные ему» отсекал создателя, который
	// сам в группу тикета не входит (заявка группы, автор — рядовой заявитель).
	ReadableBy *MyWorkFilter `json:"-"`
	Archived   *bool         `form:"archived" json:"archived"`
	// Duplicates — фильтр заявок-дублей: true — только дубли, false — только не-дубли,
	// nil — все (обычный список). Применяется в архиве, где дубли оказываются после
	// закрытия; в активной вкладке дублей быть не должно.
	Duplicates *bool `form:"duplicates" json:"duplicates"`
	// AllStatuses — отдаёт заявки всех статусов, минуя фильтр вкладки (statusMode):
	// «все заявки по оборудованию» истории единицы включает closed/cancelled, а
	// вкладочный набор («Активные»/«Архив») такого объединения не строит. nil/false —
	// фильтр вкладки работает как раньше; сервис сам проставляет ArchiveWithResolved
	// для режима «Мои задачи», это поле приходит только из запроса (deep-link по оборудованию).
	AllStatuses bool `form:"allStatuses" json:"-"`
	// ArchiveWithResolved — страница «Мои задачи» (mode=assigned): resolved считается
	// архивным статусом. Активная вкладка его не показывает, архивная — включает.
	// Ставится сервисом (зависит от режима страницы, из запроса не приходит).
	ArchiveWithResolved bool          `json:"-"`
	FavoritesByUser     *uuid.UUID    `json:"-"`
	FavoriteType        *FavoriteType `json:"-"`
	MyWork              *MyWorkFilter `json:"-"`
	// Фильтр по дате закрытия (используется, напр. в архиве плагина)
	ClosedAtFrom *time.Time `form:"closedAtFrom" json:"closedAtFrom" time_format:"2006-01-02"`
	ClosedAtTo   *time.Time `form:"closedAtTo"   json:"closedAtTo"   time_format:"2006-01-02"`
	EquipmentID  *uuid.UUID `form:"equipmentId,parser=encoding.TextUnmarshaler" json:"equipmentId"`
	LicenseID    *uuid.UUID `form:"licenseId,parser=encoding.TextUnmarshaler" json:"licenseId"`
	Limit        int        `form:"limit" json:"limit" db:"limit" binding:"omitempty,min=0"`
	Offset       int        `form:"offset" json:"offset" db:"offset" binding:"omitempty,min=0"`
}

// MyWorkFilter описывает фильтр «Мои задачи»: тикеты, где пользователь является
// исполнителем лично (assignee), ИЛИ где группа тикета входит в GroupIDs
// (задачи групп). Используется страницей задач (mode=assigned), чтобы
// исполнитель видел и свои назначения, и задачи своих групп.
type MyWorkFilter struct {
	UserID   uuid.UUID
	GroupIDs []uuid.UUID
}
