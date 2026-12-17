package postgres

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Интеграционный тест лицензий на реальной PostgreSQL (гейт TEST_DATABASE_URL):
// CRUD с ценой/датами, лимит мест под FOR UPDATE, окно авто-задачи и дедуп цикла.
func TestLicenseRepo_IT(t *testing.T) {
	pool := itPool(t)
	ctx := context.Background()
	repo := NewLicenseRepo(pool, NewTransactionRepo(pool))
	fixture := newItFixture()
	t.Cleanup(func() { fixture.cleanup(t, pool) })

	realmID := fixture.realm(ctx, pool)
	groupID := fixture.group(ctx, pool, realmID, "Группа лицензий")
	categoryID := fixture.category(ctx, pool, realmID, "Лицензии ПО", &groupID)

	expires := time.Now().UTC().AddDate(0, 0, 10).Format("2006-01-02")
	activation := time.Now().UTC().AddDate(0, 0, -5).Format("2006-01-02")
	created, err := repo.Create(ctx, nil, &models.LicenseDTO{
		RealmID: realmID, Name: "Office", Vendor: "MS", LicenseKey: "KEY-1", CardKey: "CARD-1",
		TotalSeats: 2, ExpiresAt: &expires, ActivationDate: &activation,
		Shop: "Softline", OrderNumber: "№42",
	})
	require.NoError(t, err)
	assert.Equal(t, "KEY-1", created.LicenseKey)
	assert.Equal(t, "CARD-1", created.CardKey)
	assert.Equal(t, "Softline", created.Shop)
	assert.Equal(t, "№42", created.OrderNumber)
	require.NotNil(t, created.ActivationDate)
	assert.Equal(t, activation, *created.ActivationDate)

	// Подсказки формы: distinct вендоры/версии реалма.
	_, err = repo.Create(ctx, nil, &models.LicenseDTO{
		RealmID: realmID, Name: "Windows", Vendor: "MS", Version: "Windows 11", LicenseKey: "KEY-2",
	})
	require.NoError(t, err)
	vendors, err := repo.GetVendors(ctx, realmID)
	require.NoError(t, err)
	assert.Equal(t, []string{"MS"}, vendors)
	versions, err := repo.GetVersions(ctx, realmID)
	require.NoError(t, err)
	assert.Equal(t, []string{"Windows 11"}, versions)
	// Магазины: общий с оборудованием справочник + уже встречавшиеся в лицензиях.
	shops, err := repo.GetShops(ctx, realmID)
	require.NoError(t, err)
	assert.Contains(t, shops, "Softline")

	// Две выдачи по месту — ок, третья превышает лимит. Actor не нужен:
	// assigned_by NULL допустим (FK на users), а случайный id в users нет.
	actor := (*models.Actor)(nil)
	for i := 0; i < 2; i++ {
		_, err := repo.Assign(ctx, nil, &models.AssignLicenseDTO{
			LicenseID: created.ID, RealmID: realmID, Seats: 1, Actor: actor,
			Holders:    []models.LicenseHolderInput{{HolderName: fmt.Sprintf("User %d", i)}},
			HolderName: fmt.Sprintf("User %d", i),
		})
		require.NoError(t, err)
	}
	_, err = repo.Assign(ctx, nil, &models.AssignLicenseDTO{
		LicenseID: created.ID, RealmID: realmID, Seats: 1, Actor: actor, HolderName: "Extra",
	})
	assert.ErrorIs(t, err, models.ErrLicenseSeatsExceeded)

	got, err := repo.GetByID(ctx, &models.GetLicenseByIdDTO{ID: created.ID, RealmID: realmID})
	require.NoError(t, err)
	assert.Equal(t, 2, got.UsedSeats)

	assignments, err := repo.GetAssignments(ctx, realmID, created.ID)
	require.NoError(t, err)
	require.Len(t, assignments, 2)
	require.NoError(t, repo.ReturnAssignment(ctx, nil, &models.ReturnLicenseDTO{
		AssignmentID: assignments[0].ID, RealmID: realmID,
	}))
	err = repo.ReturnAssignment(ctx, nil, &models.ReturnLicenseDTO{
		AssignmentID: assignments[0].ID, RealmID: realmID,
	})
	assert.ErrorIs(t, err, models.ErrLicenseAssignmentClosed)

	// Настройки и окно авто-задачи: лицензия попадает в expiring-кандидаты.
	settings := &models.LicenseTaskSettings{
		RealmID: realmID, Enabled: true, DaysBefore: 30, CategoryID: &categoryID,
	}
	require.NoError(t, repo.UpsertTaskSettings(ctx, nil, settings))
	stored, err := repo.GetTaskSettings(ctx, realmID)
	require.NoError(t, err)
	require.NotNil(t, stored)
	assert.True(t, stored.Configured)

	expiring, err := repo.GetExpiringLicenses(ctx)
	require.NoError(t, err)
	found := false
	for _, item := range expiring {
		if item.LicenseID == created.ID {
			found = true
			assert.Equal(t, categoryID, *item.Settings.CategoryID)
		}
	}
	assert.True(t, found, "лицензия в окне days_before должна быть кандидатом")

	// skip_auto_renew: лицензия с автопродлением вендора выпадает из кандидатов.
	_, err = repo.Update(ctx, nil, &models.LicenseDTO{
		ID: &created.ID, RealmID: realmID, Name: "Office", Vendor: "MS", LicenseKey: "KEY-1", CardKey: "CARD-1",
		TotalSeats: 2, ExpiresAt: &expires, ActivationDate: &activation,
		Shop: "Softline", OrderNumber: "№42", AutoRenew: true,
	})
	require.NoError(t, err)
	afterUpdate, err := repo.GetByID(ctx, &models.GetLicenseByIdDTO{ID: created.ID, RealmID: realmID})
	require.NoError(t, err)
	assert.Equal(t, "CARD-1", afterUpdate.CardKey)
	settings.SkipAutoRenew = true
	require.NoError(t, repo.UpsertTaskSettings(ctx, nil, settings))
	expiring, err = repo.GetExpiringLicenses(ctx)
	require.NoError(t, err)
	for _, item := range expiring {
		assert.NotEqual(t, created.ID, item.LicenseID, "автопродление + skip_auto_renew — не кандидат")
	}
	settings.SkipAutoRenew = false
	require.NoError(t, repo.UpsertTaskSettings(ctx, nil, settings))

	// Авто-цикл: первая строка вставляется, вторая — нет (уникальный индекс).
	task := &models.LicenseRenewalTask{
		ID: uuid.New(), RealmID: realmID, LicenseID: created.ID, ExpiresAt: expires,
		Source: models.LicenseRenewalAuto,
	}
	inserted, err := repo.CreateRenewalTask(ctx, nil, task)
	require.NoError(t, err)
	assert.True(t, inserted)
	dup := *task
	dup.ID = uuid.New()
	inserted, err = repo.CreateRenewalTask(ctx, nil, &dup)
	require.NoError(t, err)
	assert.False(t, inserted, "вторая авто-задача того же цикла запрещена индексом")

	// Подписи связанной заявки (исполнитель/группа/срок) приходят JOIN'ами.
	assigneeID := fixture.user(ctx, pool, "renewal-assignee-"+realmID.String()[:8])
	_, err = pool.Exec(ctx, `UPDATE users SET first_name = 'Иван', last_name = 'Тестов' WHERE id = $1`, assigneeID)
	require.NoError(t, err)
	ticketID := fixture.ticket(ctx, pool, realmID, groupID, assigneeID, assigneeID)
	due := time.Now().UTC().AddDate(0, 0, 3)
	_, err = pool.Exec(ctx, `UPDATE tickets SET assignee_id = $1, group_id = $2, due_date = $3 WHERE id = $4`,
		assigneeID, groupID, due, ticketID)
	require.NoError(t, err)
	require.NoError(t, repo.SetRenewalTaskTicket(ctx, nil, task.ID, ticketID))
	renewalTasks, err := repo.GetRenewalTasks(ctx, realmID, created.ID)
	require.NoError(t, err)
	require.Len(t, renewalTasks, 1)
	assert.Contains(t, renewalTasks[0].TicketAssigneeName, "Тестов")
	assert.Equal(t, "Группа лицензий", renewalTasks[0].TicketGroupName)
	require.NotNil(t, renewalTasks[0].TicketDueDate)
	assert.WithinDuration(t, due, *renewalTasks[0].TicketDueDate, time.Minute)

	// После строки цикла лицензия уходит из кандидатов.
	expiring, err = repo.GetExpiringLicenses(ctx)
	require.NoError(t, err)
	for _, item := range expiring {
		assert.NotEqual(t, created.ID, item.LicenseID)
	}

	// Перенос: одна открытая выдача (вторая возвращена выше) уходит новому
	// держателю, новая строка ссылается на прежнюю.
	transferred, err := repo.TransferAssignment(ctx, nil, &models.TransferLicenseDTO{
		AssignmentID: assignments[1].ID, RealmID: realmID, HolderName: "Новый держатель",
	})
	require.NoError(t, err)
	require.NotNil(t, transferred.TransferredFromID)
	assert.Equal(t, assignments[1].ID, *transferred.TransferredFromID)

	// История ключей: запись + выборка с именем автора.
	require.NoError(t, repo.CreateKeyHistory(ctx, nil, &models.LicenseKeyHistory{
		RealmID: realmID, LicenseID: created.ID, OldKey: "KEY-1", NewKey: "KEY-2",
	}))
	history, err := repo.GetKeyHistory(ctx, realmID, created.ID)
	require.NoError(t, err)
	require.Len(t, history, 1)
	assert.Equal(t, "KEY-1", history[0].OldKey)
	assert.Equal(t, "KEY-2", history[0].NewKey)

	// Поиск по держателю: свободное имя из открытой выдачи находит лицензию.
	searchByHolder := "Новый держатель"
	byHolder, _, err := repo.Get(ctx, &models.LicenseFilter{RealmID: realmID, Search: &searchByHolder})
	require.NoError(t, err)
	foundByHolder := false
	for _, item := range byHolder {
		if item.ID == created.ID {
			foundByHolder = true
		}
	}
	assert.True(t, foundByHolder, "поиск по имени держателя должен находить лицензию")

	// Статистика реалма.
	stats, err := repo.GetStats(ctx, &models.LicenseFilter{RealmID: realmID})
	require.NoError(t, err)
	assert.Equal(t, 2, stats.Total)
	assert.Equal(t, 1, stats.ExpiringSoon)
}

