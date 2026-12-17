package licenses

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type testDeps struct {
	svc        *LicenseService
	repo       *fakeLicenseRepo
	tickets    *fakeTicketCreator
	cats       *fakeCategories
	supervisor *fakeSupervisor
	policies   *fakePolicies
	logs       *fakeLogs
	realmID    uuid.UUID
	actorID    uuid.UUID
}

func newTestService() *testDeps {
	repo := newFakeLicenseRepo()
	tickets := &fakeTicketCreator{}
	cats := &fakeCategories{byID: map[uuid.UUID]*models.Category{}}
	supervisor := &fakeSupervisor{ok: true}
	policies := &fakePolicies{write: true}
	logs := &fakeLogs{}
	svc := NewLicenseService(&LicenseDeps{
		Repo:       repo,
		TxManager:  &fakeTxManager{repo: repo},
		Tickets:    tickets,
		Categories: cats,
		Users:      &fakeUsers{},
		Equipment:  &fakeEquipment{},
		Access:     supervisor,
		Policies:   policies,
		Logs:       logs,
	})
	return &testDeps{
		svc: svc, repo: repo, tickets: tickets, cats: cats,
		supervisor: supervisor, policies: policies, logs: logs,
		realmID: uuid.New(), actorID: uuid.New(),
	}
}

func (d *testDeps) actor() *models.Actor { return &models.Actor{ID: d.actorID, Name: "Tester"} }

func (d *testDeps) createLicense(t *testing.T, totalSeats int, expires *string) *models.License {
	t.Helper()
	created, err := d.svc.Create(context.Background(), &models.LicenseDTO{
		RealmID: d.realmID, Name: "Office", Vendor: "MS", LicenseKey: "SECRET-KEY", CardKey: "CARD-SECRET",
		TotalSeats: totalSeats, ExpiresAt: expires, Actor: d.actor(),
	})
	require.NoError(t, err)
	return created
}

func TestLicenseService_KeyMasking(t *testing.T) {
	d := newTestService()
	created := d.createLicense(t, 5, nil)

	// Без license:write ключ скрыт и в списке, и в карточке.
	d.policies.write = false
	byID, err := d.svc.GetByID(context.Background(), d.actorID, &models.GetLicenseByIdDTO{ID: created.ID, RealmID: d.realmID})
	require.NoError(t, err)
	assert.Empty(t, byID.LicenseKey)
	assert.True(t, byID.KeyMasked)
	assert.Empty(t, byID.CardKey)
	assert.True(t, byID.CardKeyMasked)

	list, _, err := d.svc.Get(context.Background(), d.actorID, &models.LicenseFilter{RealmID: d.realmID})
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.Empty(t, list[0].LicenseKey)
	assert.True(t, list[0].KeyMasked)
	assert.Empty(t, list[0].CardKey)
	assert.True(t, list[0].CardKeyMasked)

	// С license:write ключ виден.
	d.policies.write = true
	byID, err = d.svc.GetByID(context.Background(), d.actorID, &models.GetLicenseByIdDTO{ID: created.ID, RealmID: d.realmID})
	require.NoError(t, err)
	assert.Equal(t, "SECRET-KEY", byID.LicenseKey)
	assert.False(t, byID.KeyMasked)
	assert.Equal(t, "CARD-SECRET", byID.CardKey)
	assert.False(t, byID.CardKeyMasked)
}

func TestLicenseService_UpdatePreservesKeyWhenEmpty(t *testing.T) {
	d := newTestService()
	created := d.createLicense(t, 5, nil)

	_, err := d.svc.Update(context.Background(), &models.LicenseDTO{
		ID: &created.ID, RealmID: d.realmID, Name: "Office 2024", LicenseKey: "",
		TotalSeats: 5, Actor: d.actor(),
	})
	require.NoError(t, err)

	byID, err := d.svc.GetByID(context.Background(), d.actorID, &models.GetLicenseByIdDTO{ID: created.ID, RealmID: d.realmID})
	require.NoError(t, err)
	assert.Equal(t, "SECRET-KEY", byID.LicenseKey, "пустой ключ в форме — «не менять»")
	assert.Equal(t, "CARD-SECRET", byID.CardKey, "пустой ключ на карточке в форме — «не менять»")
}

