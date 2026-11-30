package models

import (
	"time"

	"github.com/google/uuid"
)

type Site struct {
	ID             uuid.UUID `json:"id" db:"id"`
	Name           string    `json:"name" db:"name"`
	Address        string    `json:"address" db:"address"`
	IsArchived     bool      `json:"isArchived" db:"is_archived"`
	// IsHidden — площадка видна только в оборудовании и не предлагается в заявках.
	IsHidden       bool      `json:"isHidden" db:"is_hidden"`
	LocationsCount int       `json:"locationsCount" db:"locations_count"`
	CreatedAt      time.Time `json:"createdAt" db:"created_at"`
	UpdatedAt      time.Time `json:"updatedAt" db:"updated_at"`
}

type SiteShort struct {
	ID   uuid.UUID `json:"id" db:"id"`
	Name string    `json:"name" db:"name"`
}

type GetSiteByIdDTO struct {
	ID uuid.UUID `json:"id" db:"id"`
}

// GetSitesDTO — фильтры списка площадок.
type GetSitesDTO struct {
	// IncludeHidden — вернуть и скрытые площадки. По умолчанию скрытые площадки
	// не возвращаются: они видны только в оборудовании, не в заявках.
	IncludeHidden bool `json:"-" db:"-"`
}

type SiteDTO struct {
	ID       uuid.UUID `json:"id" db:"id"`
	Name     string    `json:"name" db:"name"`
	Address  string    `json:"address" db:"address"`
	IsHidden bool      `json:"isHidden" db:"is_hidden"`
}

type DelSiteDTO struct {
	ID uuid.UUID `json:"id" db:"id"`
}

type ArchiveSiteDTO struct {
	ID         uuid.UUID `json:"id"`
	IsArchived bool      `json:"isArchived"`
}

// SiteLocation — расположение внутри площадки (комната, стеллаж, склад).
type SiteLocation struct {
	ID         uuid.UUID `json:"id" db:"id"`
	SiteID     uuid.UUID `json:"siteId" db:"site_id"`
	Name       string    `json:"name" db:"name"`
	IsArchived bool      `json:"isArchived" db:"is_archived"`
	CreatedAt  time.Time `json:"createdAt" db:"created_at"`
	UpdatedAt  time.Time `json:"updatedAt" db:"updated_at"`
}

type GetSiteLocationsDTO struct {
	SiteID uuid.UUID `json:"siteId"`
}

type GetSiteLocationDTO struct {
	ID     uuid.UUID `json:"id"`
	SiteID uuid.UUID `json:"siteId"`
}

// SiteLocationDTO — создание/правка расположения в карточке площадки.
type SiteLocationDTO struct {
	ID     uuid.UUID `json:"id"`
	SiteID uuid.UUID `json:"siteId"`
	Name   string    `json:"name" binding:"required"`
}

type DelSiteLocationDTO struct {
	ID     uuid.UUID `json:"id"`
	SiteID uuid.UUID `json:"siteId"`
}

type ArchiveSiteLocationDTO struct {
	ID         uuid.UUID `json:"id"`
	SiteID     uuid.UUID `json:"siteId"`
	IsArchived bool      `json:"isArchived"`
}
