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
	// ExternalID — идентификатор лицензии у поставщика (MS License ID, номер
	// соглашения и т.п. из прежнего Excel-реестра).
	ExternalID string `json:"externalId" db:"external_id"`
	// Version — версия продукта («Office 2021», «Windows 11 24H2»).
	Version string `json:"version" db:"version"`
	// Edition — редакция/вид лицензии («Home & Business», «Professional»,
	// у Windows — OEM/Retail/Volume).
	Edition string `json:"edition" db:"edition"`
	// Login/Password — учётные данные аккаунта активации. Пароль — секрет на
	//равне с ключом: сервис отдаёт его только при license:write.
	Login    string `json:"login" db:"login"`
	Password string `json:"password" db:"password"`
	// PasswordMasked — пароль не отдан вызывающему (нет license:write).
	PasswordMasked bool `json:"passwordMasked" db:"-"`
	// LicenseKey — ключ продукта. Это секрет: сервис отдаёт его только
	// пользователям с license:write, остальным — пустую строку и KeyMasked.
	LicenseKey string `json:"licenseKey" db:"license_key"`
	KeyMasked  bool   `json:"keyMasked" db:"-"`
	// CardKey — ключ на карточке от поставщика (активировать на сайте
	// поставщика; нужен для переустановки/переноса). Тоже секрет: отдаётся
	// только с license:write, остальным — пусто и CardKeyMasked.
	CardKey       string `json:"cardKey" db:"card_key"`
	CardKeyMasked bool   `json:"cardKeyMasked" db:"-"`
	// TotalSeats — всего мест (0 — учёт мест не ведётся, выдача не ограничена).
	TotalSeats int `json:"totalSeats" db:"total_seats"`
	// UsedSeats — сумма мест по открытым выдачам (вычисляется SQL).
	UsedSeats int `json:"usedSeats" db:"used_seats"`
	// Holders — открытые держатели для списков реестра (подпись + тип):
	// собирается сервисом из параллельных массивов выборки (labels/kinds).
	Holders       []*LicenseHolderRef `json:"holders" db:"-"`
	HoldersLabels []string            `json:"-" db:"holders_labels"`
	HoldersKinds  []string            `json:"-" db:"holders_kinds"`
	HoldersIDs    []string            `json:"-" db:"holders_ids"`
	HoldersSeats  []int               `json:"-" db:"holders_seats"`
	PurchaseDate  *string             `json:"purchaseDate" db:"purchase_date"`
	// ActivationDate — когда ключ активирован у вендора (между покупкой и
	// окончанием); NULL — ещё не активирована.
	ActivationDate *string `json:"activationDate" db:"activation_date"`
	// TermMonths — срок действия в месяцах с даты активации (многие подписки
	// живут от активации, а не от покупки). Задан и есть активация — ExpiresAt
	// пересчитывает сервис при сохранении; задан без активации — лицензия ещё
	// не активирована (ExpiresAt пуст, но это не бессрочная).
	TermMonths  *int       `json:"termMonths" db:"term_months"`
	ExpiresAt   *string    `json:"expiresAt" db:"expires_at"`
	AutoRenew   bool       `json:"autoRenew" db:"auto_renew"`
	Shop        string     `json:"shop" db:"shop"`
	OrderNumber string     `json:"orderNumber" db:"order_number"`
	SiteID      *uuid.UUID `json:"siteId" db:"site_id"`
	SiteName    string     `json:"siteName" db:"site_name"`
	// CategoryID/CategoryName — категория по назначению продукта (антивирус,
	// офисные, CAD…), ортогонально вендору. Категория необязательна.
	CategoryID   *uuid.UUID `json:"categoryId" db:"category_id"`
	CategoryName string     `json:"categoryName" db:"category_name"`
	// RenewalTaskEnabled — создавать ли автоматическую задачу на продление
	// для этой лицензии (выключено у бессрочных и у продлеваемых вне системы).
	RenewalTaskEnabled bool `json:"renewalTaskEnabled" db:"renewal_task_enabled"`
	// IsDefective — бракованная лицензия (не активируется у вендора):
	// исключается из статистики мест и прогноза.
	IsDefective bool       `json:"isDefective" db:"is_defective"`
	Notes       string     `json:"notes" db:"notes"`
	CreatedBy   *uuid.UUID `json:"createdBy" db:"created_by"`
	CreatedAt   time.Time  `json:"createdAt" db:"created_at"`
	UpdatedAt   time.Time  `json:"updatedAt" db:"updated_at"`
}

