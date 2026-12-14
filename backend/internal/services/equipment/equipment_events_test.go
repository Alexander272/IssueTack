package equipment

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/services/mocks"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestEquipmentService_CreateWritesCreatedEvent закрепляет: создание единицы
// пишет событие «создано» с автором операции и опознавательными полями снимка —
// без него в истории не было бы строки «поступил на склад».
func TestEquipmentService_CreateWritesCreatedEvent(t *testing.T) {
	ctx := context.Background()
	realmID, typeID, actorID := uuid.New(), uuid.New(), uuid.New()
	inventory := "INV-1003"

	repo := &fakeEquipmentRepo{
		eqType: &models.EquipmentType{ID: typeID, RealmID: realmID, Kind: models.EquipmentTypeDevice},
	}
	svc := NewEquipmentService(&EquipmentDeps{Repo: repo, TxManager: &mocks.MockTransactionManager{}, Conf: testEquipmentConf(t)})

	created, err := svc.Create(ctx, &models.CreateEquipmentDTO{EquipmentDTO: models.EquipmentDTO{
		RealmID: realmID, TypeID: &typeID, Name: "Принтер HP LaserJet",
		Status: models.EquipmentStatusInStock, InventoryNumber: &inventory,
		Actor: &models.Actor{ID: actorID},
	}})
	require.NoError(t, err)

	require.Len(t, repo.events, 1)
	event := repo.events[0]
	assert.Equal(t, models.EquipmentEventCreated, event.EventType)
	assert.Equal(t, created.ID, event.EquipmentID)
	require.NotNil(t, event.UserID)
	assert.Equal(t, actorID, *event.UserID)

	var snapshot map[string]any
	require.NoError(t, json.Unmarshal(event.NewValue, &snapshot))
	assert.Equal(t, "INV-1003", snapshot["inventoryNumber"])
	assert.Equal(t, "Принтер HP LaserJet", snapshot["name"])
}

// TestEquipmentService_UpdateWritesMovedEvent закрепляет: «перемещено» пишется
// только при смене площадки или локации. Форма редактирования присылает все поля
// целиком, поэтому без сравнения со состоянием до правки журнал засорялся бы
// перемещениями на каждом сохранении.
func TestEquipmentService_UpdateWritesMovedEvent(t *testing.T) {
	ctx := context.Background()
	realmID, typeID, actorID := uuid.New(), uuid.New(), uuid.New()
	oldSite, newSite := uuid.New(), uuid.New()
	oldLocationID, newOldSiteLocationID, newSiteLocationID := uuid.New(), uuid.New(), uuid.New()
	locations := newFakeSiteLocations()
	locations.add(oldSite, oldLocationID, "Главный офис, каб. 301")
	locations.add(oldSite, newOldSiteLocationID, "Сервисная зона")
	locations.add(newSite, newSiteLocationID, "Сервисная зона")

	cases := []struct {
		name         string
		siteID       *uuid.UUID
		locationID   *uuid.UUID
		locationName string
		wantEvents   int
	}{
		{name: "сменились площадка и локация", siteID: &newSite, locationID: &newSiteLocationID, locationName: "Сервисная зона", wantEvents: 1},
		{name: "сменилась только локация", siteID: &oldSite, locationID: &newOldSiteLocationID, locationName: "Сервисная зона", wantEvents: 1},
		{name: "ничего не изменилось", siteID: &oldSite, locationID: &oldLocationID, locationName: "Главный офис, каб. 301", wantEvents: 0},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			id := uuid.New()
			repo := &fakeEquipmentRepo{
				eqType: &models.EquipmentType{ID: typeID, RealmID: realmID, Kind: models.EquipmentTypeDevice},
				// Состояние до правки — то, с чем сравнивается перемещение.
				parent: &models.Equipment{
					ID: id, RealmID: realmID, TypeKind: models.EquipmentTypeDevice,
					SiteID: &oldSite, LocationID: &oldLocationID, LocationName: "Главный офис, каб. 301",
				},
				locations: locations,
			}
			svc := NewEquipmentService(&EquipmentDeps{
				Repo:      repo,
				TxManager: &mocks.MockTransactionManager{},
				Conf:      testEquipmentConf(t),
				Locations: locations,
			})

			_, err := svc.Update(ctx, &models.EquipmentDTO{
				ID: &id, RealmID: realmID, TypeID: &typeID, Name: "Принтер HP LaserJet",
				Status:     models.EquipmentStatusInUse,
				SiteID:     tt.siteID,
				LocationID: tt.locationID,
				Actor:      &models.Actor{ID: actorID},
			})
			require.NoError(t, err)
			require.Len(t, repo.events, tt.wantEvents)
			if tt.wantEvents == 0 {
				return
			}

			event := repo.events[0]
			assert.Equal(t, models.EquipmentEventMoved, event.EventType)
			assert.Equal(t, id, event.EquipmentID)
			require.NotNil(t, event.UserID)
			assert.Equal(t, actorID, *event.UserID)

			var oldValue, newValue map[string]any
			require.NoError(t, json.Unmarshal(event.OldValue, &oldValue))
			require.NoError(t, json.Unmarshal(event.NewValue, &newValue))
			assert.Equal(t, "Главный офис, каб. 301", oldValue["location"])
			assert.Equal(t, tt.locationName, newValue["location"])
			assert.Equal(t, tt.siteID.String(), newValue["siteId"])
		})
	}
}

