package postgres

import (
	"context"
	"testing"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Флаг show_in_license_list: round-trip через CreateType/GetTypeByID/UpdateType
// и nil в DTO = «скрыто» (дефолт колонки false): в лицензионные списки тип
// попадает, только когда его явно включили.
func TestEquipmentTypesRepo_LicenseListVisibility(t *testing.T) {
	pool := itPool(t)
	ctx := context.Background()
	repo := NewEquipmentRepo(pool, NewTransactionRepo(pool))

	realmID := uuid.New()
	_, err := pool.Exec(ctx, `INSERT INTO realms (id, code, name) VALUES ($1, $2, $3)`,
		realmID, "type-vis-"+realmID.String()[:8], "Type Visibility Test Realm")
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM realms WHERE id = $1`, realmID) })

	hidden := false
	dto := &models.EquipmentTypeDTO{
		RealmID:           realmID,
		Name:              "Принтер",
		Kind:              models.EquipmentTypePeriphery,
		Unit:              models.EquipmentUnitPiece,
		ShowInLicenseList: &hidden,
	}
	require.NoError(t, repo.CreateType(ctx, dto))
	require.NotNil(t, dto.ID)

	got, err := repo.GetTypeByID(ctx, &models.GetEquipmentTypeByIdDTO{ID: *dto.ID, RealmID: realmID})
	require.NoError(t, err)
	assert.False(t, got.ShowInLicenseList)

	visible := true
	dto.ShowInLicenseList = &visible
	require.NoError(t, repo.UpdateType(ctx, dto))

	got, err = repo.GetTypeByID(ctx, &models.GetEquipmentTypeByIdDTO{ID: *dto.ID, RealmID: realmID})
	require.NoError(t, err)
	assert.True(t, got.ShowInLicenseList)

	// Не присланное поле обязано дать скрытый тип (дефолт колонки false).
	defaulted := &models.EquipmentTypeDTO{
		RealmID: realmID,
		Name:    "Ноутбук",
		Kind:    models.EquipmentTypeDevice,
		Unit:    models.EquipmentUnitPiece,
	}
	require.NoError(t, repo.CreateType(ctx, defaulted))

	got, err = repo.GetTypeByID(ctx, &models.GetEquipmentTypeByIdDTO{ID: *defaulted.ID, RealmID: realmID})
	require.NoError(t, err)
	assert.False(t, got.ShowInLicenseList)

	types, err := repo.GetTypes(ctx, &models.GetEquipmentTypesDTO{RealmID: realmID})
	require.NoError(t, err)
	assert.Len(t, types, 2)
}
