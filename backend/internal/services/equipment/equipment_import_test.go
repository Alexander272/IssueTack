package equipment

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/Alexander272/IssueTrack/backend/internal/services/mocks"
	"github.com/goccy/go-json"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/xuri/excelize/v2"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/transform"
)

// fakeImportUsersRepo — заглушка справочника пользователей: импорту нужен
// список пользователей реалма, чтобы найти получателя по ФИО.
type fakeImportUsersRepo struct {
	repository.Users
	users []*models.UserData
}

func (f *fakeImportUsersRepo) GetAll(_ context.Context, _ *uuid.UUID) ([]*models.UserData, error) {
	return f.users, nil
}

// fakeImportSitesRepo — заглушка справочника площадок: в файле площадка
// приходит названием.
type fakeImportSitesRepo struct {
	repository.Sites
	sites []*models.Site
}

func (f *fakeImportSitesRepo) Get(_ context.Context, _ *models.GetSitesDTO) ([]*models.Site, error) {
	return f.sites, nil
}

// failingCreateRepo — репозиторий, который отказывает на вставке: так
// проверяется, что ошибка одной строки не отменяет импорт остальных.
type failingCreateRepo struct {
	*fakeEquipmentRepo
	err error
}

func (f *failingCreateRepo) Create(_ context.Context, _ repository.Tx, _ *models.EquipmentDTO) (*models.Equipment, error) {
	return nil, f.err
}

// recordingAssignEquipment запоминает DTO выдачи, с которым импорт дёрнул
// сервис оборудования: по флагу SkipOperationTasks видно, что автоматические
// задачи (заявка в 1C:ERP) при импорте не запускаются.
type recordingAssignEquipment struct {
	Equipment
	assigns []*models.AssignEquipmentDTO
}

func (r *recordingAssignEquipment) Assign(ctx context.Context, dto *models.AssignEquipmentDTO) error {
	r.assigns = append(r.assigns, dto)
	return r.Equipment.Assign(ctx, dto)
}

// GetTypes отдаёт справочник типов: импорту нужен весь список реалма, а не
// один тип по идентификатору.
func (f *fakeEquipmentRepo) GetTypes(_ context.Context, _ *models.GetEquipmentTypesDTO) ([]*models.EquipmentType, error) {
	if f.eqType == nil {
		return nil, nil
	}
	return []*models.EquipmentType{f.eqType}, nil
}

// newImportTestService собирает сервис импорта над настоящим сервисом
// оборудования: единицы создаются обычным путём, поэтому правила сервиса
// (вывод статуса из держателя, генерация номера) действуют и при импорте.
func newImportTestService(t *testing.T, repo repository.Equipment, users []*models.UserData, sites []*models.Site,
	locations ...repository.SiteLocations,
) *EquipmentImportService {
	t.Helper()
	var locationsRepo repository.SiteLocations
	if len(locations) > 0 {
		locationsRepo = locations[0]
	}
	equipment := NewEquipmentService(&EquipmentDeps{
		Repo:      repo,
		TxManager: &mocks.MockTransactionManager{},
		Conf:      testEquipmentConf(t),
		Locations: locationsRepo,
	})
	svc := NewEquipmentImportService(&EquipmentImportDeps{
		Equipment: equipment,
		Sites:     &fakeImportSitesRepo{sites: sites},
		Users:     &fakeImportUsersRepo{users: users},
		Locations: locationsRepo,
	})
	return svc
}

// importTestRefs — типичный реалм: тип «Ноутбук», площадка и сотрудник.
type importTestRefs struct {
	realmID    uuid.UUID
	typeID     uuid.UUID
	siteID     uuid.UUID
	userID     uuid.UUID
	locationID uuid.UUID
	equipment  *fakeEquipmentRepo
	users      []*models.UserData
	sites      []*models.Site
	locations  *fakeSiteLocationsRepo
}