// TermMonths: колонка читается/пишется репозиторием, pending-статистика
// считает неактивированные отдельно от бессрочных.
func TestLicenseRepo_TermMonthsPending_IT(t *testing.T) {
	pool := itPool(t)
	ctx := context.Background()
	repo := NewLicenseRepo(pool, NewTransactionRepo(pool))

	realmID := uuid.New()
	_, err := pool.Exec(ctx, `INSERT INTO realms (id, code, name) VALUES ($1, $2, $3)`,
		realmID, "licterm-"+realmID.String()[:8], "License Term Test Realm")
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM realms WHERE id = $1`, realmID) })

	term := 12
	created, err := repo.Create(ctx, nil, &models.LicenseDTO{
		RealmID: realmID, Name: "Pending Office", LicenseKey: "KEY-PENDING-IT", TotalSeats: 1, TermMonths: &term,
	})
	require.NoError(t, err)
	require.NotNil(t, created.TermMonths)
	assert.Equal(t, 12, *created.TermMonths)
	assert.Nil(t, created.ExpiresAt)

	stats, err := repo.GetStats(ctx, &models.LicenseFilter{RealmID: realmID})
	require.NoError(t, err)
	assert.Equal(t, 1, stats.Pending)
	assert.Equal(t, 0, stats.Perpetual)

	pendingFilter := models.LicenseStatusPending
	list, _, err := repo.Get(ctx, &models.LicenseFilter{RealmID: realmID, Status: &pendingFilter})
	require.NoError(t, err)
	assert.Len(t, list, 1)
}

// Фасетная статистика: дефицит мест и перерасход считаются по множеству без
// самого фасета (поиск сужает множество, статус в фильтре статистики игнорируется).
func TestLicenseRepo_GetStatsFacets_IT(t *testing.T) {
	pool := itPool(t)
	ctx := context.Background()
	repo := NewLicenseRepo(pool, NewTransactionRepo(pool))

	realmID := uuid.New()
	_, err := pool.Exec(ctx, `INSERT INTO realms (id, code, name) VALUES ($1, $2, $3)`,
		realmID, "licstats-"+realmID.String()[:8], "License Stats Test Realm")
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM realms WHERE id = $1`, realmID) })

	actor := (*models.Actor)(nil)
	expiresSoon := time.Now().UTC().AddDate(0, 0, 10).Format("2006-01-02")
	mk := func(name, key, vendor string, total int, expiresAt *string) uuid.UUID {
		created, err := repo.Create(ctx, nil, &models.LicenseDTO{
			RealmID: realmID, Name: name, Vendor: vendor, LicenseKey: key, TotalSeats: total, ExpiresAt: expiresAt,
		})
		require.NoError(t, err)
		return created.ID
	}
	fullID := mk("StatsFull", "KEY-STATS-FULL", "Kaspersky", 1, &expiresSoon)
	overID := mk("StatsOver", "KEY-STATS-OVER", "MS", 2, &expiresSoon)
	freeID := mk("StatsFree", "KEY-STATS-FREE", "Kaspersky", 5, nil)

	// Держатель-пользователь перерасходной лицензии и площадка полной — для
	// проверок мультифильтров поповера (HolderIDs/SiteIDs).
	userID := uuid.New()
	_, err = pool.Exec(ctx, `INSERT INTO users (id, username, first_name, last_name) VALUES ($1, $2, 'Иван', 'Иванов')`,
		userID, "stats-"+realmID.String()[:8])
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, userID) })
	siteID := uuid.New()
	_, err = pool.Exec(ctx, `INSERT INTO sites (id, name) VALUES ($1, $2)`, siteID, "StatsSite")
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM sites WHERE id = $1`, siteID) })
	_, err = pool.Exec(ctx, fmt.Sprintf(`UPDATE %s SET site_id = $2 WHERE id = $1`, Tables.Licenses), fullID, siteID)
	require.NoError(t, err)
	_ = freeID

	assign := func(licenseID uuid.UUID, seats int) {
		_, err := repo.Assign(ctx, nil, &models.AssignLicenseDTO{
			LicenseID: licenseID, RealmID: realmID, Seats: seats, Actor: actor,
			Holders: []models.LicenseHolderInput{{HolderName: "Holder"}},
		})
		require.NoError(t, err)
	}
	assign(fullID, 1)
	// Репозиторный Assign пишет топ-левел поля DTO (Holders[] разворачивает сервис).
	_, err = repo.Assign(ctx, nil, &models.AssignLicenseDTO{
		LicenseID: overID, RealmID: realmID, Seats: 2, Actor: actor, HolderUserID: &userID,
	})
	require.NoError(t, err)
	// Перерасход — как легаси после урезания лимита: занято 2 при лимите 1.
	_, err = pool.Exec(ctx, fmt.Sprintf(`UPDATE %s SET total_seats = 1 WHERE id = $1`, Tables.Licenses), overID)
	require.NoError(t, err)

	stats, err := repo.GetStats(ctx, &models.LicenseFilter{RealmID: realmID})
	require.NoError(t, err)
	assert.Equal(t, 3, stats.Total)
	assert.Equal(t, 2, stats.NoFreeSeats, "полная и перерасходная лицензии — без свободных мест")
	assert.Equal(t, 1, stats.OverLimit)

	// Поиск сужает фасетное множество; статус игнорируется репозиторием.
	search := "StatsFull"
	expired := models.LicenseStatusExpired
	scoped, err := repo.GetStats(ctx, &models.LicenseFilter{RealmID: realmID, Search: &search, Status: &expired})
	require.NoError(t, err)
	assert.Equal(t, 1, scoped.Total)
	assert.Equal(t, 1, scoped.NoFreeSeats)
	assert.Equal(t, 0, scoped.OverLimit)

	// Фильтр списка noFreeSeats находит ровно дефицитную очередь.
	list, _, err := repo.Get(ctx, &models.LicenseFilter{RealmID: realmID, NoFreeSeats: true})
	require.NoError(t, err)
	assert.Len(t, list, 2)

	// Мультифильтры поповера: вендор, площадка, держатель, диапазон срока.
	byVendor, _, err := repo.Get(ctx, &models.LicenseFilter{RealmID: realmID, Vendors: []string{"kaspersky"}})
	require.NoError(t, err)
	assert.Len(t, byVendor, 2, "вендор — точное совпадение без учёта регистра")

	bySite, _, err := repo.Get(ctx, &models.LicenseFilter{RealmID: realmID, SiteIDs: []uuid.UUID{siteID}})
	require.NoError(t, err)
	assert.Len(t, bySite, 1)

	byHolder, _, err := repo.Get(ctx, &models.LicenseFilter{RealmID: realmID, HolderIDs: []uuid.UUID{userID}})
	require.NoError(t, err)
	assert.Len(t, byHolder, 1)

	from := time.Now().UTC().Format("2006-01-02")
	to := time.Now().UTC().AddDate(0, 0, 30).Format("2006-01-02")
	byExpiry, _, err := repo.Get(ctx, &models.LicenseFilter{RealmID: realmID, ExpiresFrom: &from, ExpiresTo: &to})
	require.NoError(t, err)
	assert.Len(t, byExpiry, 2, "бессрочная (NULL expires_at) в диапазон не попадает")

	// Фасетная статистика сужается и этими фильтрами (вендор Kaspersky: полная+свободная).
	vendorStats, err := repo.GetStats(ctx, &models.LicenseFilter{RealmID: realmID, Vendors: []string{"Kaspersky"}})
	require.NoError(t, err)
	assert.Equal(t, 2, vendorStats.Total)
	assert.Equal(t, 1, vendorStats.NoFreeSeats)
	assert.Equal(t, 0, vendorStats.OverLimit)
}

// Категории: CRUD справочника, ссылка у лицензии, фильтр по категориям,
// удаление категории обнуляет ссылку (FK SET NULL).
func TestLicenseRepo_Categories_IT(t *testing.T) {
	pool := itPool(t)
	ctx := context.Background()
	repo := NewLicenseRepo(pool, NewTransactionRepo(pool))

	realmID := uuid.New()
	_, err := pool.Exec(ctx, `INSERT INTO realms (id, code, name) VALUES ($1, $2, $3)`,
		realmID, "liccat-"+realmID.String()[:8], "License Category Test Realm")
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM realms WHERE id = $1`, realmID) })

	category, err := repo.CreateCategory(ctx, &models.LicenseCategoryDTO{RealmID: realmID, Name: "CAD/САПР"})
	require.NoError(t, err)
	assert.Equal(t, "CAD/САПР", category.Name)

	lic, err := repo.Create(ctx, nil, &models.LicenseDTO{
		RealmID: realmID, Name: "Компас-3D", LicenseKey: "KEY-CAT-IT", TotalSeats: 3, CategoryID: &category.ID,
	})
	require.NoError(t, err)
	assert.Equal(t, "CAD/САПР", lic.CategoryName)

	list, _, err := repo.Get(ctx, &models.LicenseFilter{RealmID: realmID, CategoryIDs: []uuid.UUID{category.ID}})
	require.NoError(t, err)
	assert.Len(t, list, 1)

	renamed, err := repo.UpdateCategory(ctx, &models.LicenseCategoryDTO{ID: &category.ID, RealmID: realmID, Name: "САПР"})
	require.NoError(t, err)
	assert.Equal(t, "САПР", renamed.Name)

	require.NoError(t, repo.DeleteCategory(ctx, realmID, category.ID))
	after, err := repo.GetByID(ctx, &models.GetLicenseByIdDTO{ID: lic.ID, RealmID: realmID})
	require.NoError(t, err)
	assert.Nil(t, after.CategoryID)
	assert.Equal(t, "", after.CategoryName)
}

