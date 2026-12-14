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

// TestEquipmentService_ChangeStatus закрепляет границу ручной смены статуса:
// ChangeStatus пропускает только repair/reserved. Остальные статусы имеют
// собственные операции с правилами, и прямой SetStatus их обходил: пару
// in_stock/in_use ставит выдача/возврат, дефект заводит AddDefect (описание
// и дата), списание — WriteOff (только дефектную и только начальник области),
// out_of_stock ставит движение количества.
func TestEquipmentService_ChangeStatus(t *testing.T) {
	ctx := context.Background()
	realmID, typeID, actorID := uuid.New(), uuid.New(), uuid.New()

	cases := []struct {
		name      string
		current   *models.Equipment
		target    models.EquipmentStatus
		wantErr   error
		wantEvent models.EquipmentEventType
	}{
		{
			name:      "на складе — в ремонт можно",
			current:   &models.Equipment{Status: models.EquipmentStatusInStock},
			target:    models.EquipmentStatusRepair,
			wantEvent: models.EquipmentEventRepaired,
		},
		{
			name:      "в эксплуатации — в резерв можно",
			current:   &models.Equipment{Status: models.EquipmentStatusInUse},
			target:    models.EquipmentStatusReserved,
			wantEvent: models.EquipmentEventStatusChanged,
		},
		{
			name:    "пара на складе — отказ (выдача/возврат)",
			current: &models.Equipment{Status: models.EquipmentStatusInUse},
			target:  models.EquipmentStatusInStock,
			wantErr: models.ErrInvalidInput,
		},
		{
			name:    "пара в эксплуатации — отказ (выдача/возврат)",
			current: &models.Equipment{Status: models.EquipmentStatusInStock},
			target:  models.EquipmentStatusInUse,
			wantErr: models.ErrInvalidInput,
		},
		{
			name:    "дефект — отказ (AddDefect)",
			current: &models.Equipment{Status: models.EquipmentStatusInStock},
			target:  models.EquipmentStatusDefective,
			wantErr: models.ErrInvalidInput,
		},
		{
			name:    "списание — отказ (WriteOff)",
			current: &models.Equipment{Status: models.EquipmentStatusDefective},
			target:  models.EquipmentStatusWrittenOff,
			wantErr: models.ErrInvalidInput,
		},
		{
			name:    "закончился — отказ (движение количества)",
			current: &models.Equipment{Status: models.EquipmentStatusInStock},
			target:  models.EquipmentStatusOutOfStock,
			wantErr: models.ErrInvalidInput,
		},
		{
			name:    "списанную менять нельзя",
			current: &models.Equipment{Status: models.EquipmentStatusWrittenOff},
			target:  models.EquipmentStatusRepair,
			wantErr: models.ErrEquipmentWrittenOff,
		},
		{
			name:    "количественную позицию менять нельзя",
			current: &models.Equipment{Status: models.EquipmentStatusInStock, QuantityTracked: true},
			target:  models.EquipmentStatusRepair,
			wantErr: models.ErrEquipmentQuantityMode,
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			id := uuid.New()
			tt.current.ID = id
			tt.current.RealmID = realmID
			tt.current.TypeKind = models.EquipmentTypeDevice

			repo := &fakeEquipmentRepo{
				eqType: &models.EquipmentType{ID: typeID, RealmID: realmID, Kind: models.EquipmentTypeDevice},
				parent: tt.current,
			}
			svc := NewEquipmentService(&EquipmentDeps{Repo: repo, TxManager: &mocks.MockTransactionManager{}, Conf: testEquipmentConf(t)})

			_, err := svc.ChangeStatus(ctx, &models.ChangeStatusDTO{
				ID: id, RealmID: realmID, Status: tt.target,
				Actor: &models.Actor{ID: actorID},
			})

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.Empty(t, repo.statuses, "статус не должен меняться при отказе")
				assert.Empty(t, repo.events, "событие журнала при отказе не пишется")
				return
			}

			require.NoError(t, err)
			assert.Equal(t, []models.EquipmentStatus{tt.target}, repo.statuses)
			require.Len(t, repo.events, 1)
			event := repo.events[0]
			assert.Equal(t, tt.wantEvent, event.EventType)
			require.NotNil(t, event.UserID)
			assert.Equal(t, actorID, *event.UserID)

			var oldValue, newValue map[string]any
			require.NoError(t, json.Unmarshal(event.OldValue, &oldValue))
			require.NoError(t, json.Unmarshal(event.NewValue, &newValue))
			assert.Equal(t, string(tt.current.Status), oldValue["status"])
			assert.Equal(t, string(tt.target), newValue["status"])
		})
	}
}
