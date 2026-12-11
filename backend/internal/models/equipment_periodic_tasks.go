package models

import (
	"time"

	"github.com/google/uuid"
)

// PeriodicStartSource — происхождение цепочки экземпляра: что запустило
// первый старт пары «шаблон — единица». Преемники (следующие pending после
// создания заявки и после завершения) наследуют origin родителя, а не
// получают новый: отмена при снятии установки должна бить только по
// цепочкам, стартовавшим от установки. completion — не значение, а способ
// порождения преемника внутри цепочки.
type PeriodicStartSource string

const (
	PeriodicStartAssign  PeriodicStartSource = "assign"
	PeriodicStartInstall PeriodicStartSource = "install"
	PeriodicStartManual  PeriodicStartSource = "manual"
)

// IsValid сообщает, что источник известен (пустая строка трактуется как manual).
func (s PeriodicStartSource) IsValid() bool {
	return s == "" || s == PeriodicStartAssign || s == PeriodicStartInstall || s == PeriodicStartManual
}

// Normalized возвращает источник с дефолтом manual для пустой строки
// (строки, созданные до колонки, и старые клиенты).
func (s PeriodicStartSource) Normalized() PeriodicStartSource {
	if s == "" {
		return PeriodicStartManual
	}
	return s
}

// PeriodicCancelReason — причина перевода pending в cancelled. Различать
// причины обязан любой код отмены: reconcile-джоба восстанавливает только
// цепочки, отменённые снятием установки (removal), и не воскрешает
// отменённые пользователем (manual). dedup — чистка дублей в миграции.
type PeriodicCancelReason string

const (
	PeriodicCancelRemoval PeriodicCancelReason = "removal"
	PeriodicCancelManual  PeriodicCancelReason = "manual"
	PeriodicCancelDedup   PeriodicCancelReason = "dedup"
)

// EquipmentInstallationMoment — момент текущей установки единицы: бизнес-дата
// (от неё считается scheduled_at) и момент фактической записи операции в БД
// (cancelled_at ручной отмены сравнивается именно с ним: у событий свой
// created_at = NOW() в момент записи, бизнес-дата при бэкдейте может быть
// раньше фактической записи).
type EquipmentInstallationMoment struct {
	At         time.Time
	RecordedAt time.Time
}

// EquipmentPeriodicTaskBaseMode — от чего считать следующий запуск шаблона.
// plan — от планового расписания (прежнее поведение), completion — от даты
// выполнения созданной заявки.
type EquipmentPeriodicTaskBaseMode string

const (
	PeriodicBasePlan       EquipmentPeriodicTaskBaseMode = "plan"
	PeriodicBaseCompletion EquipmentPeriodicTaskBaseMode = "completion"
)

// IsValid сообщает, что режим расчёта известен (пустая строка трактуется как plan).
func (m EquipmentPeriodicTaskBaseMode) IsValid() bool {
	return m == "" || m == PeriodicBasePlan || m == PeriodicBaseCompletion
}