func TestLicenseService_AssignMultiHoldersAndSeatLimit(t *testing.T) {
	d := newTestService()
	created := d.createLicense(t, 2, nil)
	user1, user2, user3 := uuid.New(), uuid.New(), uuid.New()

	// Пакетная выдача двум пользователям — ок.
	got, err := d.svc.Assign(context.Background(), &models.AssignLicenseDTO{
		LicenseID: created.ID, RealmID: d.realmID, Seats: 1, Actor: d.actor(),
		Holders: []models.LicenseHolderInput{{HolderUserID: &user1}, {HolderUserID: &user2}},
	})
	require.NoError(t, err)
	assert.Len(t, got, 2)

	// Третий — мест не хватает, и пакет откатывается целиком.
	_, err = d.svc.Assign(context.Background(), &models.AssignLicenseDTO{
		LicenseID: created.ID, RealmID: d.realmID, Seats: 1, Actor: d.actor(),
		Holders: []models.LicenseHolderInput{{HolderUserID: &user3}},
	})
	assert.ErrorIs(t, err, models.ErrLicenseSeatsExceeded)

	assignments, err := d.svc.GetAssignments(context.Background(), d.realmID, created.ID)
	require.NoError(t, err)
	assert.Len(t, assignments, 2, "откатившийся пакет не должен оставить строк")

	// Возврат одной выдачи освобождает место.
	require.NoError(t, d.svc.ReturnAssignment(context.Background(), &models.ReturnLicenseDTO{
		AssignmentID: got[0].ID, RealmID: d.realmID, Actor: d.actor(),
	}))

	// Журнал: возврат фиксирует актора и снапшот выдачи (не только assignmentId).
	var returnedLog *models.ActivityLogDTO
	for _, entry := range d.logs.entries {
		if entry.Action == "returned" {
			returnedLog = entry
		}
	}
	require.NotNil(t, returnedLog, "возврат обязан писать запись журнала")
	assert.Equal(t, d.actorID, returnedLog.ChangedBy)
	assert.NotEmpty(t, returnedLog.ChangedByName)
	require.NotNil(t, returnedLog.NewValues)
	var returnedSnap map[string]any
	require.NoError(t, json.Unmarshal(*returnedLog.NewValues, &returnedSnap))
	assert.Equal(t, got[0].ID.String(), returnedSnap["assignmentId"])
	assert.Contains(t, returnedSnap, "holder")
	assert.Contains(t, returnedSnap, "seats")
	assert.Contains(t, returnedSnap, "returnedAt")
	_, err = d.svc.Assign(context.Background(), &models.AssignLicenseDTO{
		LicenseID: created.ID, RealmID: d.realmID, Seats: 1, Actor: d.actor(),
		Holders: []models.LicenseHolderInput{{HolderUserID: &user3}},
	})
	require.NoError(t, err)

	// Повторный возврат закрытой выдачи — конфликт.
	err = d.svc.ReturnAssignment(context.Background(), &models.ReturnLicenseDTO{
		AssignmentID: got[0].ID, RealmID: d.realmID, Actor: d.actor(),
	})
	assert.ErrorIs(t, err, models.ErrLicenseAssignmentClosed)
}

func TestLicenseService_UpdateSeatsBelowUsedRejected(t *testing.T) {
	d := newTestService()
	created := d.createLicense(t, 5, nil)
	user := uuid.New()
	_, err := d.svc.Assign(context.Background(), &models.AssignLicenseDTO{
		LicenseID: created.ID, RealmID: d.realmID, Seats: 3, Actor: d.actor(),
		Holders: []models.LicenseHolderInput{{HolderUserID: &user}},
	})
	require.NoError(t, err)

	_, err = d.svc.Update(context.Background(), &models.LicenseDTO{
		ID: &created.ID, RealmID: d.realmID, Name: "Office", TotalSeats: 2, Actor: d.actor(),
	})
	assert.ErrorIs(t, err, models.ErrLicenseSeatsExceeded)
}

func (d *testDeps) addCategory() uuid.UUID {
	id := uuid.New()
	d.cats.byID[id] = &models.Category{ID: id, RealmID: d.realmID, GroupID: uuid.New(), Name: "Лицензии ПО"}
	return id
}