func newImportTestRefs(t *testing.T) *importTestRefs {
	t.Helper()
	refs := &importTestRefs{
		realmID:    uuid.New(),
		typeID:     uuid.New(),
		siteID:     uuid.New(),
		userID:     uuid.New(),
		locationID: uuid.New(),
		equipment: &fakeEquipmentRepo{
			eqType: &models.EquipmentType{ID: uuid.New(), RealmID: uuid.New(), Name: "Ноутбук", Kind: models.EquipmentTypeDevice},
		},
		users: []*models.UserData{{
			ID: uuid.New(), Username: "ivanov", FirstName: "Иван", LastName: "Иванов", IsActive: true,
		}},
		sites:     []*models.Site{{ID: uuid.New(), Name: "Офис на Мира 10"}},
		locations: newFakeSiteLocations(),
	}
	refs.equipment.eqType.RealmID = refs.realmID
	refs.equipment.eqType.ID = refs.typeID
	refs.users[0].ID = refs.userID
	refs.sites[0].ID = refs.siteID
	refs.locations.add(refs.siteID, refs.locationID, "Кабинет 312")
	return refs
}

// TestEquipmentImport_CreatesUnitWithHolder проверяет главный сценарий: строка
// файла с получателем-сотрудником создаёт единицу со ссылкой на пользователя.
func TestEquipmentImport_CreatesUnitWithHolder(t *testing.T) {
	ctx := context.Background()
	refs := newImportTestRefs(t)
	svc := newImportTestService(t, refs.equipment, refs.users, refs.sites, refs.locations)

	csv := strings.Join([]string{
		"Наименование;Тип;Получатель;Площадка;Локация;Дата покупки;Серийный номер;Производитель",
		"Ноутбук Dell Latitude;Ноутбук;Иванов Иван;Офис на Мира 10;Кабинет 312;15.01.2026;ABC123;Dell",
	}, "\n")

	result, err := svc.Import(ctx, &models.EquipmentImportDTO{
		RealmID: refs.realmID,
		File:    strings.NewReader(csv),
		Actor:   &models.Actor{ID: uuid.New()},
	})
	require.NoError(t, err)

	assert.Equal(t, 1, result.Total)
	assert.Equal(t, 1, result.Created)
	assert.Equal(t, 0, result.Failed)
	require.Len(t, result.Rows, 1)
	assert.Equal(t, models.EquipmentImportRowCreated, result.Rows[0].Status)
	assert.Equal(t, 2, result.Rows[0].Row)
	assert.True(t, result.Rows[0].HolderFound)

	require.NotNil(t, refs.equipment.created)
	assert.Equal(t, "Ноутбук Dell Latitude", refs.equipment.created.Name)
	// Держатель найден среди пользователей — это ссылка, а не свободный текст.
	require.NotNil(t, refs.equipment.created.HolderUserID)
	assert.Equal(t, refs.userID, *refs.equipment.created.HolderUserID)
	assert.Nil(t, refs.equipment.created.HolderName)
	require.NotNil(t, refs.equipment.created.SiteID)
	assert.Equal(t, refs.siteID, *refs.equipment.created.SiteID)
	require.NotNil(t, refs.equipment.created.LocationID)
	assert.Equal(t, refs.locationID, *refs.equipment.created.LocationID)
	require.NotNil(t, refs.equipment.created.PurchaseDate)
	assert.Equal(t, "2026-01-15", *refs.equipment.created.PurchaseDate)
	require.NotNil(t, refs.equipment.created.SerialNumber)
	assert.Equal(t, "ABC123", *refs.equipment.created.SerialNumber)
	// Держатель есть — статус выведен как «в эксплуатации».
	assert.Equal(t, models.EquipmentStatusInUse, refs.equipment.created.Status)
}

// TestEquipmentImport_UnknownLocationFailsRow — расположение — справочник
// площадки: неизвестное название не создаётся на лету, строка отклоняется.
func TestEquipmentImport_UnknownLocationFailsRow(t *testing.T) {
	ctx := context.Background()
	refs := newImportTestRefs(t)
	svc := newImportTestService(t, refs.equipment, refs.users, refs.sites, refs.locations)

	csv := strings.Join([]string{
		"Наименование;Тип;Площадка;Локация",
		"Ноутбук Dell Latitude;Ноутбук;Офис на Мира 10;Кабинет 404",
	}, "\n")

	result, err := svc.Import(ctx, &models.EquipmentImportDTO{RealmID: refs.realmID, File: strings.NewReader(csv)})
	require.NoError(t, err)

	require.Len(t, result.Rows, 1)
	assert.Equal(t, models.EquipmentImportRowFailed, result.Rows[0].Status)
	assert.Contains(t, result.Rows[0].Error, "локация «Кабинет 404» не найдена")
	assert.Nil(t, refs.equipment.created)
}