// EquipmentTypePeriodicTask — шаблон периодической задачи для типа оборудования.
// Определяет, какие заявки создавать автоматически для единиц этого типа.
// Период задаётся отдельно для каждого типа: годы/месяцы/дни (хотя бы один > 0).
// Старт задачи — дата выдачи единицы + период (auto_start_on_first_assign)
// либо дата установки единицы + период (auto_start_on_install: ввод на месте,
// установка в устройство, добавление в комплект); у единиц без выдачи и
// установки первый старт вручную (цепочка создаётся ручным запуском).
type EquipmentTypePeriodicTask struct {
	ID                     uuid.UUID                     `json:"id" db:"id"`
	RealmID                uuid.UUID                     `json:"realmId" db:"realm_id"`
	EquipmentTypeID        uuid.UUID                     `json:"equipmentTypeId" db:"equipment_type_id"`
	Title                  string                        `json:"title" db:"title"`
	Description            string                        `json:"description" db:"description"`
	PeriodYears            int                           `json:"periodYears" db:"period_years"`
	PeriodMonths           int                           `json:"periodMonths" db:"period_months"`
	PeriodDays             int                           `json:"periodDays" db:"period_days"`
	CategoryID             uuid.UUID                     `json:"categoryId" db:"category_id"`
	SiteID                 *uuid.UUID                    `json:"siteId,omitempty" db:"site_id"`
	Priority               string                        `json:"priority" db:"priority"`
	BaseMode               EquipmentPeriodicTaskBaseMode `json:"baseMode" db:"base_mode"`
	CreateAheadDays        int                           `json:"createAheadDays" db:"create_ahead_days"`
	AutoStartOnFirstAssign bool                          `json:"autoStartOnFirstAssign" db:"auto_start_on_first_assign"`
	// AutoStartOnInstall — стартовать цепочку после установки единицы:
	// ввод в эксплуатацию на месте, установка комплектующего в устройство
	// или добавление оборудования в комплект (один флаг на все три случая).
	AutoStartOnInstall bool `json:"autoStartOnInstall" db:"auto_start_on_install"`
	// DueDays — срок выполнения создаваемой заявки в днях от даты её создания;
	// 0 — без срока (или срок из create_ahead_days, как раньше).
	DueDays int `json:"dueDays" db:"due_days"`
	// SumAheadAndDue — суммировать ли аванс со сроком: срок = плановая дата +
	// DueDays (окно от создания = аванс + срок). Без него при авансе срок
	// равен плановой дате и DueDays не применяется.
	SumAheadAndDue bool      `json:"sumAheadAndDue" db:"sum_ahead_and_due"`
	Enabled        bool      `json:"enabled" db:"enabled"`
	CreatedAt      time.Time `json:"createdAt" db:"created_at"`
	UpdatedAt      time.Time `json:"updatedAt" db:"updated_at"`
	// CreatedBy — автор шаблона (кто создал правило; заявки порождаются от него).
	// NULL — шаблон, созданный до появления колонки (старые записи): они не должны
	// стартовать автоматически, требуют ручного запуска.
	CreatedBy *uuid.UUID `json:"createdBy,omitempty" db:"created_by"`

	// Резолвленные подписи (заполняются при чтении)
	EquipmentTypeName string `json:"equipmentTypeName" db:"type_name"`
	CategoryName      string `json:"categoryName" db:"category_name"`
	SiteName          string `json:"siteName,omitempty" db:"site_name"`
}

// EquipmentTypePeriodicTaskDTO — создание/правка шаблона периодической задачи.
// CreatedBy не приходит от клиента (json:"-") и проставляется хендлером из
// авторизованного пользователя; при обновлении сохраняется прежний автор.
type EquipmentTypePeriodicTaskDTO struct {
	ID                     *uuid.UUID                    `json:"id" db:"id"`
	RealmID                uuid.UUID                     `json:"realmId" db:"realm_id"`
	EquipmentTypeID        uuid.UUID                     `json:"equipmentTypeId" validate:"required" db:"equipment_type_id"`
	Title                  string                        `json:"title" validate:"required" db:"title"`
	Description            string                        `json:"description" db:"description"`
	PeriodYears            int                           `json:"periodYears" db:"period_years"`
	PeriodMonths           int                           `json:"periodMonths" db:"period_months"`
	PeriodDays             int                           `json:"periodDays" db:"period_days"`
	CategoryID             uuid.UUID                     `json:"categoryId" validate:"required" db:"category_id"`
	SiteID                 *uuid.UUID                    `json:"siteId,omitempty" db:"site_id"`
	Priority               string                        `json:"priority" db:"priority"`
	BaseMode               EquipmentPeriodicTaskBaseMode `json:"baseMode" db:"base_mode"`
	CreateAheadDays        int                           `json:"createAheadDays" db:"create_ahead_days"`
	AutoStartOnFirstAssign bool                          `json:"autoStartOnFirstAssign" db:"auto_start_on_first_assign"`
	AutoStartOnInstall     bool                          `json:"autoStartOnInstall" db:"auto_start_on_install"`
	DueDays                int                           `json:"dueDays" db:"due_days"`
	SumAheadAndDue         bool                          `json:"sumAheadAndDue" db:"sum_ahead_and_due"`
	Enabled                bool                          `json:"enabled" db:"enabled"`
	CreatedBy              *uuid.UUID                    `json:"-"`
}