func TestLicenseService_TaskSettingsSupervisorAndCategory(t *testing.T) {
	d := newTestService()
	categoryID := d.addCategory()
	otherRealmCategory := uuid.New()
	d.cats.byID[otherRealmCategory] = &models.Category{ID: otherRealmCategory, RealmID: uuid.New(), GroupID: uuid.New()}

	// Не начальник области — отказ и на чтение, и на запись.
	d.supervisor.ok = false
	_, err := d.svc.GetTaskSettings(context.Background(), d.actorID, d.realmID)
	assert.ErrorIs(t, err, models.ErrPermissionDenied)
	d.supervisor.ok = true

	// Категория чужого реалма — невалидно.
	_, err = d.svc.SaveTaskSettings(context.Background(), d.actorID, d.realmID, &models.LicenseTaskSettingsDTO{
		Enabled: true, DaysBefore: 30, CategoryID: &otherRealmCategory,
	})
	assert.ErrorIs(t, err, models.ErrInvalidInput)

	// Первое сохранение фиксирует автора правила; второе (другим) его сохраняет.
	saved, err := d.svc.SaveTaskSettings(context.Background(), d.actorID, d.realmID, &models.LicenseTaskSettingsDTO{
		Enabled: true, DaysBefore: 14, CategoryID: &categoryID, Priority: "high", SkipAutoRenew: true, Actor: d.actor(),
	})
	require.NoError(t, err)
	require.NotNil(t, saved.CreatedBy)
	assert.Equal(t, d.actorID, *saved.CreatedBy)
	assert.True(t, saved.SkipAutoRenew)

	otherActor := uuid.New()
	saved, err = d.svc.SaveTaskSettings(context.Background(), otherActor, d.realmID, &models.LicenseTaskSettingsDTO{
		Enabled: true, DaysBefore: 7, CategoryID: &categoryID, Actor: &models.Actor{ID: otherActor},
	})
	require.NoError(t, err)
	assert.Equal(t, d.actorID, *saved.CreatedBy, "автор правила сохраняется при повторных правках")
	assert.Equal(t, 7, saved.DaysBefore)
}

func (d *testDeps) expiringFixture(t *testing.T) (*models.License, uuid.UUID, *models.LicenseTaskSettings) {
	t.Helper()
	categoryID := d.addCategory()
	expires := "2027-01-15"
	license := d.createLicense(t, 5, &expires)
	settings := &models.LicenseTaskSettings{
		RealmID: d.realmID, Enabled: true, DaysBefore: 30, CategoryID: &categoryID,
		CreatedBy: &d.actorID, Configured: true,
	}
	expTime, err := time.Parse("2006-01-02", expires)
	require.NoError(t, err)
	d.repo.expiring = []*models.LicenseExpiring{{
		LicenseID: license.ID, RealmID: d.realmID, Name: license.Name, Vendor: license.Vendor,
		ExpiresAt: expTime, TotalSeats: 5, UsedSeats: 0, Settings: settings,
	}}
	return license, categoryID, settings
}

func TestLicenseService_ProcessExpiringOncePerCycle(t *testing.T) {
	d := newTestService()
	license, _, settings := d.expiringFixture(t)
	settings.Title = "Обновить {license} ({seats}) за {daysLeft} дн."
	settings.Description = "Действует до {expiresAt}, площадка {site}"

	require.NoError(t, d.svc.ProcessExpiring(context.Background()))
	require.Len(t, d.tickets.created, 1)
	ticket := d.tickets.created[0]
	assert.Equal(t, &license.ID, ticket.LicenseID)
	require.NotNil(t, ticket.DueDate)
	assert.Equal(t, "2027-01-15", ticket.DueDate.Format("2006-01-02"), "срок задачи — дата истечения лицензии")
	assert.Nil(t, ticket.AssigneeID, "исполнитель — из категории (autoAssign), не автор правила")
	assert.Equal(t, "Обновить Office (0/5) за 30 дн.", ticket.Title)
	assert.Contains(t, ticket.Description, "Действует до 15.01.2027")

	// Повторный прогон того же цикла — без новой заявки.
	require.NoError(t, d.svc.ProcessExpiring(context.Background()))
	assert.Len(t, d.tickets.created, 1)

	// Закрыли заявку без продления: авто-джоб всё равно молчит (вариант A).
	d.repo.ticketStatuses[*ticket.ID] = "closed"
	require.NoError(t, d.svc.ProcessExpiring(context.Background()))
	assert.Len(t, d.tickets.created, 1)
}