// TestEquipmentImport_UnknownHolderBecomesFreeValue — получатель не найден
// среди пользователей: ФИО записывается свободным значением (holder_name).
func TestEquipmentImport_UnknownHolderBecomesFreeValue(t *testing.T) {
	ctx := context.Background()
	refs := newImportTestRefs(t)
	svc := newImportTestService(t, refs.equipment, refs.users, refs.sites, refs.locations)

	csv := strings.Join([]string{
		"Наименование;Тип;Получатель",
		"Принтер HP;Ноутбук;Петров Пётр",
	}, "\n")

	result, err := svc.Import(ctx, &models.EquipmentImportDTO{RealmID: refs.realmID, File: strings.NewReader(csv)})
	require.NoError(t, err)

	require.Len(t, result.Rows, 1)
	assert.Equal(t, models.EquipmentImportRowCreated, result.Rows[0].Status)
	assert.False(t, result.Rows[0].HolderFound)
	assert.Contains(t, result.Rows[0].Note, "не найден среди пользователей")

	require.NotNil(t, refs.equipment.created)
	assert.Nil(t, refs.equipment.created.HolderUserID)
	require.NotNil(t, refs.equipment.created.HolderName)
	assert.Equal(t, "Петров Пётр", *refs.equipment.created.HolderName)
	// Свободное значение — тоже держатель, статус выводится из него.
	assert.Equal(t, models.EquipmentStatusInUse, refs.equipment.created.Status)
}

// TestEquipmentImport_UnknownTypeFailsRow — неизвестный тип не создаётся:
// вид типа (устройство/комплектующее/…) из названия не выводится.
func TestEquipmentImport_UnknownTypeFailsRow(t *testing.T) {
	ctx := context.Background()
	refs := newImportTestRefs(t)
	svc := newImportTestService(t, refs.equipment, refs.users, refs.sites, refs.locations)

	csv := strings.Join([]string{
		"Наименование;Тип;Получатель",
		"Принтер HP;Принтер;Петров Пётр",
	}, "\n")

	result, err := svc.Import(ctx, &models.EquipmentImportDTO{RealmID: refs.realmID, File: strings.NewReader(csv)})
	require.NoError(t, err)

	assert.Equal(t, 1, result.Total)
	assert.Equal(t, 0, result.Created)
	assert.Equal(t, 1, result.Failed)
	require.Len(t, result.Rows, 1)
	assert.Contains(t, result.Rows[0].Error, "не найден в справочнике")
	assert.Nil(t, refs.equipment.created)
}

// TestEquipmentImport_UnknownSiteFailsRow — неизвестная площадка не создаётся
// молча: площадка — справочник, а не текст в карточке.
func TestEquipmentImport_UnknownSiteFailsRow(t *testing.T) {
	ctx := context.Background()
	refs := newImportTestRefs(t)
	svc := newImportTestService(t, refs.equipment, refs.users, refs.sites, refs.locations)

	csv := strings.Join([]string{
		"Наименование;Тип;Площадка;Получатель",
		"Ноутбук;Ноутбук;Склад №5;Иванов Иван",
	}, "\n")

	result, err := svc.Import(ctx, &models.EquipmentImportDTO{RealmID: refs.realmID, File: strings.NewReader(csv)})
	require.NoError(t, err)

	assert.Equal(t, 1, result.Failed)
	require.Len(t, result.Rows, 1)
	assert.Contains(t, result.Rows[0].Error, "площадка")
	assert.Nil(t, refs.equipment.created)
}

