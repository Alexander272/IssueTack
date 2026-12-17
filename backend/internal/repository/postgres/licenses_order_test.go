package postgres

import (
	"context"
	"testing"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func strPtr(s string) *string { return &s }

func TestLicenseOrder(t *testing.T) {
	cases := []struct {
		name   string
		filter *models.LicenseFilter
		want   string
	}{
		{"по умолчанию — скоро истекающие первыми", &models.LicenseFilter{}, "l.expires_at ASC NULLS LAST, l.name ASC"},
		{"expiresAt_asc явно", &models.LicenseFilter{Sort: strPtr("expiresAt_asc")}, "l.expires_at ASC NULLS LAST, l.name ASC"},
		{"expiresAt_desc", &models.LicenseFilter{Sort: strPtr("expiresAt_desc")}, "l.expires_at DESC NULLS LAST, l.name ASC"},
		{"name без суффикса — ASC", &models.LicenseFilter{Sort: strPtr("name")}, "l.name ASC"},
		{"name_desc", &models.LicenseFilter{Sort: strPtr("name_desc")}, "l.name DESC"},
		{"purchaseDate_desc", &models.LicenseFilter{Sort: strPtr("purchaseDate_desc")}, "l.purchase_date DESC NULLS LAST, l.name ASC"},
		{"легаси purchase_desc", &models.LicenseFilter{Sort: strPtr("purchase_desc")}, "l.purchase_date DESC NULLS LAST, l.name ASC"},
		{"site_asc", &models.LicenseFilter{Sort: strPtr("site_asc")}, "s.name ASC NULLS LAST, l.name ASC"},
		{"seats_desc: безлимитные первыми", &models.LicenseFilter{Sort: strPtr("seats_desc")}, "(l.total_seats = 0) DESC, l.total_seats DESC, l.name ASC"},
		{"seats_asc: безлимитные последними", &models.LicenseFilter{Sort: strPtr("seats_asc")}, "(l.total_seats = 0) ASC, l.total_seats ASC, l.name ASC"},
		{"неизвестный ключ — дефолт", &models.LicenseFilter{Sort: strPtr("bogus")}, "l.expires_at ASC NULLS LAST, l.name ASC"},
		{"составная сортировка seats_desc,expiresAt_asc", &models.LicenseFilter{Sort: strPtr("seats_desc,expiresAt_asc")}, "(l.total_seats = 0) DESC, l.total_seats DESC, l.expires_at ASC NULLS LAST, l.name ASC"},
		{"дубль поля отбрасывается", &models.LicenseFilter{Sort: strPtr("name_asc,name_desc")}, "l.name ASC"},
		{"группировка по категориям — префикс", &models.LicenseFilter{GroupBy: strPtr("category")}, "cat.name ASC NULLS LAST, l.expires_at ASC NULLS LAST, l.name ASC"},
		{"группировка + сортировка по местам", &models.LicenseFilter{Sort: strPtr("seats_desc"), GroupBy: strPtr("category")}, "cat.name ASC NULLS LAST, (l.total_seats = 0) DESC, l.total_seats DESC, l.name ASC"},
		{"неизвестная группировка игнорируется", &models.LicenseFilter{GroupBy: strPtr("vendor")}, "l.expires_at ASC NULLS LAST, l.name ASC"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := licenseOrder(tc.filter); got != tc.want {
				t.Errorf("licenseOrder() = %q, want %q", got, tc.want)
			}
		})
	}
}

// Сортировка списка: seats_desc/seats_asc (безлимитные — первыми/последними)
// и группировка по категориям (категория по имени, без категории — последней,
// внутри группы — выбранная сортировка).
func TestLicenseRepo_SortAndGroup_IT(t *testing.T) {
	pool := itPool(t)
	ctx := context.Background()
	repo := NewLicenseRepo(pool, NewTransactionRepo(pool))

	realmID := uuid.New()
	_, err := pool.Exec(ctx, `INSERT INTO realms (id, code, name) VALUES ($1, $2, $3)`,
		realmID, "licsort-"+realmID.String()[:8], "License Sort Test Realm")
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM realms WHERE id = $1`, realmID) })

	avCategory, err := repo.CreateCategory(ctx, &models.LicenseCategoryDTO{RealmID: realmID, Name: "Антивирус"})
	require.NoError(t, err)
	officeCategory, err := repo.CreateCategory(ctx, &models.LicenseCategoryDTO{RealmID: realmID, Name: "Офисные"})
	require.NoError(t, err)

	create := func(name string, seats int, categoryID *uuid.UUID) {
		_, err := repo.Create(ctx, nil, &models.LicenseDTO{
			RealmID: realmID, Name: name, LicenseKey: "KEY-SORT-" + name, TotalSeats: seats, CategoryID: categoryID,
		})
		require.NoError(t, err)
	}
	create("Office Big", 100, &officeCategory.ID)
	create("Office Small", 5, &officeCategory.ID)
	create("AV Unlimited", 0, &avCategory.ID)
	create("NoCat", 50, nil)

	names := func(filter *models.LicenseFilter) []string {
		list, _, err := repo.Get(ctx, filter)
		require.NoError(t, err)
		got := make([]string, len(list))
		for i, item := range list {
			got[i] = item.Name
		}
		return got
	}

	assert.Equal(t,
		[]string{"AV Unlimited", "Office Big", "NoCat", "Office Small"},
		names(&models.LicenseFilter{RealmID: realmID, Sort: strPtr("seats_desc")}),
		"seats_desc: безлимитные первыми, дальше по убыванию мест",
	)
	assert.Equal(t,
		[]string{"Office Small", "NoCat", "Office Big", "AV Unlimited"},
		names(&models.LicenseFilter{RealmID: realmID, Sort: strPtr("seats_asc")}),
		"seats_asc: по возрастанию мест, безлимитные последними",
	)
	assert.Equal(t,
		[]string{"AV Unlimited", "Office Big", "Office Small", "NoCat"},
		names(&models.LicenseFilter{RealmID: realmID, Sort: strPtr("seats_desc"), GroupBy: strPtr("category")}),
		"groupBy=category: группы по имени категории, внутри — сортировка по местам, без категории — последней",
	)
	assert.Equal(t,
		[]string{"Office Small", "Office Big", "NoCat", "AV Unlimited"},
		names(&models.LicenseFilter{RealmID: realmID, Sort: strPtr("name_desc")}),
		"name_desc: по названию в обратном порядке",
	)
}