// TestEquipmentService_UpdateWritesStatusChangedEvent закрепляет: смена
// выводимой пары in_stock/in_use правкой формы (держатель добавлен/снят)
// попадает в журнал событием status_changed. Раньше правка писала только
// moved, и целый класс изменений проходил мимо «Истории» единицы.
// Исключение — размещение по вводу в эксплуатацию: там факт уже записан
// событием assigned, status_changed дублировал бы его.
func TestEquipmentService_UpdateWritesStatusChangedEvent(t *testing.T) {
	ctx := context.Background()
	realmID, typeID, actorID, holderID, siteID := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	commissioned := "2026-01-15"

	cases := []struct {
		name      string
		stored    *models.Equipment
		dto       func(id uuid.UUID) *models.EquipmentDTO
		wantTypes []models.EquipmentEventType
		wantOld   models.EquipmentStatus
		wantNew   models.EquipmentStatus
		placed    bool
	}{
		{
			name:   "держатель добавлен — на складе в эксплуатацию",
			stored: &models.Equipment{Status: models.EquipmentStatusInStock},
			dto: func(id uuid.UUID) *models.EquipmentDTO {
				return &models.EquipmentDTO{
					ID: &id, RealmID: realmID, TypeID: &typeID, Name: "Сервер",
					Status: models.EquipmentStatusInStock, HolderUserID: &holderID,
					Actor: &models.Actor{ID: actorID},
				}
			},
			wantTypes: []models.EquipmentEventType{models.EquipmentEventStatusChanged},
			wantOld:   models.EquipmentStatusInStock,
			wantNew:   models.EquipmentStatusInUse,
		},
		{
			name:   "держатель снят — из эксплуатации на склад",
			stored: &models.Equipment{Status: models.EquipmentStatusInUse, HolderUserID: &holderID},
			dto: func(id uuid.UUID) *models.EquipmentDTO {
				return &models.EquipmentDTO{
					ID: &id, RealmID: realmID, TypeID: &typeID, Name: "Сервер",
					Status: models.EquipmentStatusInUse,
					Actor:  &models.Actor{ID: actorID},
				}
			},
			wantTypes: []models.EquipmentEventType{models.EquipmentEventStatusChanged},
			wantOld:   models.EquipmentStatusInUse,
			wantNew:   models.EquipmentStatusInStock,
		},
		{
			name:   "статус не изменился — журнала нет",
			stored: &models.Equipment{Status: models.EquipmentStatusInStock},
			dto: func(id uuid.UUID) *models.EquipmentDTO {
				return &models.EquipmentDTO{
					ID: &id, RealmID: realmID, TypeID: &typeID, Name: "Сервер (переименован)",
					Status: models.EquipmentStatusInStock,
					Actor:  &models.Actor{ID: actorID},
				}
			},
			wantTypes: nil,
		},
		{
			name:   "ввод в эксплуатацию — assigned без дублирующего status_changed",
			stored: &models.Equipment{Status: models.EquipmentStatusInStock},
			dto: func(id uuid.UUID) *models.EquipmentDTO {
				return &models.EquipmentDTO{
					ID: &id, RealmID: realmID, TypeID: &typeID, Name: "Сервер",
					Status: models.EquipmentStatusInStock, SiteID: &siteID,
					CommissionedAt: strPtr(commissioned),
					Actor:          &models.Actor{ID: actorID},
				}
			},
			// Перемещение на площадку тоже пишется (moved) — проверяем именно
			// отсутствие status_changed рядом с assigned.
			wantTypes: []models.EquipmentEventType{models.EquipmentEventAssigned, models.EquipmentEventMoved},
			placed:    true,
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			id := uuid.New()
			tt.stored.ID = id
			tt.stored.RealmID = realmID
			tt.stored.TypeKind = models.EquipmentTypeDevice

			repo := &fakeEquipmentRepo{
				eqType: &models.EquipmentType{ID: typeID, RealmID: realmID, Kind: models.EquipmentTypeDevice},
				parent: tt.stored,
			}
			svc := NewEquipmentService(&EquipmentDeps{Repo: repo, TxManager: &mocks.MockTransactionManager{}, Conf: testEquipmentConf(t)})

			_, err := svc.Update(ctx, tt.dto(id))
			require.NoError(t, err)

			gotTypes := make([]models.EquipmentEventType, 0, len(repo.events))
			for _, e := range repo.events {
				gotTypes = append(gotTypes, e.EventType)
			}
			if len(tt.wantTypes) == 0 {
				assert.Empty(t, gotTypes)
			} else {
				assert.Equal(t, tt.wantTypes, gotTypes)
			}
			if tt.placed {
				assert.NotContains(t, gotTypes, models.EquipmentEventStatusChanged,
					"размещение уже записано событием assigned")
			}
			if len(tt.wantTypes) == 0 {
				return
			}

			for _, e := range repo.events {
				if e.EventType != models.EquipmentEventStatusChanged {
					continue
				}
				assert.Equal(t, id, e.EquipmentID)
				require.NotNil(t, e.UserID)
				assert.Equal(t, actorID, *e.UserID)

				var oldValue, newValue map[string]any
				require.NoError(t, json.Unmarshal(e.OldValue, &oldValue))
				require.NoError(t, json.Unmarshal(e.NewValue, &newValue))
				assert.Equal(t, string(tt.wantOld), oldValue["status"])
				assert.Equal(t, string(tt.wantNew), newValue["status"])
			}
		})
	}
}