// Держатели в тексте задачи — только через токен {holders} там, где его
// поставили в шаблоне; без токена список сам не дописывается.
func TestLicenseService_RenewalTemplateHolders(t *testing.T) {
	addHolder := func(d *testDeps, licenseID uuid.UUID) {
		id := uuid.New()
		d.repo.assignments[id] = &models.LicenseAssignment{
			ID: id, RealmID: d.realmID, LicenseID: licenseID, HolderFullName: "Иванов Иван", Seats: 1,
		}
	}

	d := newTestService()
	license, _, settings := d.expiringFixture(t)
	settings.Description = "Лицензия {license}\nВыдана: {holders}"
	addHolder(d, license.ID)
	require.NoError(t, d.svc.ProcessExpiring(context.Background()))
	require.Len(t, d.tickets.created, 1)
	assert.Equal(t, "Лицензия Office\nВыдана: Иванов Иван", d.tickets.created[0].Description)

	d = newTestService()
	license, _, settings = d.expiringFixture(t)
	settings.Description = "Действует до {expiresAt}"
	addHolder(d, license.ID)
	require.NoError(t, d.svc.ProcessExpiring(context.Background()))
	require.Len(t, d.tickets.created, 1)
	assert.Equal(t, "Действует до 15.01.2027", d.tickets.created[0].Description,
		"без токена {holders} список держателей не дописывается")
}

func TestLicenseService_ManualRun(t *testing.T) {
	d := newTestService()
	categoryID := d.addCategory()
	expires := "2027-01-15"
	license := d.createLicense(t, 5, &expires)

	// Настройки не заведены — ручной запуск отказывает внятной ошибкой.
	err := d.svc.ManualRun(context.Background(), &models.ManualLicenseRenewalDTO{
		LicenseID: license.ID, RealmID: d.realmID, Actor: d.actor(),
	})
	assert.ErrorIs(t, err, models.ErrLicenseTaskNotConfigured)

	_, err = d.svc.SaveTaskSettings(context.Background(), d.actorID, d.realmID, &models.LicenseTaskSettingsDTO{
		Enabled: true, DaysBefore: 30, CategoryID: &categoryID, Actor: d.actor(),
	})
	require.NoError(t, err)

	err = d.svc.ManualRun(context.Background(), &models.ManualLicenseRenewalDTO{
		LicenseID: license.ID, RealmID: d.realmID, Actor: d.actor(),
	})
	require.NoError(t, err)
	require.Len(t, d.tickets.created, 1)
	assert.Equal(t, d.actorID, d.tickets.created[0].CreatorID, "ручной запуск — автор заявки нажавший")

	// Открытая задача есть — вторая запрещена.
	err = d.svc.ManualRun(context.Background(), &models.ManualLicenseRenewalDTO{
		LicenseID: license.ID, RealmID: d.realmID, Actor: d.actor(),
	})
	assert.ErrorIs(t, err, models.ErrLicenseRenewalOpen)

	// Закрыли без продления — ручная кнопка снова доступна (вариант A).
	d.repo.ticketStatuses[*d.tickets.created[0].ID] = "closed"
	err = d.svc.ManualRun(context.Background(), &models.ManualLicenseRenewalDTO{
		LicenseID: license.ID, RealmID: d.realmID, Actor: d.actor(),
	})
	require.NoError(t, err)
	assert.Len(t, d.tickets.created, 2)
}