// LicenseCategory — категория лицензий реалма по назначению продукта
// (антивирус, офисные, CAD…). Справочник ведут менеджеры реалма (настройки).
type LicenseCategory struct {
	ID        uuid.UUID `json:"id" db:"id"`
	RealmID   uuid.UUID `json:"realmId" db:"realm_id"`
	Name      string    `json:"name" db:"name"`
	CreatedAt time.Time `json:"createdAt" db:"created_at"`
	UpdatedAt time.Time `json:"updatedAt" db:"updated_at"`
}

// LicenseCategoryDTO — создание/переименование категории.
type LicenseCategoryDTO struct {
	ID      *uuid.UUID `json:"id" db:"id"`
	RealmID uuid.UUID  `json:"realmId" db:"realm_id"`
	Name    string     `json:"name" db:"name" binding:"required"`
	Actor   *Actor     `json:"-"`
}

// LicenseCategoryAccess — грант доступа к категории: субъект (группа или
// пользователь реалма) может читать и/или писать лицензии этой категории.
// Категория без грантов доступна всем с license:read/write в реалме;
// начальник реалма (supervisor) обходит гранты всегда.
type LicenseCategoryAccess struct {
	ID          uuid.UUID `json:"id" db:"id"`
	RealmID     uuid.UUID `json:"realmId" db:"realm_id"`
	CategoryID  uuid.UUID `json:"categoryId" db:"category_id"`
	SubjectType string    `json:"subjectType" db:"subject_type"`
	SubjectID   uuid.UUID `json:"subjectId" db:"subject_id"`
	CanRead     bool      `json:"canRead" db:"can_read"`
	CanWrite    bool      `json:"canWrite" db:"can_write"`
	CreatedAt   time.Time `json:"createdAt" db:"created_at"`
	UpdatedAt   time.Time `json:"updatedAt" db:"updated_at"`
}

const (
	LicenseAccessSubjectGroup = "group"
	LicenseAccessSubjectUser  = "user"
)

// LicenseCategoryAccessDTO — установка гранта (upsert по категории+субъекту).
type LicenseCategoryAccessDTO struct {
	RealmID     uuid.UUID `json:"-" db:"realm_id"`
	CategoryID  uuid.UUID `json:"categoryId" db:"category_id" binding:"required"`
	SubjectType string    `json:"subjectType" db:"subject_type" binding:"required"`
	SubjectID   uuid.UUID `json:"subjectId" db:"subject_id" binding:"required"`
	CanRead     bool      `json:"canRead" db:"can_read"`
	CanWrite    bool      `json:"canWrite" db:"can_write"`
	Actor       *Actor    `json:"-"`
}

// LicenseHints — подсказки freeSolo-полей формы: уже встречавшиеся вендоры
// и версии продуктов реалма (новое значение свободно вводится с клавиатуры).
type LicenseHints struct {
	Vendors  []string `json:"vendors"`
	Versions []string `json:"versions"`
	Shops    []string `json:"shops"`
}

// LicenseHolderUser — сотрудник с открытыми выдачами лицензий (фильтр реестра).
type LicenseHolderUser struct {
	ID        uuid.UUID `json:"id" db:"id"`
	LastName  string    `json:"lastName" db:"last_name"`
	FirstName string    `json:"firstName" db:"first_name"`
	Username  string    `json:"username" db:"username"`
}