// LinkHolder на живой БД: holder_name NOT NULL — привязка обязана ставить
// пустую строку, а не NULL (регресс с 23502 на проде).
func TestLicenseRepo_LinkHolder_IT(t *testing.T) {
	pool := itPool(t)
	ctx := context.Background()
	repo := NewLicenseRepo(pool, NewTransactionRepo(pool))

	realmID := uuid.New()
	_, err := pool.Exec(ctx, `INSERT INTO realms (id, code, name) VALUES ($1, $2, $3)`,
		realmID, "liclink-"+realmID.String()[:8], "License Link Test Realm")
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM realms WHERE id = $1`, realmID) })

	userID := uuid.New()
	_, err = pool.Exec(ctx, `INSERT INTO users (id, username, first_name, last_name) VALUES ($1, $2, 'Иван', 'Иванов')`,
		userID, "link-"+realmID.String()[:8])
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, userID) })

	created, err := repo.Create(ctx, nil, &models.LicenseDTO{
		RealmID: realmID, Name: "Office", LicenseKey: "KEY-LINK-IT", TotalSeats: 5,
	})
	require.NoError(t, err)

	assigned, err := repo.Assign(ctx, nil, &models.AssignLicenseDTO{
		LicenseID: created.ID, RealmID: realmID, Seats: 1,
		Holders:    []models.LicenseHolderInput{{HolderName: "Иванов И.И."}},
		HolderName: "Иванов И.И.",
	})
	require.NoError(t, err)

	require.NoError(t, repo.LinkHolder(ctx, nil, realmID, assigned.ID, &userID, nil))

	assignments, err := repo.GetAssignments(ctx, realmID, created.ID)
	require.NoError(t, err)
	require.Len(t, assignments, 1)
	require.NotNil(t, assignments[0].HolderUserID)
	assert.Equal(t, userID, *assignments[0].HolderUserID)
	assert.Empty(t, assignments[0].HolderName)
	assert.Equal(t, "Иванов Иван", assignments[0].HolderFullName)
}

// Открытые держатели в выборке реестра: подписи и типы параллельными массивами.
func TestLicenseRepo_OpenHolders_IT(t *testing.T) {
	pool := itPool(t)
	ctx := context.Background()
	repo := NewLicenseRepo(pool, NewTransactionRepo(pool))

	realmID := uuid.New()
	_, err := pool.Exec(ctx, `INSERT INTO realms (id, code, name) VALUES ($1, $2, $3)`,
		realmID, "licload-"+realmID.String()[:8], "License Holders Test Realm")
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM realms WHERE id = $1`, realmID) })

	created, err := repo.Create(ctx, nil, &models.LicenseDTO{
		RealmID: realmID, Name: "Office", LicenseKey: "KEY-HOLDERS-IT", TotalSeats: 5,
	})
	require.NoError(t, err)

	for _, name := range []string{"Свободный Первый", "Свободный Второй"} {
		_, err := repo.Assign(ctx, nil, &models.AssignLicenseDTO{
			LicenseID: created.ID, RealmID: realmID,
			Holders:    []models.LicenseHolderInput{{HolderName: name}},
			HolderName: name, Seats: 1,
		})
		require.NoError(t, err)
	}

	list, _, err := repo.Get(ctx, &models.LicenseFilter{RealmID: realmID})
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.ElementsMatch(t, []string{"Свободный Первый", "Свободный Второй"}, list[0].HoldersLabels)
	assert.Equal(t, []string{"free", "free"}, list[0].HoldersKinds)
	assert.Len(t, list[0].HoldersIDs, 2)
	for _, idStr := range list[0].HoldersIDs {
		assert.NotEqual(t, uuid.Nil.String(), idStr)
	}
	assert.Equal(t, []int{1, 1}, list[0].HoldersSeats)
}
