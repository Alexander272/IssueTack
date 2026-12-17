package postgres

import (
	"context"
	"testing"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Фильтр по держателям: сотрудники (HolderIDs) и устройства (EquipmentIDs) —
// отдельные измерения поповера, комбинируются по И (пересечение, а не объединение).
func TestLicenseRepo_HolderEquipmentFilter_IT(t *testing.T) {
	pool := itPool(t)
	ctx := context.Background()
	repo := NewLicenseRepo(pool, NewTransactionRepo(pool))

	realmID := uuid.New()
	_, err := pool.Exec(ctx, `INSERT INTO realms (id, code, name) VALUES ($1, $2, $3)`,
		realmID, "licfilt-"+realmID.String()[:8], "License Filter Test Realm")
	require.NoError(t, err)
	userID := uuid.New()
	_, err = pool.Exec(ctx, `INSERT INTO users (id, username, first_name, last_name) VALUES ($1, $2, 'Фильтр', 'Тестовый')`,
		userID, "licfilt-"+userID.String()[:8])
	require.NoError(t, err)
	// Второй сотрудник без выдач — в список держателей попадать не должен.
	otherUserID := uuid.New()
	_, err = pool.Exec(ctx, `INSERT INTO users (id, username, first_name, last_name) VALUES ($1, $2, 'Прочий', 'Безлицензионный')`,
		otherUserID, "licfilt2-"+otherUserID.String()[:8])
	require.NoError(t, err)
	siteID := uuid.New()
	_, err = pool.Exec(ctx, `INSERT INTO sites (id, name) VALUES ($1, 'Фильтр-Склад')`, siteID)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM realms WHERE id = $1`, realmID)
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, userID)
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, otherUserID)
		_, _ = pool.Exec(ctx, `DELETE FROM sites WHERE id = $1`, siteID)
	})

	equipmentID := uuid.New()
	_, err = pool.Exec(ctx, `INSERT INTO equipment (id, realm_id, name, site_id) VALUES ($1, $2, 'SRV-01', $3)`, equipmentID, realmID, siteID)
	require.NoError(t, err)
	// Устройство без выдачи лицензий — в список держателей попадать не должно.
	_, err = pool.Exec(ctx, `INSERT INTO equipment (id, realm_id, name, site_id) VALUES ($1, $2, 'SRV-02', $3)`, uuid.New(), realmID, siteID)
	require.NoError(t, err)

	create := func(name, key string) uuid.UUID {
		lic, err := repo.Create(ctx, nil, &models.LicenseDTO{
			RealmID: realmID, Name: name, LicenseKey: key, TotalSeats: 5,
		})
		require.NoError(t, err)
		return lic.ID
	}
	officeID := create("Office", "KEY-FILT-OFFICE")
	kaspID := create("Kaspersky", "KEY-FILT-KASP")

	actor := (*models.Actor)(nil)
	_, err = repo.Assign(ctx, nil, &models.AssignLicenseDTO{
		LicenseID: officeID, RealmID: realmID, HolderUserID: &userID, Seats: 1, Actor: actor,
	})
	require.NoError(t, err)
	_, err = repo.Assign(ctx, nil, &models.AssignLicenseDTO{
		LicenseID: kaspID, RealmID: realmID, EquipmentID: &equipmentID, Seats: 1, Actor: actor,
	})
	require.NoError(t, err)

	names := func(filter *models.LicenseFilter) []string {
		list, _, err := repo.Get(ctx, filter)
		require.NoError(t, err)
		got := make([]string, len(list))
		for i, item := range list {
			got[i] = item.Name
		}
		return got
	}

	assert.Equal(t, []string{"Kaspersky"}, names(&models.LicenseFilter{RealmID: realmID, EquipmentIDs: []uuid.UUID{equipmentID}}),
		"фильтр по устройству-держателю находит лицензию на оборудовании")
	assert.Equal(t, []string{"Office"}, names(&models.LicenseFilter{RealmID: realmID, HolderIDs: []uuid.UUID{userID}}),
		"фильтр по сотруднику по-прежнему работает")
	assert.Empty(t, names(&models.LicenseFilter{
		RealmID: realmID, HolderIDs: []uuid.UUID{userID}, EquipmentIDs: []uuid.UUID{equipmentID},
	}), "сотрудник и устройство вместе — пересечение по И, лицензии с обеими выдачами нет")
	assert.Len(t, names(&models.LicenseFilter{RealmID: realmID}), 2)

	holders, err := repo.GetHolders(ctx, &models.LicenseFilter{RealmID: realmID})
	require.NoError(t, err)
	require.Len(t, holders.Equipments, 1)
	assert.Equal(t, equipmentID, holders.Equipments[0].ID)
	assert.Equal(t, "SRV-01", holders.Equipments[0].Name)
	require.Len(t, holders.Users, 1)
	assert.Equal(t, userID, holders.Users[0].ID)
}