// LicenseHolders — distinct держатели лицензий реалма (сотрудники и устройства
// с открытыми выдачами) для мультиселектов фильтров реестра.
type LicenseHolders struct {
	Users      []*LicenseHolderUser      `json:"users"`
	Equipments []*LicenseHolderEquipment `json:"equipments"`
}

// LicenseHolderEquipment — устройство с открытыми выдачами лицензий:
// список для мультиселекта «Устройство» в фильтрах реестра (только реально
// держащие лицензии единицы, со скоупом категорий актора).
type LicenseHolderEquipment struct {
	ID              uuid.UUID `json:"id" db:"id"`
	Name            string    `json:"name" db:"name"`
	TypeName        string    `json:"typeName" db:"type_name"`
	SerialNumber    *string   `json:"serialNumber" db:"serial_number"`
	InventoryNumber *string   `json:"inventoryNumber" db:"inventory_number"`
	SiteName        string    `json:"siteName" db:"site_name"`
	LocationName    string    `json:"locationName" db:"location_name"`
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
	// LicenseStatusPending — срок задан от активации, но активации ещё нет:
	// ExpiresAt пуст, но лицензия не бессрочная.
	LicenseStatusPending = "pending"
)

// LicenseExpiringSoonDays — горизонт бейджа «истекает скоро» в UI/API
// (не путать с days_before настроек задачи: тот задаёт надзорник реалма).
const LicenseExpiringSoonDays = 30