// TestEquipmentImport_StatusInUseWithoutHolderWithSiteAccepted — «в
// эксплуатации» без получателя, но с площадкой: единица числится
// установленной на месте (in_use без держателя). У оборудования без
// держателя (принтер в кабинете) получателя в файле нет по смыслу.
func TestEquipmentImport_StatusInUseWithoutHolderWithSiteAccepted(t *testing.T) {
	ctx := context.Background()
	refs := newImportTestRefs(t)
	svc := newImportTestService(t, refs.equipment, refs.users, refs.sites, refs.locations)

	csv := strings.Join([]string{
		"Наименование;Тип;Площадка;Статус",
		"Принтер;Ноутбук;Офис на Мира 10;в эксплуатации",
	}, "\n")

	result, err := svc.Import(ctx, &models.EquipmentImportDTO{RealmID: refs.realmID, File: strings.NewReader(csv)})
	require.NoError(t, err)

	assert.Equal(t, 1, result.Created)
	require.Len(t, result.Rows, 1)
	require.NotNil(t, refs.equipment.created)
	assert.Equal(t, models.EquipmentStatusInUse, refs.equipment.created.Status)
	assert.Nil(t, refs.equipment.created.HolderUserID)
	assert.Nil(t, refs.equipment.created.HolderName)
	assert.Contains(t, result.Rows[0].Note, "установленной на площадке")
}

// TestEquipmentImport_StatusInUseWithoutHolderAndSiteFails — «в эксплуатации»
// без получателя и без площадки опереть не на что: отказ по строке.
func TestEquipmentImport_StatusInUseWithoutHolderAndSiteFails(t *testing.T) {
	ctx := context.Background()
	refs := newImportTestRefs(t)
	svc := newImportTestService(t, refs.equipment, refs.users, refs.sites, refs.locations)

	csv := strings.Join([]string{
		"Наименование;Тип;Статус",
		"Принтер;Ноутбук;в эксплуатации",
	}, "\n")

	result, err := svc.Import(ctx, &models.EquipmentImportDTO{RealmID: refs.realmID, File: strings.NewReader(csv)})
	require.NoError(t, err)

	assert.Equal(t, 1, result.Failed)
	require.Len(t, result.Rows, 1)
	assert.Contains(t, result.Rows[0].Error, "ни получатель, ни площадка")
	assert.Nil(t, refs.equipment.created)
}

// TestEquipmentImport_ManualStatusKept — ручные статусы (ремонт, дефект,
// резерв, списание) не выводятся из держателя и переносятся как есть.
func TestEquipmentImport_ManualStatusKept(t *testing.T) {
	ctx := context.Background()
	refs := newImportTestRefs(t)
	svc := newImportTestService(t, refs.equipment, refs.users, refs.sites, refs.locations)

	csv := strings.Join([]string{
		"Наименование;Тип;Площадка;Статус",
		"Ноутбук;Ноутбук;Офис на Мира 10;ремонт",
	}, "\n")

	result, err := svc.Import(ctx, &models.EquipmentImportDTO{RealmID: refs.realmID, File: strings.NewReader(csv)})
	require.NoError(t, err)

	require.Len(t, result.Rows, 1)
	assert.Equal(t, models.EquipmentImportRowCreated, result.Rows[0].Status)
	require.NotNil(t, refs.equipment.created)
	assert.Equal(t, models.EquipmentStatusRepair, refs.equipment.created.Status)
}

// TestEquipmentImport_InUse_CreatesAssignmentWithIssuedDate — единица со
// статусом «в эксплуатации» при импорте получает выдачу только с датой из
// файла («Дата выдачи»/issued). Дату «сейчас» импорт не выдумывает.
func TestEquipmentImport_InUse_CreatesAssignmentWithIssuedDate(t *testing.T) {
	ctx := context.Background()
	refs := newImportTestRefs(t)
	svc := newImportTestService(t, refs.equipment, refs.users, refs.sites, refs.locations)

	csv := strings.Join([]string{
		"Наименование;Тип;Получатель;Площадка;Локация;Дата выдачи;Статус",
		"Ноутбук Dell Latitude;Ноутбук;Иванов Иван;Офис на Мира 10;Кабинет 312;20.01.2026;в эксплуатации",
	}, "\n")

	result, err := svc.Import(ctx, &models.EquipmentImportDTO{
		RealmID: refs.realmID,
		File:    strings.NewReader(csv),
		Actor:   &models.Actor{ID: uuid.New()},
	})
	require.NoError(t, err)

	require.Len(t, result.Rows, 1)
	assert.Equal(t, models.EquipmentImportRowCreated, result.Rows[0].Status)
	assert.Equal(t, 1, result.Created)

	// Статус «в эксплуатации» — это выдача, поэтому после создания должна
	// создаваться сама выдача (assignment) с датой из файла.
	require.Len(t, refs.equipment.assignments, 1)
	assignment := refs.equipment.assignments[0]
	require.NotNil(t, assignment.AssignedAt)
	assert.True(t, assignment.AssignedAt.Equal(time.Date(2026, time.January, 20, 0, 0, 0, 0, time.UTC)))
	require.NotNil(t, assignment.UserID)
	assert.Equal(t, refs.userID, *assignment.UserID)
}