// DelEquipmentTypePeriodicTaskDTO — удаление шаблона.
type DelEquipmentTypePeriodicTaskDTO struct {
	ID      uuid.UUID `json:"id" db:"id"`
	RealmID uuid.UUID `json:"realmId" db:"realm_id"`
}

// EquipmentPeriodicTaskInstanceStatus — статус экземпляра периодической задачи.
type EquipmentPeriodicTaskInstanceStatus string

const (
	TaskInstancePending   EquipmentPeriodicTaskInstanceStatus = "pending"
	TaskInstanceCreated   EquipmentPeriodicTaskInstanceStatus = "created"
	TaskInstanceCancelled EquipmentPeriodicTaskInstanceStatus = "cancelled"
)

// EquipmentPeriodicTaskInstance — экземпляр периодической задачи.
// pending: scheduled_at — когда создать заявку (после предыдущего запуска);
// created: ticket_id — созданная заявка, next_scheduled_at — следующий старт.
type EquipmentPeriodicTaskInstance struct {
	ID               uuid.UUID                           `json:"id" db:"id"`
	RealmID          uuid.UUID                           `json:"realmId" db:"realm_id"`
	TemplateID       uuid.UUID                           `json:"templateId" db:"template_id"`
	EquipmentID      uuid.UUID                           `json:"equipmentId" db:"equipment_id"`
	TicketID         *uuid.UUID                          `json:"ticketId,omitempty" db:"ticket_id"`
	Status           EquipmentPeriodicTaskInstanceStatus `json:"status" db:"status"`
	ScheduledAt      time.Time                           `json:"scheduledAt" db:"scheduled_at"`
	CreatedAt        *time.Time                          `json:"createdAt,omitempty" db:"created_at"`
	NextScheduledAt  *time.Time                          `json:"nextScheduledAt,omitempty" db:"next_scheduled_at"`
	LastAssignmentID *uuid.UUID                          `json:"lastAssignmentId,omitempty" db:"last_assignment_id"`
	CreatedBy        *uuid.UUID                          `json:"createdBy,omitempty" db:"created_by"`
	// StartSource — происхождение цепочки (см. PeriodicStartSource).
	StartSource PeriodicStartSource `json:"startSource" db:"start_source"`
	// CancelReason/CancelledAt — причина и момент отмены (только для cancelled).
	CancelReason PeriodicCancelReason `json:"cancelReason,omitempty" db:"cancel_reason"`
	CancelledAt  *time.Time           `json:"cancelledAt,omitempty" db:"cancelled_at"`

	// Резолвенные подписи
	EquipmentName string `json:"equipmentName" db:"equipment_name"`
	TicketTitle   string `json:"ticketTitle,omitempty" db:"ticket_title"`
	TicketNumber  int    `json:"ticketNumber,omitempty" db:"ticket_number"`
}

// GetEquipmentPeriodicTaskInstancesFilter — фильтр списка экземпляров.
type GetEquipmentPeriodicTaskInstancesFilter struct {
	RealmID     uuid.UUID  `json:"realmId" db:"realm_id"`
	TemplateID  *uuid.UUID `json:"templateId,omitempty" db:"template_id"`
	EquipmentID *uuid.UUID `json:"equipmentId,omitempty" db:"equipment_id"`
	Status      *string    `json:"status,omitempty" db:"status"`
	Limit       int        `json:"limit" form:"limit"`
	Offset      int        `json:"offset" form:"offset"`
}

// ManualPeriodicTaskRunDTO — ручной запуск периодической задачи.
type ManualPeriodicTaskRunDTO struct {
	RealmID     uuid.UUID `json:"realmId" validate:"required"`
	TemplateID  uuid.UUID `json:"templateId" validate:"required"`
	EquipmentID uuid.UUID `json:"equipmentId" validate:"required"`
	// ShiftNext — сдвинуть ли следующий старт на период от текущей даты.
	// Запуск всегда создаёт заявку сейчас; shift влияет только на цепочку
	// следующих запусков: true — pending перепланируется на now + период,
	// false — pending остаётся на исходном расписании (или создаётся на now+period,
	// если pending нет).
	ShiftNext bool `json:"shiftNext"`
}

// ===== Правила автоматических задач после операций с оборудованием =====