// LicenseStatusOf выводит статус лицензии из даты окончания. Дата — строка
// «2006-01-02»; today — начало текущих суток UTC (вызывает сервис).
// Пустой ExpiresAt при заданном TermMonths > 0 — ещё не активирована (pending),
// а не бессрочная.
func LicenseStatusOf(expiresAt *string, termMonths *int, today time.Time) string {
	if expiresAt == nil || *expiresAt == "" {
		if termMonths != nil && *termMonths > 0 {
			return LicenseStatusPending
		}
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
// обновлении — «не менять». LicenseKey/CardKey при обновлении: пустая строка
// или маска означает «не менять» (сервис подставляет прежний ключ).
type LicenseDTO struct {
	ID         *uuid.UUID `json:"id" db:"id"`
	RealmID    uuid.UUID  `json:"realmId" db:"realm_id"`
	Name       string     `json:"name" db:"name" binding:"required"`
	Vendor     string     `json:"vendor" db:"vendor"`
	ExternalID string     `json:"externalId" db:"external_id"`
	Version    string     `json:"version" db:"version"`
	Edition    string     `json:"edition" db:"edition"`
	Login      string     `json:"login" db:"login"`
	Password   string     `json:"password" db:"password"`
	LicenseKey string     `json:"licenseKey" db:"license_key"`
	CardKey    string     `json:"cardKey" db:"card_key"`
	// KeyChangeReason — причина смены ключа из формы (пишется в историю только
	// если ключ реально сменился при правке); на создании игнорируется.
	KeyChangeReason string  `json:"keyChangeReason" db:"-"`
	TotalSeats      int     `json:"totalSeats" db:"total_seats" binding:"min=0"`
	PurchaseDate    *string `json:"purchaseDate" db:"purchase_date"`
	ActivationDate  *string `json:"activationDate" db:"activation_date"`
	// TermMonths — указатель: nil при создании = нет срока, nil при правке =
	// не менять, 0 = сбросить срок, >0 = срок в месяцах с активации.
	TermMonths         *int       `json:"termMonths" db:"-"`
	ExpiresAt          *string    `json:"expiresAt" db:"expires_at"`
	AutoRenew          bool       `json:"autoRenew" db:"auto_renew"`
	Shop               string     `json:"shop" db:"shop"`
	OrderNumber        string     `json:"orderNumber" db:"order_number"`
	SiteID             *uuid.UUID `json:"siteId" db:"site_id"`
	CategoryID         *uuid.UUID `json:"categoryId" db:"category_id"`
	RenewalTaskEnabled *bool      `json:"renewalTaskEnabled" db:"renewal_task_enabled"`
	IsDefective        bool       `json:"isDefective" db:"is_defective"`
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
// Status: active | expiring | expired | perpetual | pending (вычисляется SQL).
type LicenseFilter struct {
	RealmID uuid.UUID `json:"realmId" db:"realm_id"`
	Search  *string   `form:"search" json:"search"`
	Vendor  *string   `form:"vendor" json:"vendor"`
	// Vendors — мультиселект вендоров из поповера фильтров (точное совпадение
	// без учёта регистра); SiteIDs/HolderIDs — мультиселекты площадок/держателей.
	Vendors   []string    `form:"vendors" collection_format:"csv" json:"vendors"`
	SiteID    *uuid.UUID  `form:"siteId,parser=encoding.TextUnmarshaler" json:"siteId"`
	SiteIDs   []uuid.UUID `form:"siteIds,parser=encoding.TextUnmarshaler" collection_format:"csv" json:"siteIds"`
	HolderIDs []uuid.UUID `form:"holderIds,parser=encoding.TextUnmarshaler" collection_format:"csv" json:"holderIds"`
	// EquipmentIDs — мультиселект устройств-держателей из поповера фильтров
	// (открытые выдачи на оборудование, отдельное измерение от HolderIDs:
	// поля поповера комбинируются по И).
	EquipmentIDs []uuid.UUID `form:"equipmentIds,parser=encoding.TextUnmarshaler" collection_format:"csv" json:"equipmentIds"`
	// CategoryIDs — мультиселект категорий из поповера фильтров.
	CategoryIDs []uuid.UUID `form:"categoryIds,parser=encoding.TextUnmarshaler" collection_format:"csv" json:"categoryIds"`
	// ExpiresFrom/ExpiresTo — диапазон даты окончания (YYYY-MM-DD), как «Срок»
	// в фильтрах заявок; NULL expires_at в диапазон не попадает.
	ExpiresFrom *string `form:"expiresFrom" json:"expiresFrom"`
	ExpiresTo   *string `form:"expiresTo" json:"expiresTo"`
	Status      *string `form:"status" json:"status"`
	FreeSeats   bool    `form:"freeSeats" json:"freeSeats"`
	// NoFreeSeats — только лицензии с лимитом, где все места заняты (used >= total).
	NoFreeSeats bool    `form:"noFreeSeats" json:"noFreeSeats"`
	Sort        *string `form:"sort" json:"sort"`
	// GroupBy — группировка списка по категориям ("category"): сортировка
	// внутри группы как обычно, группы идут по имени категории, без категории — последние.
	GroupBy *string `form:"groupBy" json:"groupBy"`
	Limit   int     `form:"limit" json:"limit"`
	Offset  int     `form:"offset" json:"offset"`
	// CategoryScopeIDs — внутренний скоуп доступа по категориям (ставит сервис
	// по правам актора, из query не биндится): nil — без ограничений (supervisor
	// или доступ не настроен), иначе видны только лицензии без категории и из
	// перечисленных категорий (неограниченные + выданные актору).
	CategoryScopeIDs []uuid.UUID `json:"-"`
}

// LicenseStats — фасетные счётчики реестра: считаются по множеству,
// отфильтрованному поиском/площадкой/вендором (без самого фасета-фильтра),
// поэтому каждый чип показывает результат клика по нему при текущем виде.
type LicenseStats struct {
	Total        int `json:"total"`
	ExpiringSoon int `json:"expiringSoon"`
	Expired      int `json:"expired"`
	Perpetual    int `json:"perpetual"`
	Pending      int `json:"pending"`
	// NoFreeSeats — лицензий с лимитом, где все места заняты; OverLimit — из них
	// с перерасходом (used > total). Суммарные свободные места не считаем:
	// места разных продуктов несуммируемы и цифра не отвечает ни на один вопрос.
	NoFreeSeats int `json:"noFreeSeats"`
	OverLimit   int `json:"overLimit"`
}

// LicenseHolderRef — один открытый держатель в списке реестра: подпись
// (ФИО пользователя, свободное имя или название оборудования) и тип
// (employee | free | device) для иконки/сокращения на фронте.
type LicenseHolderRef struct {
	ID    uuid.UUID `json:"id"`
	Label string    `json:"label"`
	Kind  string    `json:"kind"`
	Seats int       `json:"seats"`
}

// LicenseAssignment — выдача мест лицензии держателю.
type LicenseAssignment struct {
	ID             uuid.UUID  `json:"id" db:"id"`
	RealmID        uuid.UUID  `json:"realmId" db:"realm_id"`
	LicenseID      uuid.UUID  `json:"licenseId" db:"license_id"`
	HolderUserID   *uuid.UUID `json:"holderUserId" db:"holder_user_id"`
	HolderName     string     `json:"holderName" db:"holder_name"`
	HolderFullName string     `json:"holderFullName" db:"holder_user_full_name"`
	// DepartmentID/DepartmentName — отдел держателя на момент выдачи (снимок):
	// для системного пользователя сервис подставляет его отдел, для свободного
	// ФИО отдел выбирается в форме. DepartmentName резолвит SQL.
	DepartmentID   *uuid.UUID `json:"departmentId" db:"department_id"`
	DepartmentName string     `json:"departmentName" db:"department_name"`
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
	// TransferredFromID — прежняя выдача, если эта строка создана переносом
	// лицензии другому держателю (цепочка переносов).
	TransferredFromID         *uuid.UUID `json:"transferredFromId" db:"transferred_from_id"`
	TransferredFromHolderName string     `json:"transferredFromHolderName" db:"transferred_from_holder_name"`
}

// LicenseHolderInput — один держатель в пакетной выдаче: пользователь,
// свободное ФИО или оборудование (хотя бы одно из трёх).
type LicenseHolderInput struct {
	HolderUserID *uuid.UUID `json:"holderUserId" db:"holder_user_id"`
	HolderName   string     `json:"holderName" db:"holder_name"`
	EquipmentID  *uuid.UUID `json:"equipmentId" db:"equipment_id"`
	DepartmentID *uuid.UUID `json:"departmentId" db:"department_id"`
}

// AssignLicenseDTO — выдача мест. RealmID проставляет хендлер из заголовка,
// LicenseID — из маршрута; Actor — хендлер из авторизованного пользователя.
// Holders — пакетная выдача нескольким держателям одним запросом (все, кто
// пользуется лицензией): по строке выдачи на держателя, Seats — мест на
// каждого. Без Holders используется одиночная форма полей выше.
type AssignLicenseDTO struct {
	LicenseID    uuid.UUID  `json:"-" db:"license_id"`
	RealmID      uuid.UUID  `json:"-" db:"realm_id"`
	HolderUserID *uuid.UUID `json:"holderUserId" db:"holder_user_id"`
	HolderName   string     `json:"holderName" db:"holder_name"`
	EquipmentID  *uuid.UUID `json:"equipmentId" db:"equipment_id"`
	// DepartmentID — отдел держателя для одиночной формы; nil при системном
	// держателе = подставить отдел пользователя на бэкенде.
	DepartmentID *uuid.UUID           `json:"departmentId" db:"department_id"`
	Holders      []LicenseHolderInput `json:"holders" db:"-"`
	SiteID       *uuid.UUID           `json:"siteId" db:"site_id"`
	Seats        int                  `json:"seats" db:"seats"`
	AssignedAt   *time.Time           `json:"assignedAt" db:"assigned_at"`
	Comment      string               `json:"comment" db:"comment"`
	Actor        *Actor               `json:"-"`
}

// TransferLicenseDTO — перенос лицензии другому держателю: прежняя выдача
// закрывается, новая ссылается на неё (transferred_from_id). Пустые
// Seats/SiteID означают «как у прежней выдачи».
type TransferLicenseDTO struct {
	AssignmentID uuid.UUID  `json:"-" db:"id"`
	RealmID      uuid.UUID  `json:"-" db:"realm_id"`
	HolderUserID *uuid.UUID `json:"holderUserId" db:"holder_user_id"`
	HolderName   string     `json:"holderName" db:"holder_name"`
	EquipmentID  *uuid.UUID `json:"equipmentId" db:"equipment_id"`
	// DepartmentID — отдел нового держателя; nil = отдел прежней выдачи,
	// при системном новом держателе без отдела — его отдел (сервис).
	DepartmentID  *uuid.UUID `json:"departmentId" db:"department_id"`
	SiteID        *uuid.UUID `json:"siteId" db:"site_id"`
	Seats         int        `json:"seats" db:"seats"`
	TransferredAt *time.Time `json:"transferredAt" db:"transferred_at"`
	Comment       string     `json:"comment" db:"comment"`
	Actor         *Actor     `json:"-"`
}

// LicenseKeyHistory — запись смены ключа при продлении (прежний/новый ключи
// встречно маскируются сервисом без license:write).
type LicenseKeyHistory struct {
	ID        uuid.UUID `json:"id" db:"id"`
	RealmID   uuid.UUID `json:"realmId" db:"realm_id"`
	LicenseID uuid.UUID `json:"licenseId" db:"license_id"`
	OldKey    string    `json:"oldKey" db:"old_key"`
	NewKey    string    `json:"newKey" db:"new_key"`
	// Reason — причина смены (продление, компрометация, плановая ротация…),
	// указывается в форме при замене ключа; nil — не указана (старые записи).
	Reason        *string    `json:"reason" db:"reason"`
	ChangedBy     *uuid.UUID `json:"changedBy" db:"changed_by"`
	ChangedByName string     `json:"changedByName" db:"changed_by_name"`
	CreatedAt     time.Time  `json:"createdAt" db:"created_at"`
}

// LinkLicenseHolderDTO — привязка свободной выдачи (импорт не разрешил
// держателя) к сотруднику или оборудованию. Ровно одно поле из двух задано.
type LinkLicenseHolderDTO struct {
	LicenseID    uuid.UUID  `json:"-" db:"license_id"`
	RealmID      uuid.UUID  `json:"-" db:"realm_id"`
	AssignmentID uuid.UUID  `json:"-" db:"id"`
	HolderUserID *uuid.UUID `json:"holderUserId"`
	EquipmentID  *uuid.UUID `json:"equipmentId"`
	Actor        *Actor     `json:"-"`
}

// SplitLicenseAssignmentDTO — разбиение одной свободной выдачи на несколько
// (склеенные в импорте люди в одной ячейке). Частей минимум две, у каждой —
// ровно один вид держателя; мест на часть — по одному.
type SplitLicenseAssignmentDTO struct {
	LicenseID    uuid.UUID            `json:"-" db:"license_id"`
	RealmID      uuid.UUID            `json:"-" db:"realm_id"`
	AssignmentID uuid.UUID            `json:"-" db:"id"`
	Parts        []LicenseHolderInput `json:"parts" binding:"required,min=2"`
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
	// SkipAutoRenew — не создавать авто-задачу для лицензий с автопродлением вендора.
	SkipAutoRenew bool       `json:"skipAutoRenew" db:"skip_auto_renew"`
	CreatedBy     *uuid.UUID `json:"createdBy" db:"created_by"`
	// Configured — строка настроек в БД существует (иначе отданы дефолты UI).
	Configured bool      `json:"configured" db:"-"`
	UpdatedAt  time.Time `json:"updatedAt" db:"updated_at"`
}

// LicenseTaskSettingsDTO — тело PUT настроек из UI. RealmID — из маршрута,
// CreatedBy проставляет сервис (автор первого сохранения).
type LicenseTaskSettingsDTO struct {
	Enabled       bool       `json:"enabled" db:"enabled"`
	DaysBefore    int        `json:"daysBefore" db:"days_before"`
	CategoryID    *uuid.UUID `json:"categoryId" db:"category_id"`
	Priority      string     `json:"priority" db:"priority"`
	Title         string     `json:"title" db:"title"`
	Description   string     `json:"description" db:"description"`
	SkipAutoRenew bool       `json:"skipAutoRenew" db:"skip_auto_renew"`
	CreatedBy     *uuid.UUID `json:"-" db:"created_by"`
	Actor         *Actor     `json:"-"`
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
	ID           uuid.UUID  `json:"id" db:"id"`
	RealmID      uuid.UUID  `json:"realmId" db:"realm_id"`
	LicenseID    uuid.UUID  `json:"licenseId" db:"license_id"`
	ExpiresAt    string     `json:"expiresAt" db:"expires_at"`
	TicketID     *uuid.UUID `json:"ticketId" db:"ticket_id"`
	TicketNumber *int       `json:"ticketNumber" db:"ticket_number"`
	TicketTitle  string     `json:"ticketTitle" db:"ticket_title"`
	TicketStatus string     `json:"ticketStatus" db:"ticket_status"`
	// Подписи связанной заявки для вкладки продления: исполнитель (ФИО),
	// группа и срок заявки — первый вопрос при виде открытой задачи.
	TicketAssigneeName string     `json:"ticketAssigneeName" db:"ticket_assignee_name"`
	TicketGroupName    string     `json:"ticketGroupName" db:"ticket_group_name"`
	TicketDueDate      *time.Time `json:"ticketDueDate" db:"ticket_due_date"`
	Source             string     `json:"source" db:"source"`
	CreatedBy          *uuid.UUID `json:"createdBy" db:"created_by"`
	CreatedAt          time.Time  `json:"createdAt" db:"created_at"`
}

// Источники задачи на продление.
const (
	LicenseRenewalAuto   = "auto"
	LicenseRenewalManual = "manual"
)

// LicenseExpiring — лицензия, попавшая в окно создания задачи на продление:
// кандидат обработки планировщиком (репозиторий → сервис).
type LicenseExpiring struct {
	LicenseID  uuid.UUID            `db:"license_id"`
	RealmID    uuid.UUID            `db:"realm_id"`
	Name       string               `db:"name"`
	Vendor     string               `db:"vendor"`
	ExpiresAt  time.Time            `db:"expires_at"`
	SiteID     *uuid.UUID           `db:"site_id"`
	SiteName   string               `db:"site_name"`
	TotalSeats int                  `db:"total_seats"`
	UsedSeats  int                  `db:"used_seats"`
	Settings   *LicenseTaskSettings `db:"-"`
}

// ManualLicenseRenewalDTO — ручной запуск задачи на продление из карточки.
type ManualLicenseRenewalDTO struct {
	LicenseID uuid.UUID `json:"-" db:"license_id"`
	RealmID   uuid.UUID `json:"-" db:"realm_id"`
	Actor     *Actor    `json:"-"`
}

// LogKeyRevealDTO — запись в журнал факта показа/копирования секрета
// (ключ/пароль) пользователем. Значение секрета в журнал не пишется —
// только имя поля и действие (revealed по умолчанию, copied).
type LogKeyRevealDTO struct {
	LicenseID uuid.UUID `json:"-" db:"license_id"`
	RealmID   uuid.UUID `json:"-" db:"realm_id"`
	Field     string    `json:"field" binding:"required"`
	Action    string    `json:"action"`
	Actor     *Actor    `json:"-"`
}
