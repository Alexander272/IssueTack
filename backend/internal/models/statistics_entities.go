package models

import (
	"github.com/google/uuid"
)

// StatCount — строка разреза: id (строковый ключ), name, count.
type StatCount struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// EquipmentStatItem — строка выборки единиц оборудования (сырая строка из БД,
// без вычислений сервиса: возраст и разрезы сервис формирует).
type EquipmentStatItem struct {
	ID             uuid.UUID  `json:"id"`
	Name           string     `json:"name"`
	Status         string     `json:"status"`
	TypeID         *uuid.UUID `json:"typeId"`
	TypeName       string     `json:"typeName"`
	SiteID         *uuid.UUID `json:"siteId"`
	SiteName       string     `json:"siteName"`
	Responsible    string     `json:"responsible"`
	CommissionedAt *string    `json:"commissionedAt"`
	WarrantyUntil  *string    `json:"warrantyUntil"`
	IsKit          bool       `json:"isKit"`
	// AgeBucket — корзина возраста (До 1 года | 1-3 года | 3-5 лет | Больше 5 лет | Не указан).
	// Заполняется сервисом для drill-down (dim=age).
	AgeBucket string `json:"ageBucket"`
	// SerialNumber/InventoryNumber — для строк drill-down модалки.
	SerialNumber    *string `json:"serialNumber"`
	InventoryNumber *string `json:"inventoryNumber"`
}

// EquipmentStatistics — ответ GET /api/statistics/equipment.
type EquipmentStatistics struct {
	Total                int         `json:"total"`
	ByStatus             []StatCount `json:"byStatus"`
	ByType               []StatCount `json:"byType"`
	BySite               []StatCount `json:"bySite"`
	ByResponsible        []StatCount `json:"byResponsible"`
	ByAge                []StatCount `json:"byAge"`
	WarrantySoon         int         `json:"warrantySoon"`
	WarrantyNotSpecified int         `json:"warrantyNotSpecified"`
}

// LicenseStatItem — строка выборки лицензий (сырая строка, статус и места
// сервис считает по today).
type LicenseStatItem struct {
	ID           uuid.UUID  `json:"id"`
	Name         string     `json:"name"`
	ExpiresAt    *string    `json:"expiresAt"`
	TermMonths   *int       `json:"termMonths"`
	TotalSeats   int        `json:"totalSeats"`
	UsedSeats    int        `json:"usedSeats"`
	CategoryID   *uuid.UUID `json:"categoryId"`
	CategoryName string     `json:"categoryName"`
	SiteID       *uuid.UUID `json:"siteId"`
	SiteName     string     `json:"siteName"`
	// Status — вычисленный через models.LicenseStatusOf (по today).
	Status string `json:"status"`
	// Vendor/Edition — для строк drill-down модалки.
	Vendor  string `json:"vendor"`
	Edition string `json:"edition"`
	// IsDefective — бракованная лицензия: в агрегатах не учитывается
	// (Total/места/прогноз), отдаётся только счётчиком Defective и
	// drill-down dim=status&id=defective.
	IsDefective bool `json:"isDefective"`
}

// LicenseStatistics — ответ GET /api/statistics/licenses.
type LicenseStatistics struct {
	Total      int `json:"total"`
	Expired    int `json:"expired"`
	Expiring30 int `json:"expiring30"`
	Expiring90 int `json:"expiring90"`
	Perpetual  int `json:"perpetual"`
	Pending    int `json:"pending"`
	// Defective — бракованные лицензии (не активируются); в Total и места
	// не входят, список — drill-down dim=status&id=defective.
	Defective  int             `json:"defective"`
	UsedSeats  int             `json:"usedSeats"`
	FreeSeats  int             `json:"freeSeats"`
	ByStatus   []StatCount     `json:"byStatus"`
	ByCategory []StatCount     `json:"byCategory"`
	BySite     []StatCount     `json:"bySite"`
	ByName     []StatCount     `json:"byName"`
	Forecast   []ForecastPoint `json:"forecast"`
}

// ForecastPoint — прогноз на один календарный месяц (12 месяцев, начиная с
// текущего). count — число лицензий с expires_at в этом месяце; в текущем
// месяце только не истёкшие (expires_at >= today).
type ForecastPoint struct {
	Month string `json:"month"` // YYYY-MM
	Count int    `json:"count"`
}

// EquipmentStatQuery — параметры GET /api/statistics/equipment.
type EquipmentStatQuery struct {
	RealmID uuid.UUID
	SiteID  *uuid.UUID `form:"siteId,parser=encoding.TextUnmarshaler" json:"-"`
}

// EquipmentStatListQuery — параметры GET /api/statistics/equipment/list.
type EquipmentStatListQuery struct {
	RealmID   uuid.UUID
	SiteID    *uuid.UUID `form:"siteId,parser=encoding.TextUnmarshaler" json:"-"`
	Dimension string     `form:"dim" binding:"required"`
	ID        string     `form:"id"`
	Limit     int        `form:"limit" binding:"omitempty,min=1,max=100"`
	Offset    int        `form:"offset" binding:"min=0"`
}

// LicenseStatQuery — параметры GET /api/statistics/licenses.
type LicenseStatQuery struct {
	RealmID uuid.UUID
	SiteID  *uuid.UUID `form:"siteId,parser=encoding.TextUnmarshaler" json:"-"`
}

// LicenseStatListQuery — параметры GET /api/statistics/licenses/list.
type LicenseStatListQuery struct {
	RealmID   uuid.UUID
	SiteID    *uuid.UUID `form:"siteId,parser=encoding.TextUnmarshaler" json:"-"`
	Dimension string     `form:"dim" binding:"required"`
	ID        string     `form:"id"`
	Limit     int        `form:"limit" binding:"omitempty,min=1,max=100"`
	Offset    int        `form:"offset" binding:"min=0"`
}