func TestLicenseService_KeyHistoryAndPasswordMasking(t *testing.T) {
	d := newTestService()
	created, err := d.svc.Create(context.Background(), &models.LicenseDTO{
		RealmID: d.realmID, Name: "Windows 11", LicenseKey: "OLD-KEY", Password: "secret-pass",
		Login: "user@corp.local", ExternalID: "LIC-123", Edition: "Home & Business", Version: "Office 2021",
		TotalSeats: 1, Actor: d.actor(),
	})
	require.NoError(t, err)

	// Без license:write скрыты и ключ, и пароль; логин и прочие поля видны.
	d.policies.write = false
	byID, err := d.svc.GetByID(context.Background(), d.actorID, &models.GetLicenseByIdDTO{ID: created.ID, RealmID: d.realmID})
	require.NoError(t, err)
	assert.Empty(t, byID.Password)
	assert.True(t, byID.PasswordMasked)
	assert.Equal(t, "user@corp.local", byID.Login)
	assert.Equal(t, "LIC-123", byID.ExternalID)

	// Продление со сменой ключа: прежний ключ уходит в историю.
	d.policies.write = true
	_, err = d.svc.Update(context.Background(), &models.LicenseDTO{
		ID: &created.ID, RealmID: d.realmID, Name: "Windows 11", LicenseKey: "NEW-KEY",
		Password: "", TotalSeats: 1, Actor: d.actor(),
	})
	require.NoError(t, err)

	history, err := d.svc.GetKeyHistory(context.Background(), d.actorID, d.realmID, created.ID)
	require.NoError(t, err)
	require.Len(t, history, 1)
	assert.Equal(t, "OLD-KEY", history[0].OldKey)
	assert.Equal(t, "NEW-KEY", history[0].NewKey)
	require.NotNil(t, history[0].Reason)
	assert.Equal(t, "Продление", *history[0].Reason, "без причины из формы — текущая фиксированная")

	// Пустой пароль при правке не сбрасывает сохранённый.
	byID, err = d.svc.GetByID(context.Background(), d.actorID, &models.GetLicenseByIdDTO{ID: created.ID, RealmID: d.realmID})
	require.NoError(t, err)
	assert.Equal(t, "secret-pass", byID.Password)

	// Без права на запись история тоже маскируется.
	d.policies.write = false
	history, err = d.svc.GetKeyHistory(context.Background(), d.actorID, d.realmID, created.ID)
	require.NoError(t, err)
	require.Len(t, history, 1)
	assert.Equal(t, maskedKeyPlaceholder, history[0].OldKey)
	assert.Equal(t, maskedKeyPlaceholder, history[0].NewKey)
}

// Срок от активации: ExpiresAt пересчитывает сервис; без активации лицензия
// остаётся неактивированной (ExpiresAt пуст), срок при этом хранится.
func TestAttachHolderRefs(t *testing.T) {
	l := &models.License{
		HoldersLabels: []string{"Иванов Иван", "SRV-01"},
		HoldersKinds:  []string{"employee", "device"},
	}
	attachHolderRefs(l)
	require.Len(t, l.Holders, 2)
	assert.Equal(t, "Иванов Иван", l.Holders[0].Label)
	assert.Equal(t, "employee", l.Holders[0].Kind)
	assert.Equal(t, "device", l.Holders[1].Kind)

	empty := &models.License{}
	attachHolderRefs(empty)
	assert.NotNil(t, empty.Holders, "пустой список — [], не null (инвариант API)")
	assert.Empty(t, empty.Holders)
}

func TestLicenseService_TermMonths(t *testing.T) {
	d := newTestService()
	term := 12
	activation := "2026-01-15"
	bogusExpiry := "2035-01-01"
	created, err := d.svc.Create(context.Background(), &models.LicenseDTO{
		RealmID: d.realmID, Name: "Office", LicenseKey: "KEY-TERM", TotalSeats: 1,
		ActivationDate: &activation, TermMonths: &term, ExpiresAt: &bogusExpiry, Actor: d.actor(),
	})
	require.NoError(t, err)
	require.NotNil(t, created.ExpiresAt)
	assert.Equal(t, "2027-01-15", *created.ExpiresAt, "срок перекрывает клиентскую дату")
	require.NotNil(t, created.TermMonths)
	assert.Equal(t, 12, *created.TermMonths)

	// Без активации: срок сохранён, даты окончания нет.
	pending, err := d.svc.Create(context.Background(), &models.LicenseDTO{
		RealmID: d.realmID, Name: "Pending", LicenseKey: "KEY-PENDING", TotalSeats: 1,
		TermMonths: &term, Actor: d.actor(),
	})
	require.NoError(t, err)
	assert.Nil(t, pending.ExpiresAt)
	require.NotNil(t, pending.TermMonths)

	// Сдвиг активации при правке (TermMonths не прислан — прежний сохраняется)
	// пересчитывает срок.
	newActivation := "2026-03-01"
	updated, err := d.svc.Update(context.Background(), &models.LicenseDTO{
		ID: &created.ID, RealmID: d.realmID, Name: "Office", LicenseKey: "KEY-TERM", TotalSeats: 1,
		ActivationDate: &newActivation, Actor: d.actor(),
	})
	require.NoError(t, err)
	require.NotNil(t, updated.ExpiresAt)
	assert.Equal(t, "2027-03-01", *updated.ExpiresAt)
}

