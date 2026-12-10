package equipment

import (
	"context"
	"fmt"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
)

// importRefs — справочники реалма, разрешённые один раз на весь файл: иначе на
// каждую строку шли бы запросы за типами, площадками и пользователями.
type importRefs struct {
	// types — типы оборудования по нормализованному названию.
	types map[string]*models.EquipmentType
	// sites — площадки по нормализованному названию.
	sites map[string]*models.Site
	// locations — расположения каждой площадки по нормализованному названию.
	// Неизвестное название — отказ строки, а не создание справочника на лету.
	locations map[uuid.UUID]map[string]*models.SiteLocation
	// holders — пользователи реалма для поиска получателя по ФИО/логину.
	holders *importHolderIndex
}

// loadRefs загружает справочники, нужные импорту.
func (s *EquipmentImportService) loadRefs(ctx context.Context, realmID uuid.UUID) (*importRefs, error) {
	refs := &importRefs{
		types:     map[string]*models.EquipmentType{},
		sites:     map[string]*models.Site{},
		locations: map[uuid.UUID]map[string]*models.SiteLocation{},
		holders:   newImportHolderIndex(),
	}

	types, err := s.equipment.GetTypes(ctx, &models.GetEquipmentTypesDTO{RealmID: realmID})
	if err != nil {
		return nil, fmt.Errorf("failed to get equipment types. error: %w", err)
	}
	for _, item := range types {
		key := normalizeImportText(item.Name)
		if key == "" {
			continue
		}
		if _, exists := refs.types[key]; !exists {
			refs.types[key] = item
		}
	}

	sites, err := s.sites.Get(ctx, &models.GetSitesDTO{IncludeHidden: true})
	if err != nil {
		return nil, fmt.Errorf("failed to get sites. error: %w", err)
	}
	for _, item := range sites {
		key := normalizeImportText(item.Name)
		if key == "" {
			continue
		}
		if _, exists := refs.sites[key]; !exists {
			refs.sites[key] = item
		}
	}

	// Расположения загружаются один раз на все площадки файла: в строке их
	// десятки, а справочник меняется редко.
	if s.locations != nil {
		for _, site := range sites {
			items, err := s.locations.GetBySite(ctx, site.ID, false)
			if err != nil {
				return nil, fmt.Errorf("failed to get site locations. error: %w", err)
			}
			byName := map[string]*models.SiteLocation{}
			for _, item := range items {
				key := normalizeImportText(item.Name)
				if key == "" {
					continue
				}
				if _, exists := byName[key]; !exists {
					byName[key] = item
				}
			}
			refs.locations[site.ID] = byName
		}
	}

	users, err := s.users.GetAll(ctx, &realmID)
	if err != nil {
		return nil, fmt.Errorf("failed to get users. error: %w", err)
	}
	for _, item := range users {
		refs.holders.add(item)
	}

	return refs, nil
}