// TestEquipmentImport_AssignSkipsOperationTasks: даже с датой выдачи из файла
// импорт не должен заводить заявку «провести передачу в 1C:ERP» — это создание
// единицы, а не реальная операция выдачи в журнале.
func TestEquipmentImport_AssignSkipsOperationTasks(t *testing.T) {
	ctx := context.Background()
	refs := newImportTestRefs(t)
	equipment := NewEquipmentService(&EquipmentDeps{
		Repo:      refs.equipment,
		TxManager: &mocks.MockTransactionManager{},
		Conf:      testEquipmentConf(t),
		Locations: refs.locations,
	})
	recording := &recordingAssignEquipment{Equipment: equipment}
	svc := NewEquipmentImportService(&EquipmentImportDeps{
		Equipment: recording,
		Sites:     &fakeImportSitesRepo{sites: refs.sites},
		Users:     &fakeImportUsersRepo{users: refs.users},
		Locations: refs.locations,
	})

	csv := strings.Join([]string{
		"Наименование;Тип;Получатель;Площадка;Дата выдачи;Статус",
		"Ноутбук;Ноутбук;Иванов Иван;Офис на Мира 10;20.01.2026;в эксплуатации",
	}, "\n")

	_, err := svc.Import(ctx, &models.EquipmentImportDTO{
		RealmID: refs.realmID,
		File:    strings.NewReader(csv),
		Actor:   &models.Actor{ID: uuid.New()},
	})
	require.NoError(t, err)

	require.Len(t, recording.assigns, 1)
	assert.True(t, recording.assigns[0].SkipOperationTasks)
	require.NotNil(t, recording.assigns[0].AssignedAt)
	assert.True(t, recording.assigns[0].AssignedAt.Equal(time.Date(2026, time.January, 20, 0, 0, 0, 0, time.UTC)))
}

// TestEquipmentImport_InUse_WithoutIssuedColumn_NoAssignment — пустая дата
// выдачи означает, что факта выдачи нет: ни строки в истории, ни заявки в
// 1C:ERP. Единица всё равно остаётся «в эксплуатации» с держателем из файла.
func TestEquipmentImport_InUse_WithoutIssuedColumn_NoAssignment(t *testing.T) {
	ctx := context.Background()
	refs := newImportTestRefs(t)
	svc := newImportTestService(t, refs.equipment, refs.users, refs.sites, refs.locations)

	csv := strings.Join([]string{
		"Наименование;Тип;Получатель;Площадка;Статус",
		"Ноутбук Dell Latitude;Ноутбук;Иванов Иван;Офис на Мира 10;в эксплуатации",
	}, "\n")

	result, err := svc.Import(ctx, &models.EquipmentImportDTO{
		RealmID: refs.realmID,
		File:    strings.NewReader(csv),
		Actor:   &models.Actor{ID: uuid.New()},
	})
	require.NoError(t, err)

	require.Len(t, result.Rows, 1)
	assert.Equal(t, models.EquipmentImportRowCreated, result.Rows[0].Status)

	assert.Empty(t, refs.equipment.assignments)
	require.NotNil(t, refs.equipment.created)
	assert.Equal(t, models.EquipmentStatusInUse, refs.equipment.created.Status)
	require.NotNil(t, refs.equipment.created.HolderUserID)
	assert.Equal(t, refs.userID, *refs.equipment.created.HolderUserID)
}