// LinkHolder/SplitAssignment: свободная выдача из импорта приводится к
// сотруднику или разбивается на людей; уже привязанные и закрытые — отказ.
func TestLicenseService_LinkAndSplitFreeHolder(t *testing.T) {
	d := newTestService()
	license := d.createLicense(t, 5, nil)

	assignFree := func(name string) *models.LicenseAssignment {
		t.Helper()
		created, err := d.svc.Assign(context.Background(), &models.AssignLicenseDTO{
			LicenseID: license.ID, RealmID: d.realmID, Seats: 1, Actor: d.actor(),
			Holders: []models.LicenseHolderInput{{HolderName: name}},
		})
		require.NoError(t, err)
		require.Len(t, created, 1)
		return created[0]
	}

	// Привязка свободного имени к сотруднику очищает имя.
	free := assignFree("Холкина ИВ")
	userID := uuid.New()
	require.NoError(t, d.svc.LinkHolder(context.Background(), &models.LinkLicenseHolderDTO{
		LicenseID: license.ID, RealmID: d.realmID, AssignmentID: free.ID, HolderUserID: &userID, Actor: d.actor(),
	}))

	// Журнал привязки фиксирует вид связи — фронт формулирует «связал с сотрудником/оборудованием» точно.
	var linkLog *models.ActivityLogDTO
	for _, entry := range d.logs.entries {
		if entry.Action == "holder_linked" {
			linkLog = entry
		}
	}
	require.NotNil(t, linkLog)
	require.NotNil(t, linkLog.NewValues)
	var linkSnap map[string]any
	require.NoError(t, json.Unmarshal(*linkLog.NewValues, &linkSnap))
	assert.Equal(t, "employee", linkSnap["kind"])
	assignments, err := d.svc.GetAssignments(context.Background(), d.realmID, license.ID)
	require.NoError(t, err)
	require.Len(t, assignments, 1)
	assert.Equal(t, userID, *assignments[0].HolderUserID)
	assert.Empty(t, assignments[0].HolderName)

	// Повторная привязка уже связанной выдачи — отказ.
	assert.ErrorIs(t, d.svc.LinkHolder(context.Background(), &models.LinkLicenseHolderDTO{
		LicenseID: license.ID, RealmID: d.realmID, AssignmentID: free.ID, HolderUserID: &userID, Actor: d.actor(),
	}), models.ErrInvalidInput)

	// Разбиение склеенного свободного имени на двух людей.
	mega := assignFree("Кононец В.А. Маркова М.Д.")
	created, err := d.svc.SplitAssignment(context.Background(), &models.SplitLicenseAssignmentDTO{
		LicenseID: license.ID, RealmID: d.realmID, AssignmentID: mega.ID, Actor: d.actor(),
		Parts: []models.LicenseHolderInput{{HolderName: "Кононец В.А."}, {HolderName: "Маркова М.Д."}},
	})
	require.NoError(t, err)
	assert.Len(t, created, 2)
	assignments, err = d.svc.GetAssignments(context.Background(), d.realmID, license.ID)
	require.NoError(t, err)
	assert.Len(t, assignments, 3, "оригинал заменён двумя частями, привязанная выдача на месте")
}

