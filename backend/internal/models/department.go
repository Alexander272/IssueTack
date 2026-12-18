package models

import (
	"time"

	"github.com/google/uuid"
)

// Department — отдел организации-заказчика внутри площадки (оргструктура;
// не путать с группами — зонами ответственности внутри ИТ-отдела).
// SiteID пуст — общий отдел без площадки.
type Department struct {
	ID       uuid.UUID  `json:"id" db:"id"`
	SiteID   *uuid.UUID `json:"siteId" db:"site_id"`
	SiteName string     `json:"siteName" db:"site_name"`
	Name     string     `json:"name" db:"name"`
	// Abbreviation — сокращение («ОП» для «Отдела продаж»): отделы в файлах и
	// поиске указываются то полным названием, то сокращением.
	Abbreviation string    `json:"abbreviation" db:"abbreviation"`
	CreatedAt    time.Time `json:"createdAt" db:"created_at"`
	UpdatedAt    time.Time `json:"updatedAt" db:"updated_at"`
}

// DepartmentDTO — создание/правка отдела.
type DepartmentDTO struct {
	ID           *uuid.UUID `json:"id" db:"id"`
	SiteID       *uuid.UUID `json:"siteId" db:"site_id"`
	Name         string     `json:"name" db:"name" binding:"required"`
	Abbreviation string     `json:"abbreviation" db:"abbreviation"`
}

// GetDepartmentsDTO — фильтр списка отделов по площадке.
type GetDepartmentsDTO struct {
	SiteID *uuid.UUID `form:"siteId,parser=encoding.TextUnmarshaler" json:"siteId" db:"site_id"`
}

type DelDepartmentDTO struct {
	ID uuid.UUID `json:"id" db:"id"`
}

// SetUserDepartmentDTO — назначение/сброс отдела пользователя.
type SetUserDepartmentDTO struct {
	UserID       uuid.UUID  `json:"-"`
	DepartmentID *uuid.UUID `json:"departmentId" db:"department_id"`
}

// BulkSetUserDepartmentDTO — массовое назначение (или сброс) отдела пользователям.
type BulkSetUserDepartmentDTO struct {
	UserIDs      []uuid.UUID `json:"userIds" binding:"required,min=1"`
	DepartmentID *uuid.UUID  `json:"departmentId" db:"department_id"`
}

// BulkSetUserDepartmentResult — итог массового назначения: сколько обновлено
// и id пропущенных (не найдены или площадка пользователя не совпадает с площадкой отдела).
type BulkSetUserDepartmentResult struct {
	Updated int         `json:"updated"`
	Skipped []uuid.UUID `json:"skipped"`
}

// UserDepartmentImportResult — итог импорта назначений отделов пользователям.
type UserDepartmentImportResult struct {
	Assigned           int                     `json:"assigned"`
	CreatedDepartments int                     `json:"createdDepartments"`
	Skipped            []UserDepartmentSkipRow `json:"skipped"`
}

// UserDepartmentSkipRow — пропущенная строка импорта с причиной.
type UserDepartmentSkipRow struct {
	Row    int    `json:"row"`
	Reason string `json:"reason"`
}