// TestEquipmentImport_InStockWithoutHolder_DoesNotAssign — складная единица
// без получателя (статус «на складе») выдачи не получает: операция выдачи
// ровно для статусов, которые означают выданную единицу.
func TestEquipmentImport_InStockWithoutHolder_DoesNotAssign(t *testing.T) {
	ctx := context.Background()
	refs := newImportTestRefs(t)
	svc := newImportTestService(t, refs.equipment, refs.users, refs.sites, refs.locations)

	csv := strings.Join([]string{
		"Наименование;Тип;Площадка;Статус",
		"Ноутбук Dell Latitude;Ноутбук;Офис на Мира 10;на складе",
	}, "\n")

	result, err := svc.Import(ctx, &models.EquipmentImportDTO{
		RealmID: refs.realmID,
		File:    strings.NewReader(csv),
		Actor:   &models.Actor{ID: uuid.New()},
	})
	require.NoError(t, err)

	require.Len(t, result.Rows, 1)
	assert.Equal(t, models.EquipmentImportRowCreated, result.Rows[0].Status)
	assert.Empty(t, refs.equipment.assignments)
}

// TestEquipmentImport_UnknownColumnBecomesSpec — колонка, которая не стала
// полем, не теряется: характеристики — свободный словарь.
func TestEquipmentImport_UnknownColumnBecomesSpec(t *testing.T) {
	ctx := context.Background()
	refs := newImportTestRefs(t)
	svc := newImportTestService(t, refs.equipment, refs.users, refs.sites, refs.locations)

	csv := strings.Join([]string{
		"Наименование;Тип;Площадка;Цвет;№ п/п",
		"Ноутбук;Ноутбук;Офис на Мира 10;серый;1",
	}, "\n")

	result, err := svc.Import(ctx, &models.EquipmentImportDTO{RealmID: refs.realmID, File: strings.NewReader(csv)})
	require.NoError(t, err)

	require.Len(t, result.Rows, 1)
	assert.Equal(t, models.EquipmentImportRowCreated, result.Rows[0].Status)
	require.NotNil(t, refs.equipment.created)

	specs := map[string]string{}
	require.NoError(t, json.Unmarshal(refs.equipment.created.Specs, &specs))
	assert.Equal(t, "серый", specs["Цвет"])
	// Служебная колонка в характеристики не попадает.
	assert.NotContains(t, specs, "№ п/п")
}

// TestEquipmentImport_RowErrorDoesNotStopImport — ошибка одной строки не
// отменяет импорт остальных: отчёт по строкам показывает, что не получилось.
func TestEquipmentImport_RowErrorDoesNotStopImport(t *testing.T) {
	ctx := context.Background()
	refs := newImportTestRefs(t)
	failing := &failingCreateRepo{fakeEquipmentRepo: refs.equipment, err: models.ErrEquipmentSerialExists}
	svc := newImportTestService(t, failing, refs.users, refs.sites, refs.locations)

	csv := strings.Join([]string{
		"Наименование;Тип;Площадка",
		"Первый;Ноутбук;Офис на Мира 10",
		"Второй;Ноутбук;Офис на Мира 10",
	}, "\n")

	result, err := svc.Import(ctx, &models.EquipmentImportDTO{RealmID: refs.realmID, File: strings.NewReader(csv)})
	require.NoError(t, err)

	assert.Equal(t, 2, result.Total)
	assert.Equal(t, 0, result.Created)
	assert.Equal(t, 2, result.Failed)
	require.Len(t, result.Rows, 2)
	assert.Contains(t, result.Rows[0].Error, "серийным номером")
}