// Категории: ведёт только начальник реалма; имя уникально без учёта регистра;
// лицензия с несуществующей категорией — отказ входа.
func TestLicenseService_CategoriesSupervisorOnly(t *testing.T) {
	d := newTestService()

	d.supervisor.ok = false
	_, err := d.svc.CreateCategory(context.Background(), d.actorID, &models.LicenseCategoryDTO{RealmID: d.realmID, Name: "CAD/САПР"})
	assert.ErrorIs(t, err, models.ErrPermissionDenied)

	d.supervisor.ok = true
	created, err := d.svc.CreateCategory(context.Background(), d.actorID, &models.LicenseCategoryDTO{RealmID: d.realmID, Name: "CAD/САПР"})
	require.NoError(t, err)

	_, err = d.svc.CreateCategory(context.Background(), d.actorID, &models.LicenseCategoryDTO{RealmID: d.realmID, Name: "cad/сапр"})
	assert.ErrorIs(t, err, models.ErrInvalidInput, "имя категории уникально без учёта регистра")

	list, err := d.svc.GetCategories(context.Background(), d.realmID)
	require.NoError(t, err)
	require.Len(t, list, 1)

	bogus := uuid.New()
	_, err = d.svc.Create(context.Background(), &models.LicenseDTO{Name: "Compass", RealmID: d.realmID, CategoryID: &bogus, TotalSeats: 1})
	assert.ErrorIs(t, err, models.ErrInvalidInput)

	lic, err := d.svc.Create(context.Background(), &models.LicenseDTO{Name: "Compass", RealmID: d.realmID, CategoryID: &created.ID, TotalSeats: 1})
	require.NoError(t, err)
	assert.Equal(t, "CAD/САПР", lic.CategoryName)

	renamed, err := d.svc.UpdateCategory(context.Background(), d.actorID, &models.LicenseCategoryDTO{ID: &created.ID, RealmID: d.realmID, Name: "САПР"})
	require.NoError(t, err)
	assert.Equal(t, "САПР", renamed.Name)

	require.NoError(t, d.svc.DeleteCategory(context.Background(), d.actorID, d.realmID, created.ID))
	after, err := d.svc.GetByID(context.Background(), d.actorID, &models.GetLicenseByIdDTO{ID: lic.ID, RealmID: d.realmID})
	require.NoError(t, err)
	assert.Nil(t, after.CategoryID, "удаление категории обнуляет ссылку лицензии")
}

func TestLicenseService_SplitExceedsSeats(t *testing.T) {
	d := newTestService()
	license := d.createLicense(t, 1, nil)
	created, err := d.svc.Assign(context.Background(), &models.AssignLicenseDTO{
		LicenseID: license.ID, RealmID: d.realmID, Seats: 1, Actor: d.actor(),
		Holders: []models.LicenseHolderInput{{HolderName: "Кононец В.А. Маркова М.Д."}},
	})
	require.NoError(t, err)

	_, err = d.svc.SplitAssignment(context.Background(), &models.SplitLicenseAssignmentDTO{
		LicenseID: license.ID, RealmID: d.realmID, AssignmentID: created[0].ID, Actor: d.actor(),
		Parts: []models.LicenseHolderInput{{HolderName: "Кононец В.А."}, {HolderName: "Маркова М.Д."}},
	})
	assert.ErrorIs(t, err, models.ErrLicenseSeatsExceeded)
}

// LogKeyReveal: факт раскрытия пишется в журнал только с license:write,
// только для известных полей, и без самого значения секрета.
func TestLicenseService_LogKeyReveal(t *testing.T) {
	d := newTestService()
	created := d.createLicense(t, 1, nil)
	logsBefore := len(d.logs.entries)

	d.policies.write = false
	err := d.svc.LogKeyReveal(context.Background(), &models.LogKeyRevealDTO{
		LicenseID: created.ID, RealmID: d.realmID, Field: "licenseKey", Actor: d.actor(),
	})
	assert.ErrorIs(t, err, models.ErrPermissionDenied)
	assert.Len(t, d.logs.entries, logsBefore, "без права секрет не показывали — и журнал пуст")

	d.policies.write = true
	err = d.svc.LogKeyReveal(context.Background(), &models.LogKeyRevealDTO{
		LicenseID: created.ID, RealmID: d.realmID, Field: "bogus", Actor: d.actor(),
	})
	assert.ErrorIs(t, err, models.ErrInvalidInput)

	require.NoError(t, d.svc.LogKeyReveal(context.Background(), &models.LogKeyRevealDTO{
		LicenseID: created.ID, RealmID: d.realmID, Field: "licenseKey", Actor: d.actor(),
	}))
	require.Len(t, d.logs.entries, logsBefore+1)
	entry := d.logs.entries[logsBefore]
	assert.Equal(t, "key_revealed", entry.Action)
	require.NotNil(t, entry.NewValues)
	assert.Contains(t, string(*entry.NewValues), `"field":"licenseKey"`)
	assert.NotContains(t, string(*entry.NewValues), "SECRET-KEY", "значение секрета в журнал не попадает")
}

