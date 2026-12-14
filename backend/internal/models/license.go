package models

import (
	"time"

	"github.com/google/uuid"
)

// License — программный продукт/подписка с количеством мест и датой окончания.
// Статус не хранится: выводится из ExpiresAt (см. LicenseStatusOf).
type License struct {
	ID      uuid.UUID `json:"id" db:"id"`
	RealmID uuid.UUID `json:"realmId" db:"realm_id"`
	Name    string    `json:"name" db:"name"`
	Vendor  string    `json:"vendor" db:"vendor"`
	// LicenseKey — ключ продукта. Это секрет: сервис отдаёт его только
	// пользователям с license:write, остальным — пустую строку и KeyMasked.
	LicenseKey string `json:"licenseKey" db:"license_key"`
	KeyMasked  bool   `json:"keyMasked" db:"-"`
	// TotalSeats — всего мест (0 — учёт мест не ведётся, выдача не ограничена).
	TotalSeats int `json:"totalSeats" db:"total_seats"`
	// UsedSeats — сумма мест по открытым выдачам (вычисляется SQL).
	UsedSeats    int     `json:"usedSeats" db:"used_seats"`
	PurchaseDate *string `json:"purchaseDate" db:"purchase_date"`
	ExpiresAt    *string `json:"expiresAt" db:"expires_at"`
	AutoRenew    bool    `json:"autoRenew" db:"auto_renew"`
	Supplier     string  `json:"supplier" db:"supplier"`
	// PurchasePrice — цена покупки строкой NUMERIC («12345.67»), потому что
	// деньги в float64 не кладём.
	PurchasePrice *string `json:"purchasePrice" db:"purchase_price"`
	SiteID        *uuid.UUID `json:"siteId" db:"site_id"`
	SiteName      string     `json:"siteName" db:"site_name"`
	// RenewalTaskEnabled — создавать ли автоматическую задачу на продление
	// для этой лицензии (выключено у бессрочных и у продлеваемых вне системы).
	RenewalTaskEnabled bool      `json:"renewalTaskEnabled" db:"renewal_task_enabled"`
	Notes              string    `json:"notes" db:"notes"`
	CreatedBy          *uuid.UUID `json:"createdBy" db:"created_by"`
	CreatedAt          time.Time  `json:"createdAt" db:"created_at"`
	UpdatedAt          time.Time  `json:"updatedAt" db:"updated_at"`
}

// LicenseShort — сокращённое представление лицензии для заявки.
type LicenseShort struct {
	ID   uuid.UUID `json:"id" db:"id"`
	Name string    `json:"name" db:"name"`
}

// Вычисляемые статусы лицензии по дате окончания.
const (
	LicenseStatusActive    = "active"
	LicenseStatusExpiring  = "expiring"
	LicenseStatusExpired   = "expired"
	LicenseStatusPerpetual = "perpetual"
)

// LicenseExpiringSoonDays — горизонт бейджа «истекает скоро» в UI/API
// (не путать с days_before настроек задачи: тот задаёт надзорник реалма).
const LicenseExpiringSoonDays = 30

// LicenseStatusOf выводит статус лицензии из даты окончания. Дата — строка
// «2006-01-02»; today — начало текущих суток UTC (вызывает сервис).
func LicenseStatusOf(expiresAt *string, today time.Time) string {
	if expiresAt == nil || *expiresAt == "" {
		return LicenseStatusPerpetual
	}
	exp, err := time.Parse("2006-01-02", *expiresAt)
	if err != nil {
		return LicenseStatusPerpetual
	}
	exp = exp.UTC()
	if exp.Before(today) {
		return LicenseStatusExpired
	}
	if !exp.After(today.AddDate(0, 0, LicenseExpiringSoonDays)) {
		return LicenseStatusExpiring
	}
	return LicenseStatusActive
}

// LicenseDTO — создание/обновление лицензии. Даты — строки «2006-01-02».
// RenewalTaskEnabled — указатель: nil при создании означает true, при
// обновлении — «не менять». LicenseKey при обновлении: пустая строка или
// маска означает «не менять» (сервис подставляет прежний ключ).
type LicenseDTO struct {
	ID                 *uuid.UUID `json:"id" db:"id"`
	RealmID            uuid.UUID  `json:"realmId" db:"realm_id"`
	Name               string     `json:"name" db:"name" binding:"required"`
	Vendor             string     `json:"vendor" db:"vendor"`
	LicenseKey         string     `json:"licenseKey" db:"license_key"`
	TotalSeats         int        `json:"totalSeats" db:"total_seats" binding:"min=0"`
	PurchaseDate       *string    `json:"purchaseDate" db:"purchase_date"`
	ExpiresAt          *string    `json:"expiresAt" db:"expires_at"`
	AutoRenew          bool       `json:"autoRenew" db:"auto_renew"`
	Supplier           string     `json:"supplier" db:"supplier"`
	PurchasePrice      *string    `json:"purchasePrice" db:"purchase_price"`
	SiteID             *uuid.UUID `json:"siteId" db:"site_id"`
	RenewalTaskEnabled *bool      `json:"renewalTaskEnabled" db:"renewal_task_enabled"`
	Notes              string     `json:"notes" db:"notes"`
	CreatedBy          *uuid.UUID `json:"-" db:"created_by"`
	Actor              *Actor     `json:"-"`
}