// TestEquipmentImport_ReadsXLSX проверяет разбор книги Excel: даты в ячейках
// с датой читаются, а получатель ищется среди пользователей.
func TestEquipmentImport_ReadsXLSX(t *testing.T) {
	ctx := context.Background()
	refs := newImportTestRefs(t)
	svc := newImportTestService(t, refs.equipment, refs.users, refs.sites, refs.locations)

	file := excelize.NewFile()
	defer file.Close()
	sheet := file.GetSheetName(0)
	require.NoError(t, file.SetSheetRow(sheet, "A1", &[]any{
		"Наименование", "Тип", "Получатель", "Площадка", "Дата покупки",
	}))
	require.NoError(t, file.SetSheetRow(sheet, "A2", &[]any{
		"Ноутбук Dell", "Ноутбук", "Иванов Иван", "Офис на Мира 10", "2026-01-15",
	}))

	buf, err := file.WriteToBuffer()
	require.NoError(t, err)

	result, err := svc.Import(ctx, &models.EquipmentImportDTO{
		RealmID:  refs.realmID,
		FileName: "units.xlsx",
		File:     buf,
	})
	require.NoError(t, err)

	require.Len(t, result.Rows, 1)
	assert.Equal(t, models.EquipmentImportRowCreated, result.Rows[0].Status)
	require.NotNil(t, refs.equipment.created)
	require.NotNil(t, refs.equipment.created.HolderUserID)
	assert.Equal(t, refs.userID, *refs.equipment.created.HolderUserID)
	require.NotNil(t, refs.equipment.created.PurchaseDate)
	assert.Equal(t, "2026-01-15", *refs.equipment.created.PurchaseDate)
}

// TestEquipmentImport_ReadsWindows1251CSV — русский Excel сохраняет csv в
// windows-1251: такой файл тоже должен прочитаться.
func TestEquipmentImport_ReadsWindows1251CSV(t *testing.T) {
	ctx := context.Background()
	refs := newImportTestRefs(t)
	svc := newImportTestService(t, refs.equipment, refs.users, refs.sites, refs.locations)

	csv := strings.Join([]string{
		"Наименование;Тип;Площадка",
		"Ноутбук;Ноутбук;Офис на Мира 10",
	}, "\n")
	encoded, _, err := transform.Bytes(charmap.Windows1251.NewEncoder(), []byte(csv))
	require.NoError(t, err)

	result, err := svc.Import(ctx, &models.EquipmentImportDTO{
		RealmID: refs.realmID,
		File:    strings.NewReader(string(encoded)),
	})
	require.NoError(t, err)

	require.Len(t, result.Rows, 1)
	assert.Equal(t, models.EquipmentImportRowCreated, result.Rows[0].Status)
	assert.Equal(t, "Ноутбук", refs.equipment.created.Name)
}

// TestMapImportColumns_RequiresName — без колонки «Наименование» импорту
// нечего заводить: это отказ всего файла, а не строки.
func TestMapImportColumns_RequiresName(t *testing.T) {
	_, err := mapImportColumns([]string{"Тип", "Получатель"})
	require.Error(t, err)
	assert.ErrorIs(t, err, models.ErrInvalidInput)
	assert.Contains(t, err.Error(), "Наименование")
}

// TestMapImportColumns_Aliases — синонимы заголовков: «Серийный №» и
// «серийный номер» — одна колонка, а «№ п/п» в характеристики не идёт.
func TestMapImportColumns_Aliases(t *testing.T) {
	columns, err := mapImportColumns([]string{"Наименование", "Серийный №", "Инвентарный номер", "Получатель (ФИО)"})
	require.NoError(t, err)

	_, ok := columns.byKey[importColSerial]
	assert.True(t, ok)
	_, ok = columns.byKey[importColInventory]
	assert.True(t, ok)
	_, ok = columns.byKey[importColHolder]
	assert.True(t, ok)
}

// TestParseImportDate — даты читаются в привычном русском формате (сначала
// день, потом месяц) и в ISO. dd.mm.yy (два последних числа года) и dd.mm.yyyy
// читаются одинаково — ведущие нули у дня/месяца не обязательны («20.1.26» =
// 20 января 2026, «5.3.25» = 5 марта 2025).
func TestParseImportDate(t *testing.T) {
	cases := []struct {
		text string
		want string
	}{
		{text: "15.01.2026", want: "2026-01-15"},
		{text: "2026-01-15", want: "2026-01-15"},
		{text: "15/01/2026", want: "2026-01-15"},
		{text: "15.01.26", want: "2026-01-15"},
		{text: "20.1.26", want: "2026-01-20"},
		{text: "5.3.25", want: "2025-03-05"},
		{text: "05.3.25", want: "2025-03-05"},
	}
	for _, tt := range cases {
		got, ok := parseImportDate(tt.text, "")
		require.True(t, ok, tt.text)
		assert.Equal(t, tt.want, got)
	}

	_, ok := parseImportDate("не дата", "")
	assert.False(t, ok)
}