func TestLicenseService_TransferAssignment(t *testing.T) {
	d := newTestService()
	created := d.createLicense(t, 1, nil)
	fromUser, toUser := uuid.New(), uuid.New()
	got, err := d.svc.Assign(context.Background(), &models.AssignLicenseDTO{
		LicenseID: created.ID, RealmID: d.realmID, Seats: 1, Actor: d.actor(),
		Holders: []models.LicenseHolderInput{{HolderUserID: &fromUser}},
	})
	require.NoError(t, err)
	require.Len(t, got, 1)

	// Лицензия занята полностью, но перенос с теми же местами разрешён (нетто).
	transferred, err := d.svc.TransferAssignment(context.Background(), &models.TransferLicenseDTO{
		AssignmentID: got[0].ID, RealmID: d.realmID, Actor: d.actor(),
		HolderUserID: &toUser, Comment: "уволился",
	})
	require.NoError(t, err)
	require.NotNil(t, transferred.TransferredFromID)
	assert.Equal(t, got[0].ID, *transferred.TransferredFromID)
	assert.Equal(t, toUser, *transferred.HolderUserID)

	assignments, err := d.svc.GetAssignments(context.Background(), d.realmID, created.ID)
	require.NoError(t, err)
	require.Len(t, assignments, 2)
	var oldRow, newRow *models.LicenseAssignment
	for _, a := range assignments {
		if a.ID == got[0].ID {
			oldRow = a
		}
		if a.ID == transferred.ID {
			newRow = a
		}
	}
	require.NotNil(t, oldRow)
	require.NotNil(t, newRow)
	assert.NotNil(t, oldRow.ReturnedAt, "прежняя выдача закрыта переносом")
	assert.Nil(t, newRow.ReturnedAt)

	// Повторный перенос закрытой выдачи — конфликт.
	_, err = d.svc.TransferAssignment(context.Background(), &models.TransferLicenseDTO{
		AssignmentID: got[0].ID, RealmID: d.realmID, Actor: d.actor(), HolderName: "Кто-то",
	})
	assert.ErrorIs(t, err, models.ErrLicenseAssignmentClosed)
}

func TestLicenseService_ActivationDateAndHints(t *testing.T) {
	d := newTestService()
	purchase := "2026-01-10"
	activation := "2026-01-05"
	expires := "2027-01-10"

	// Активация раньше покупки — невалидно.
	_, err := d.svc.Create(context.Background(), &models.LicenseDTO{
		RealmID: d.realmID, Name: "Office", Vendor: "MS", Version: "Office 2021",
		PurchaseDate: &purchase, ActivationDate: &activation, ExpiresAt: &expires, Actor: d.actor(),
	})
	assert.ErrorIs(t, err, models.ErrInvalidInput)

	// Корректный порядок дат проходит, подсказки собирают вендора/версию.
	activation = "2026-01-15"
	created, err := d.svc.Create(context.Background(), &models.LicenseDTO{
		RealmID: d.realmID, Name: "Office", Vendor: "MS", Version: "Office 2021", Shop: "Softline",
		PurchaseDate: &purchase, ActivationDate: &activation, ExpiresAt: &expires, Actor: d.actor(),
	})
	require.NoError(t, err)
	require.NotNil(t, created.ActivationDate)
	assert.Equal(t, activation, *created.ActivationDate)

	hints, err := d.svc.GetHints(context.Background(), d.realmID)
	require.NoError(t, err)
	assert.Equal(t, []string{"MS"}, hints.Vendors)
	assert.Equal(t, []string{"Office 2021"}, hints.Versions)
	assert.Equal(t, []string{"Softline"}, hints.Shops)
}

func TestLicenseService_ManualRunPerpetualRejected(t *testing.T) {
	d := newTestService()
	categoryID := d.addCategory()
	license := d.createLicense(t, 5, nil)
	_, err := d.svc.SaveTaskSettings(context.Background(), d.actorID, d.realmID, &models.LicenseTaskSettingsDTO{
		Enabled: true, DaysBefore: 30, CategoryID: &categoryID, Actor: d.actor(),
	})
	require.NoError(t, err)
	err = d.svc.ManualRun(context.Background(), &models.ManualLicenseRenewalDTO{
		LicenseID: license.ID, RealmID: d.realmID, Actor: d.actor(),
	})
	assert.ErrorIs(t, err, models.ErrInvalidInput)
}
