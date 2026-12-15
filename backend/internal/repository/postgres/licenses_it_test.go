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
		RealmID: realmID, Name: "Office", Vendor: "MS", LicenseKey: "KEY-1",
		TotalSeats: 2, ExpiresAt: &expires, ActivationDate: &activation,
		Shop: "Softline", OrderNumber: "№42",
	})
	require.NoError(t, err)
	assert.Equal(t, "KEY-1", created.LicenseKey)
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
		ID: &created.ID, RealmID: realmID, Name: "Office", Vendor: "MS", LicenseKey: "KEY-1",
		TotalSeats: 2, ExpiresAt: &expires, ActivationDate: &activation,
		Shop: "Softline", OrderNumber: "№42", AutoRenew: true,
	})
	require.NoError(t, err)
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
	stats, err := repo.GetStats(ctx, realmID)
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

	stats, err := repo.GetStats(ctx, realmID)
	require.NoError(t, err)
	assert.Equal(t, 1, stats.Pending)
	assert.Equal(t, 0, stats.Perpetual)

	pendingFilter := models.LicenseStatusPending
	list, _, err := repo.Get(ctx, &models.LicenseFilter{RealmID: realmID, Status: &pendingFilter})
	require.NoError(t, err)
	assert.Len(t, list, 1)
}