type DelLicenseDTO struct {
	ID      uuid.UUID `json:"id" db:"id"`
	RealmID uuid.UUID `json:"realmId" db:"realm_id"`
	Actor   *Actor    `json:"-"`
}

type GetLicenseByIdDTO struct {
	ID      uuid.UUID `json:"id" db:"id"`
	RealmID uuid.UUID `json:"realmId" db:"realm_id"`
}

// LicenseFilter — фильтры и пагинация списка лицензий.
// Status: active | expiring | expired | perpetual (вычисляется SQL).
type LicenseFilter struct {
	RealmID      uuid.UUID  `json:"realmId" db:"realm_id"`
	Search       *string    `form:"search" json:"search"`
	Vendor       *string    `form:"vendor" json:"vendor"`
	SiteID       *uuid.UUID `form:"siteId,parser=encoding.TextUnmarshaler" json:"siteId"`
	Status       *string    `form:"status" json:"status"`
	FreeSeats    bool       `form:"freeSeats" json:"freeSeats"`
	Sort         *string    `form:"sort" json:"sort"`
	Limit        int        `form:"limit" json:"limit"`
	Offset       int        `form:"offset" json:"offset"`
}

// LicenseStats — счётчики лицензий реалма для шапки страницы.
type LicenseStats struct {
	Total        int `json:"total"`
	ExpiringSoon int `json:"expiringSoon"`
	Expired      int `json:"expired"`
	Perpetual    int `json:"perpetual"`
	FreeSeats    int `json:"freeSeats"`
}

// LicenseAssignment — выдача мест лицензии держателю.
type LicenseAssignment struct {
	ID             uuid.UUID  `json:"id" db:"id"`
	RealmID        uuid.UUID  `json:"realmId" db:"realm_id"`
	LicenseID      uuid.UUID  `json:"licenseId" db:"license_id"`
	HolderUserID   *uuid.UUID `json:"holderUserId" db:"holder_user_id"`
	HolderName     string     `json:"holderName" db:"holder_name"`
	HolderFullName string     `json:"holderFullName" db:"holder_user_full_name"`
	EquipmentID    *uuid.UUID `json:"equipmentId" db:"equipment_id"`
	EquipmentName  string     `json:"equipmentName" db:"equipment_name"`
	SiteID         *uuid.UUID `json:"siteId" db:"site_id"`
	SiteName       string     `json:"siteName" db:"site_name"`
	Seats          int        `json:"seats" db:"seats"`
	AssignedAt     time.Time  `json:"assignedAt" db:"assigned_at"`
	ReturnedAt     *time.Time `json:"returnedAt" db:"returned_at"`
	AssignedBy     *uuid.UUID `json:"assignedBy" db:"assigned_by"`
	AssignedByName string     `json:"assignedByName" db:"assigned_by_name"`
	Comment        string     `json:"comment" db:"comment"`
}

// LicenseHolderInput — один держатель в пакетной выдаче: пользователь,
// свободное ФИО или оборудование (хотя бы одно из трёх).
type LicenseHolderInput struct {
	HolderUserID *uuid.UUID `json:"holderUserId" db:"holder_user_id"`
	HolderName   string     `json:"holderName" db:"holder_name"`
	EquipmentID  *uuid.UUID `json:"equipmentId" db:"equipment_id"`
}

// AssignLicenseDTO — выдача мест. RealmID проставляет хендлер из заголовка,
// LicenseID — из маршрута; Actor — хендлер из авторизованного пользователя.
// Holders — пакетная выдача нескольким держателям одним запросом (все, кто
// пользуется лицензией): по строке выдачи на держателя, Seats — мест на
// каждого. Без Holders используется одиночная форма полей выше.
type AssignLicenseDTO struct {
	LicenseID    uuid.UUID            `json:"-" db:"license_id"`
	RealmID      uuid.UUID            `json:"-" db:"realm_id"`
	HolderUserID *uuid.UUID           `json:"holderUserId" db:"holder_user_id"`
	HolderName   string               `json:"holderName" db:"holder_name"`
	EquipmentID  *uuid.UUID           `json:"equipmentId" db:"equipment_id"`
	Holders      []LicenseHolderInput `json:"holders" db:"-"`
	SiteID       *uuid.UUID           `json:"siteId" db:"site_id"`
	Seats        int                  `json:"seats" db:"seats"`
	AssignedAt   *time.Time           `json:"assignedAt" db:"assigned_at"`
	Comment      string               `json:"comment" db:"comment"`
	Actor        *Actor               `json:"-"`
}

