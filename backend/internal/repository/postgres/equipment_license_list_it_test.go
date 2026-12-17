package postgres

import (
	"context"
	"testing"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// LicenseList-фильтр списка оборудования (селекты выдачи лицензий на сервере,
// вместо клиентского среза по первым 200 единицам): только типы с флагом
// show_in_license_list плюс единицы без типа (комплекты).
func TestEquipmentRepo_LicenseListFilter_IT(t *testing.T) {
	pool := itPool(t)
	ctx := context.Background()
	repo := NewEquipmentRepo(pool, NewTransactionRepo(pool))

	realmID := uuid.New()
	_, err := pool.Exec(ctx, `INSERT INTO realms (id, code, name) VALUES ($1, $2, $3)`,
		realmID, "liclist-"+realmID.String()[:8], "License List Test Realm")
	require.NoError(t, err)
	siteID := uuid.New()
	_, err = pool.Exec(ctx, `INSERT INTO sites (id, name) VALUES ($1, 'Лицензии-Склад')`, siteID)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM realms WHERE id = $1`, realmID)
		_, _ = pool.Exec(ctx, `DELETE FROM sites WHERE id = $1`, siteID)
	})

	flaggedType := uuid.New()
	unflaggedType := uuid.New()
	_, err = pool.Exec(ctx, `INSERT INTO equipment_types (id, realm_id, name, kind, show_in_license_list) VALUES ($1, $2, 'Сервер', 'device', true)`, flaggedType, realmID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO equipment_types (id, realm_id, name, kind) VALUES ($1, $2, 'Монитор', 'device')`, unflaggedType, realmID)
	require.NoError(t, err)

	insertUnit := func(name string, typeID *uuid.UUID, isKit bool) {
		_, err := pool.Exec(ctx, `INSERT INTO equipment (id, realm_id, name, type_id, site_id, is_kit) VALUES ($1, $2, $3, $4, $5, $6)`,
			uuid.New(), realmID, name, typeID, siteID, isKit)
		require.NoError(t, err)
	}
	insertUnit("ZN Server", &flaggedType, false)
	insertUnit("Monitor A", &unflaggedType, false)
	insertUnit("Kit B", nil, true)

	list, _, err := repo.Get(ctx, &models.EquipmentFilter{RealmID: realmID, LicenseList: true})
	require.NoError(t, err)
	names := make([]string, len(list))
	for i, unit := range list {
		names[i] = unit.Name
	}
	assert.ElementsMatch(t, []string{"ZN Server", "Kit B"}, names)

	all, _, err := repo.Get(ctx, &models.EquipmentFilter{RealmID: realmID})
	require.NoError(t, err)
	assert.Len(t, all, 3)
}
