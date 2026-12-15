package equipment

import (
	"context"
	"testing"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/services/mocks"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func batchBaseDTO(realmID, typeID, actorID uuid.UUID) models.CreateEquipmentDTO {
	return models.CreateEquipmentDTO{EquipmentDTO: models.EquipmentDTO{
		RealmID: realmID, TypeID: &typeID, Name: "Системный блок",
		Status: models.EquipmentStatusInStock,
		Actor:  &models.Actor{ID: actorID},
	}}
}

// Пакетное создание по серийникам: дубль в списке — отказ по строке, остальные
// создаются (инвентарные номера присвоены сервером по порядку).
func TestEquipmentService_CreateBatchBySerials(t *testing.T) {
	ctx := context.Background()
	realmID, typeID, actorID := uuid.New(), uuid.New(), uuid.New()
	repo := &fakeEquipmentRepo{
		eqType: &models.EquipmentType{ID: typeID, RealmID: realmID, Kind: models.EquipmentTypeDevice},
	}
	svc := NewEquipmentService(&EquipmentDeps{Repo: repo, TxManager: &mocks.MockTransactionManager{}, Conf: testEquipmentConf(t)})

	result, err := svc.CreateBatch(ctx, &models.EquipmentBatchCreateDTO{
		CreateEquipmentDTO: batchBaseDTO(realmID, typeID, actorID),
		Serials:            []string{"SN-1", "SN-2", "SN-1"},
	})
	require.NoError(t, err)
	require.Len(t, result.Created, 2)
	assert.Equal(t, "SN-1", *result.Created[0].SerialNumber)
	assert.Equal(t, "SN-2", *result.Created[1].SerialNumber)
	require.Len(t, result.Failed, 1)
	assert.Equal(t, 2, result.Failed[0].Index)
	assert.Equal(t, "SN-1", result.Failed[0].Serial)
	assert.Contains(t, result.Failed[0].Error, "дублирующийся")
}

func TestEquipmentService_CreateBatchByCount(t *testing.T) {
	ctx := context.Background()
	realmID, typeID, actorID := uuid.New(), uuid.New(), uuid.New()
	repo := &fakeEquipmentRepo{
		eqType: &models.EquipmentType{ID: typeID, RealmID: realmID, Kind: models.EquipmentTypeDevice},
	}
	svc := NewEquipmentService(&EquipmentDeps{Repo: repo, TxManager: &mocks.MockTransactionManager{}, Conf: testEquipmentConf(t)})

	result, err := svc.CreateBatch(ctx, &models.EquipmentBatchCreateDTO{
		CreateEquipmentDTO: batchBaseDTO(realmID, typeID, actorID),
		Count:              2,
	})
	require.NoError(t, err)
	require.Len(t, result.Created, 2)
	assert.Nil(t, result.Created[0].SerialNumber)
	assert.Empty(t, result.Failed)
}

func TestEquipmentService_CreateBatchValidation(t *testing.T) {
	ctx := context.Background()
	realmID, typeID, actorID := uuid.New(), uuid.New(), uuid.New()

	svc := NewEquipmentService(&EquipmentDeps{
		Repo:      &fakeEquipmentRepo{eqType: &models.EquipmentType{ID: typeID, RealmID: realmID, Kind: models.EquipmentTypeDevice}},
		TxManager: &mocks.MockTransactionManager{},
		Conf:      testEquipmentConf(t),
	})

	// Ни серийников, ни количества.
	_, err := svc.CreateBatch(ctx, &models.EquipmentBatchCreateDTO{CreateEquipmentDTO: batchBaseDTO(realmID, typeID, actorID)})
	assert.ErrorIs(t, err, models.ErrInvalidInput)

	// Количественная позиция пачкой не создаётся.
	quantitySvc := NewEquipmentService(&EquipmentDeps{
		Repo: &fakeEquipmentRepo{eqType: &models.EquipmentType{
			ID: typeID, RealmID: realmID, Kind: models.EquipmentTypeConsumable, QuantityTracked: true,
		}},
		TxManager: &mocks.MockTransactionManager{},
		Conf:      testEquipmentConf(t),
	})
	_, err = quantitySvc.CreateBatch(ctx, &models.EquipmentBatchCreateDTO{
		CreateEquipmentDTO: batchBaseDTO(realmID, typeID, actorID),
		Serials:            []string{"SN-1"},
	})
	assert.ErrorIs(t, err, models.ErrInvalidInput)
}