// ReturnLicenseDTO — возврат выдачи (AssignmentID — из маршрута).
type ReturnLicenseDTO struct {
	AssignmentID uuid.UUID  `json:"-" db:"id"`
	RealmID      uuid.UUID  `json:"-" db:"realm_id"`
	ReturnedAt   *time.Time `json:"returnedAt" db:"returned_at"`
	Comment      string     `json:"comment" db:"comment"`
	Actor        *Actor     `json:"-"`
}

// LicenseTaskSettings — настройки автоматической задачи на продление (на
// реалм, таблица license_task_settings). CreatedBy — автор правила: от его
// прав создаётся заявка; при обновлении сохраняется прежний автор.
type LicenseTaskSettings struct {
	RealmID      uuid.UUID  `json:"realmId" db:"realm_id"`
	Enabled      bool       `json:"enabled" db:"enabled"`
	DaysBefore   int        `json:"daysBefore" db:"days_before"`
	CategoryID   *uuid.UUID `json:"categoryId" db:"category_id"`
	CategoryName string     `json:"categoryName" db:"category_name"`
	Priority     string     `json:"priority" db:"priority"`
	Title        string     `json:"title" db:"title"`
	Description  string     `json:"description" db:"description"`
	CreatedBy    *uuid.UUID `json:"createdBy" db:"created_by"`
	// Configured — строка настроек в БД существует (иначе отданы дефолты UI).
	Configured bool      `json:"configured" db:"-"`
	UpdatedAt  time.Time `json:"updatedAt" db:"updated_at"`
}

// LicenseTaskSettingsDTO — тело PUT настроек из UI. RealmID — из маршрута,
// CreatedBy проставляет сервис (автор первого сохранения).
type LicenseTaskSettingsDTO struct {
	Enabled     bool       `json:"enabled" db:"enabled"`
	DaysBefore  int        `json:"daysBefore" db:"days_before"`
	CategoryID  *uuid.UUID `json:"categoryId" db:"category_id"`
	Priority    string     `json:"priority" db:"priority"`
	Title       string     `json:"title" db:"title"`
	Description string     `json:"description" db:"description"`
	CreatedBy   *uuid.UUID `json:"-" db:"created_by"`
	Actor       *Actor     `json:"-"`
}

// DefaultLicenseTaskSettings — значения для UI, когда строки в БД ещё нет.
func DefaultLicenseTaskSettings(realmID uuid.UUID) *LicenseTaskSettings {
	return &LicenseTaskSettings{
		RealmID:    realmID,
		Enabled:    false,
		DaysBefore: 30,
	}
}

// LicenseRenewalTask — созданная задача на продление: строка журнала цикла
// с привязкой к заявке. ExpiresAt — дата окончания лицензии на момент
// создания (ключ цикла).
type LicenseRenewalTask struct {
	ID            uuid.UUID  `json:"id" db:"id"`
	RealmID       uuid.UUID  `json:"realmId" db:"realm_id"`
	LicenseID     uuid.UUID  `json:"licenseId" db:"license_id"`
	ExpiresAt     string     `json:"expiresAt" db:"expires_at"`
	TicketID      *uuid.UUID `json:"ticketId" db:"ticket_id"`
	TicketNumber  *int       `json:"ticketNumber" db:"ticket_number"`
	TicketTitle   string     `json:"ticketTitle" db:"ticket_title"`
	TicketStatus  string     `json:"ticketStatus" db:"ticket_status"`
	Source        string     `json:"source" db:"source"`
	CreatedBy     *uuid.UUID `json:"createdBy" db:"created_by"`
	CreatedAt     time.Time  `json:"createdAt" db:"created_at"`
}

// Источники задачи на продление.
const (
	LicenseRenewalAuto   = "auto"
	LicenseRenewalManual = "manual"
)

// LicenseExpiring — лицензия, попавшая в окно создания задачи на продление:
// кандидат обработки планировщиком (репозиторий → сервис).
type LicenseExpiring struct {
	LicenseID uuid.UUID            `db:"license_id"`
	RealmID   uuid.UUID            `db:"realm_id"`
	Name      string               `db:"name"`
	Vendor    string               `db:"vendor"`
	ExpiresAt time.Time            `db:"expires_at"`
	SiteID    *uuid.UUID           `db:"site_id"`
	SiteName  string               `db:"site_name"`
	TotalSeats int                 `db:"total_seats"`
	UsedSeats  int                 `db:"used_seats"`
	Settings   *LicenseTaskSettings `db:"-"`
}

// ManualLicenseRenewalDTO — ручной запуск задачи на продление из карточки.
type ManualLicenseRenewalDTO struct {
	LicenseID uuid.UUID `json:"-" db:"license_id"`
	RealmID   uuid.UUID `json:"-" db:"realm_id"`
	Actor     *Actor    `json:"-"`
}
