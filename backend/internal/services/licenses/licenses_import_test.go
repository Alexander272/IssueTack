package licenses

import (
	"context"
	"strings"
	"testing"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeImportSites struct {
	repository.Sites
	list []*models.Site
}

func (f *fakeImportSites) Get(_ context.Context, _ *models.GetSitesDTO) ([]*models.Site, error) {
	return f.list, nil
}

type fakeImportUsers struct {
	repository.Users
	list []*models.UserData
}

func (f *fakeImportUsers) GetAll(_ context.Context, _ *uuid.UUID) ([]*models.UserData, error) {
	return f.list, nil
}

type fakeImportEquipment struct {
	repository.Equipment
	list []*models.Equipment
}

func (f *fakeImportEquipment) Get(_ context.Context, _ *models.EquipmentFilter) ([]*models.Equipment, int, error) {
	return f.list, len(f.list), nil
}

var testServerID = uuid.New()

var petrovID = uuid.New()

func newImportService(d *testDeps, siteID, ivanovID uuid.UUID) *LicenseImportService {
	return NewLicenseImportService(&LicenseImportDeps{
		Licenses: d.svc,
		Sites:    &fakeImportSites{list: []*models.Site{{ID: siteID, Name: "Главный офис"}}},
		Users: &fakeImportUsers{list: []*models.UserData{
			{ID: ivanovID, Username: "iivanov", FirstName: "Иван", LastName: "Иванов", IsActive: true},
			{ID: petrovID, Username: "ppetrov", FirstName: "Пётр", LastName: "Петров", IsActive: true},
		}},
		Equipment: &fakeImportEquipment{list: []*models.Equipment{{
			ID: testServerID, RealmID: d.realmID, Name: "SRV-01",
		}}},
	})
}

func TestLicenseImportService_CSV(t *testing.T) {
	d := newTestService()
	siteID := uuid.New()
	ivanovID := uuid.New()
	svc := newImportService(d, siteID, ivanovID)

	csvContent := "Название;Вендор;Версия;Редакция / вид лицензии;Идентификатор лицензии;Ключ;Всего мест;Пользователи;Дата выдачи;Магазин;Номер заказа;Площадка;Дата покупки;Дата активации;Действует до;Автопродление;Логин;Пароль;Примечание\n" +
		"Microsoft 365;Microsoft;Office 2021;Home & Business;SUB-1;KEY-1;3;\"Иванов Иван;Сторонний Олег;SRV-01\";20.01.2026;Softline;И-1;Главный офис;15.01.2026;16.01.2026;15.01.2027;нет;admin@corp.local;secret;Бухгалтерия\n" +
		";Microsoft;;;;1;;;;;;\n" +
		"Без площадки;Microsoft;;;;;1;;;;;Несуществующая;;;;;;\n" +
		"Kaspersky Endpoint;Kaspersky;;;;;5;Петров П.И., Иванов ИИ, Петров Пётр Петрович;;Softline;З-2;Главный офис;01.02.2026;;01.02.2028;да;;"

	result, err := svc.Import(context.Background(), &models.LicenseImportDTO{
		RealmID: d.realmID, FileName: "licenses.csv", Actor: d.actor(),
		File: strings.NewReader(csvContent),
	})
	require.NoError(t, err)
	assert.Equal(t, 4, result.Total)
	assert.Equal(t, 2, result.Created)
	assert.Equal(t, 2, result.Failed)
	require.Len(t, result.Rows, 4)

	// Созданная строка: лицензия + оба назначения (пользователь и свободное ФИО).
	created := result.Rows[0]
	assert.Equal(t, models.LicenseImportRowCreated, created.Status)
	require.NotNil(t, created.LicenseID)
	assert.Equal(t, 2, created.Row)

	license, err := d.repo.GetByID(context.Background(), &models.GetLicenseByIdDTO{ID: *created.LicenseID, RealmID: d.realmID})
	require.NoError(t, err)
	assert.Equal(t, "SUB-1", license.ExternalID)
	assert.Equal(t, "Softline", license.Shop)
	assert.Equal(t, "И-1", license.OrderNumber)
	assert.Equal(t, "admin@corp.local", license.Login)
	assert.Equal(t, "Office 2021", license.Version)
	require.NotNil(t, license.SiteID)
	assert.Equal(t, siteID, *license.SiteID)
	require.NotNil(t, license.ActivationDate)
	assert.Equal(t, "2026-01-16", *license.ActivationDate)

	assignments, err := d.svc.GetAssignments(context.Background(), d.realmID, *created.LicenseID)
	require.NoError(t, err)
	require.Len(t, assignments, 3)
	byHolder := map[string]*models.LicenseAssignment{}
	for _, a := range assignments {
		switch {
		case a.HolderUserID != nil:
			byHolder["user"] = a
		case a.EquipmentID != nil:
			byHolder["equip"] = a
		default:
			byHolder["free"] = a
		}
	}
	require.Contains(t, byHolder, "user")
	assert.Equal(t, ivanovID, *byHolder["user"].HolderUserID)
	require.Contains(t, byHolder, "free")
	assert.Equal(t, "Сторонний Олег", byHolder["free"].HolderName)
	// Имя сервера из списка держателей связалось с единицей оборудования.
	require.Contains(t, byHolder, "equip")
	assert.Equal(t, testServerID, *byHolder["equip"].EquipmentID)
	assert.Empty(t, byHolder["equip"].HolderName)

	// Пустое название и неизвестная площадка — отказы по строкам, импорт продолжается.
	assert.Equal(t, models.LicenseImportRowFailed, result.Rows[1].Status)
	assert.Contains(t, result.Rows[1].Error, "название")
	assert.Equal(t, models.LicenseImportRowFailed, result.Rows[2].Status)
	assert.Contains(t, result.Rows[2].Error, "неизвестная площадка")

	// Запятые-разделители + смешанный формат (инициалы + полное ФИО с отчеством):
	// оба держателя нашлись как пользователи.
	kasperskyRow := result.Rows[3]
	assert.Equal(t, models.LicenseImportRowCreated, kasperskyRow.Status)
	require.NotNil(t, kasperskyRow.LicenseID)
	kAssignments, err := d.svc.GetAssignments(context.Background(), d.realmID, *kasperskyRow.LicenseID)
	require.NoError(t, err)
	require.Len(t, kAssignments, 3)
	foundIDs := map[uuid.UUID]bool{}
	for _, a := range kAssignments {
		require.NotNil(t, a.HolderUserID)
		foundIDs[*a.HolderUserID] = true
	}
	assert.True(t, foundIDs[ivanovID])
	assert.True(t, foundIDs[petrovID])
}

// Дедуп по ключу: существующий ключ реалма и повтор внутри того же файла
// пропускаются с пометкой в отчёте, остальные строки импортируются как раньше.
func TestLicenseImportService_DuplicateKeySkipped(t *testing.T) {
	d := newTestService()
	svc := newImportService(d, uuid.New(), uuid.New())
	svc.keys = d.repo

	d.createLicense(t, 5, nil) // ключ SECRET-KEY уже в реестре

	csvContent := "Название;Ключ;Всего мест\n" +
		"Дубль существующей;SECRET-KEY;5\n" +
		"Новая;KEY-NEW;5\n" +
		"Дубль внутри файла;KEY-NEW;5\n" +
		"Без ключа; ;5\n"

	result, err := svc.Import(context.Background(), &models.LicenseImportDTO{
		RealmID: d.realmID, FileName: "licenses.csv", Actor: d.actor(),
		File: strings.NewReader(csvContent),
	})
	require.NoError(t, err)
	assert.Equal(t, 4, result.Total)
	assert.Equal(t, 2, result.Created)
	assert.Equal(t, 2, result.Failed)
	assert.Equal(t, models.LicenseImportRowFailed, result.Rows[0].Status)
	assert.Contains(t, result.Rows[0].Error, "таким ключом")
	assert.Equal(t, models.LicenseImportRowCreated, result.Rows[1].Status)
	assert.Equal(t, models.LicenseImportRowFailed, result.Rows[2].Status)
	assert.Contains(t, result.Rows[2].Error, "таким ключом")
	assert.Equal(t, models.LicenseImportRowCreated, result.Rows[3].Status, "пустой ключ не дедупится")
}

// Срок (мес.) в файле: с активацией окончание считает сервис, без активации
// лицензия создаётся pending (срок сохранён, даты окончания нет).
func TestLicenseImportService_TermColumn(t *testing.T) {
	d := newTestService()
	svc := newImportService(d, uuid.New(), uuid.New())

	csvContent := "Название;Срок (мес.);Дата активации;Всего мест\n" +
		"С активацией;12;15.01.2026;5\n" +
		"Без активации;24;;5\n"

	result, err := svc.Import(context.Background(), &models.LicenseImportDTO{
		RealmID: d.realmID, FileName: "licenses.csv", Actor: d.actor(),
		File: strings.NewReader(csvContent),
	})
	require.NoError(t, err)
	assert.Equal(t, 2, result.Created)

	activated, err := d.repo.GetByID(context.Background(), &models.GetLicenseByIdDTO{ID: *result.Rows[0].LicenseID, RealmID: d.realmID})
	require.NoError(t, err)
	require.NotNil(t, activated.TermMonths)
	assert.Equal(t, 12, *activated.TermMonths)
	require.NotNil(t, activated.ExpiresAt)
	assert.Equal(t, "2027-01-15", *activated.ExpiresAt)

	pending, err := d.repo.GetByID(context.Background(), &models.GetLicenseByIdDTO{ID: *result.Rows[1].LicenseID, RealmID: d.realmID})
	require.NoError(t, err)
	require.NotNil(t, pending.TermMonths)
	assert.Equal(t, 24, *pending.TermMonths)
	assert.Nil(t, pending.ExpiresAt, "без активации даты окончания ещё нет — pending, не бессрочная")
}

// Колонка «Категория»: существующая находит по имени, недостающую импорт
// заводит в справочник сам (у начальника реалма) и переиспользует в файле.
func TestLicenseImportService_CategoryColumn(t *testing.T) {
	d := newTestService()
	svc := newImportService(d, uuid.New(), uuid.New())

	csvContent := "Название;Категория;Всего мест\n" +
		"Компас-3D;CAD/САПР;5\n" +
		"nanoCAD;CAD/САПР;2\n"

	result, err := svc.Import(context.Background(), &models.LicenseImportDTO{
		RealmID: d.realmID, FileName: "licenses.csv", Actor: d.actor(),
		File: strings.NewReader(csvContent),
	})
	require.NoError(t, err)
	assert.Equal(t, 2, result.Created)

	lic, err := d.repo.GetByID(context.Background(), &models.GetLicenseByIdDTO{ID: *result.Rows[0].LicenseID, RealmID: d.realmID})
	require.NoError(t, err)
	assert.Equal(t, "CAD/САПР", lic.CategoryName)

	categories, err := d.svc.GetCategories(context.Background(), d.realmID)
	require.NoError(t, err)
	assert.Len(t, categories, 1, "вторая строка переиспользует заведённую категорию")
}

func TestParseLicenseInitials(t *testing.T) {
	for _, tt := range []struct {
		input    string
		surname  string
		initials []string
	}{
		{"Иванов И.И.", "иванов", []string{"и", "и"}},
		{"Иванов ИИ", "иванов", []string{"и", "и"}},
		{"И.И. Иванов", "иванов", []string{"и", "и"}},
		{"ИИ Иванов", "иванов", []string{"и", "и"}},
		{"Петров П.", "петров", []string{"п"}},
		{"Иванов Иван Иванович", "", nil},
	} {
		surname, initials := parseLicenseInitials(tt.input)
		assert.Equal(t, tt.surname, surname, tt.input)
		assert.Equal(t, tt.initials, initials, tt.input)
	}
}

// Склеенные без разделителей люди внутри сегмента («Кононец В.А. Маркова М.Д.»)
// разбиваются по одному на человека; всё, что не является целиком такими
// группами, остаётся одним сегментом.
func TestSplitLicenseHolders_RunTogether(t *testing.T) {
	assert.Equal(t,
		[]string{"Кононец В.А.", "Маркова М.Д.", "Бабин АВ."},
		splitLicenseHolders("Кононец В.А. Маркова М.Д. Бабин АВ."))

	// Финальные инициалы без точки («Белов В.Д») — тоже группа человека.
	assert.Equal(t,
		[]string{"Бузмаков М.В.", "Белов В.Д"},
		splitLicenseHolders("Бузмаков М.В. Белов В.Д"))

	assert.Equal(t,
		[]string{
			"Холкина ИВ", "Лазарев НА (1905)", "Плюснин АЛ", "TEMES-sealur",
			"Кононец В.А.", "Маркова М.Д.", "Бабин АВ.", "Малышев В.",
		},
		splitLicenseHolders("Холкина ИВ, Лазарев НА (1905), Плюснин АЛ, TEMES-sealur, Кононец В.А. Маркова М.Д. Бабин АВ., Малышев В."))

	// Обычные ФИО и имена со скобками эвристика не трогает.
	assert.Equal(t,
		[]string{"Иванов Иван Иванович"},
		splitLicenseHolders("Иванов Иван Иванович"))
	assert.Equal(t,
		[]string{"SmarTest2 (ХП)"},
		splitLicenseHolders("SmarTest2 (ХП)"))
}

// Составной сегмент выгрузки оборудования («Название (инвентарный) (s/n …)»):
// точного совпадения нет, но токен инвентарного/серийного однозначно указывает
// на единицу. Токены двух разных единиц — неоднозначность, совпадений нет.
func TestLicenseEquipmentIndex_FindCompositeSegment(t *testing.T) {
	strPtr := func(s string) *string { return &s }
	asusID, otherID := uuid.New(), uuid.New()

	index := newLicenseEquipmentIndex()
	index.add(&models.Equipment{
		ID: asusID, Name: `Ноутбук 14" ASUS Laptop 14 F415JA-EB1737W`,
		InventoryNumber: strPtr("asus-service-11"), SerialNumber: strPtr("N1N0CX08V72302B"),
	})
	index.add(&models.Equipment{
		ID: otherID, Name: "Ноутбук ASUS F15 FX507ZC4-HN009",
		InventoryNumber: strPtr("gmx-service15"),
	})

	unit, ok := index.find(`Ноутбук 14" ASUS Laptop 14 F415JA-EB1737W (asus-service-11) (s/n N1N0CX08V72302B)`)
	require.True(t, ok)
	assert.Equal(t, asusID, unit.ID)

	unit, ok = index.find("Ноутбук ASUS F15 FX507ZC4-HN009 (gmx-service15)")
	require.True(t, ok)
	assert.Equal(t, otherID, unit.ID)

	// Токены двух разных единиц в одном сегменте — неоднозначно.
	_, ok = index.find("asus-service-11 gmx-service15")
	assert.False(t, ok)

	// Точное совпадение по имени/инвентарному продолжает работать.
	unit, ok = index.find("asus-service-11")
	require.True(t, ok)
	assert.Equal(t, asusID, unit.ID)
}

// Две разные колонки ключей прежней Excel-выгрузки: продуктовый ключ
// («ввести на компьютер») и ключ на карточке от поставщика не должны
// схлопываться в одно поле и теряться.
func TestMapLicenseImportColumns_TwoKeyColumns(t *testing.T) {
	columns, err := mapLicenseImportColumns([]string{
		"Название",
		"Microsoft OFFICE (ввести на компьютер)",
		"Ключ на карточке (который нужно активировать на сайте) от поставщика",
		"Всего мест",
	})
	require.NoError(t, err)
	assert.Equal(t, 1, columns.byKey[licColKey])
	assert.Equal(t, 2, columns.byKey[licColCardKey])

	row := []string{"Microsoft Office 2021", "PRODUCT-KEY", "CARD-KEY", "5"}
	assert.Equal(t, "PRODUCT-KEY", columns.cell(row, licColKey))
	assert.Equal(t, "CARD-KEY", columns.cell(row, licColCardKey))
}

func TestLicenseImportService_MissingNameColumn(t *testing.T) {
	d := newTestService()
	svc := newImportService(d, uuid.New(), uuid.New())

	_, err := svc.Import(context.Background(), &models.LicenseImportDTO{
		RealmID: d.realmID, FileName: "x.csv", Actor: d.actor(),
		File: strings.NewReader("Вендор;Ключ\nMicrosoft;KEY\n"),
	})
	assert.ErrorIs(t, err, models.ErrInvalidInput)
}
