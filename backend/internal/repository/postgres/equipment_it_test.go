package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Заготовка окружения для интеграционных тестов оборудования.
type eqFixture struct {
	realmID    uuid.UUID
	userID     uuid.UUID
	typeID     uuid.UUID
	kitType    uuid.UUID
	siteID     uuid.UUID
	locationID uuid.UUID
}

func newEqFixture(t *testing.T, pool *pgxpool.Pool) *eqFixture {
	t.Helper()
	ctx := context.Background()
	f := &eqFixture{
		realmID: uuid.New(), userID: uuid.New(), typeID: uuid.New(), kitType: uuid.New(),
		siteID: uuid.New(), locationID: uuid.New(),
	}

	_, err := pool.Exec(ctx, `INSERT INTO realms (id, code, name) VALUES ($1, $2, $3)`,
		f.realmID, "eqtest-"+f.realmID.String()[:8], "Equipment Test Realm")
	require.NoError(t, err)

	_, err = pool.Exec(ctx, `INSERT INTO users (id, username, first_name, last_name) VALUES ($1, $2, $3, $4)`,
		f.userID, "eqtestuser", "Тест", "Тестов")
	require.NoError(t, err)

	_, err = pool.Exec(ctx, `INSERT INTO equipment_types (id, realm_id, name, kind) VALUES ($1, $2, 'Ноутбук', 'device')`,
		f.typeID, f.realmID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO equipment_types (id, realm_id, name, kind) VALUES ($1, $2, 'RAM', 'component')`,
		f.kitType, f.realmID)
	require.NoError(t, err)

	_, err = pool.Exec(ctx, `INSERT INTO sites (id, name) VALUES ($1, $2)`, f.siteID, "Склад")
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO site_locations (id, site_id, name) VALUES ($1, $2, $3)`,
		f.locationID, f.siteID, "Склад")
	require.NoError(t, err)

	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM realms WHERE id = $1`, f.realmID)
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, f.userID)
		_, _ = pool.Exec(ctx, `DELETE FROM sites WHERE id = $1`, f.siteID)
	})
	return f
}

func eqString(s string) *string { return &s }

func newEquipmentDTO(f *eqFixture, typeID *uuid.UUID, name string) *models.EquipmentDTO {
	return &models.EquipmentDTO{
		RealmID:      f.realmID,
		TypeID:       typeID,
		Name:         name,
		Status:       models.EquipmentStatusInStock,
		SiteID:       &f.siteID,
		LocationID:   &f.locationID,
		CreatedBy:    &f.userID,
		Specs:        []byte("{}"),
		Vendor:       "",
		Model:        "",
		HolderName:   nil,
		SerialNumber: nil,
	}
}

func TestEquipmentRepo_Stage3Flow(t *testing.T) {
	pool := itPool(t)
	f := newEqFixture(t, pool)
	ctx := context.Background()

	repo := NewEquipmentRepo(pool, NewTransactionRepo(pool))

	// Комплект — без типа: у комплекта типа нет (`type_id` NULL), а `Create`
	// репозитория это не проверяет (правило — в сервисе). Так этот прогон заодно
	// проверяет чтение типового NULL через `LEFT JOIN`.
	kit, err := repo.Create(ctx, nil, newEquipmentDTO(f, nil, "Комплект A"))
	require.NoError(t, err)

	// Помечаем как комплект напрямую (Create не выставляет is_kit).
	_, err = pool.Exec(ctx, `UPDATE equipment SET is_kit = true WHERE id = $1`, kit.ID)
	require.NoError(t, err)

	// Чтение комплекта не должно ни падать на NULL-типе, ни подставлять чужой тип:
	// name/kind пустые, id типа — NULL.
	fetched, err := repo.GetByID(ctx, &models.GetEquipmentByIdDTO{ID: kit.ID, RealmID: f.realmID})
	require.NoError(t, err)
	assert.Nil(t, fetched.TypeID)
	assert.Empty(t, fetched.TypeName)
	assert.Empty(t, fetched.TypeKind)
	assert.True(t, fetched.IsKit)

	comp, err := repo.Create(ctx, nil, newEquipmentDTO(f, &f.kitType, "Модуль памяти"))
	require.NoError(t, err)

	// addComposition + setHolderAndStatus + event в одной транзакции.
	tx, err := repo.BeginTx(ctx)
	require.NoError(t, err)
	require.NoError(t, repo.OpenComposition(ctx, tx, &models.KitComposition{
		KitID: kit.ID, ComponentID: comp.ID, StartedAt: time.Now(), StartedBy: &f.userID, Reason: "сборка",
	}))
	require.NoError(t, repo.CreateEvent(ctx, tx, &models.EquipmentEvent{
		EquipmentID: kit.ID, EventType: models.EquipmentEventComponentAdded, OperationID: uuid.New(),
		ComponentID: &comp.ID, UserID: &f.userID,
	}))
	require.NoError(t, tx.Commit(ctx))

	members, err := repo.GetOpenComposition(ctx, kit.ID)
	require.NoError(t, err)
	require.Len(t, members, 1)
	assert.Equal(t, comp.ID, members[0].ID)

	// Выдача.
	now := time.Now()
	tx, err = repo.BeginTx(ctx)
	require.NoError(t, err)
	require.NoError(t, repo.CreateAssignment(ctx, tx, &models.EquipmentAssignment{
		EquipmentID: kit.ID, UserID: &f.userID, AssignedAt: now, AssignedBy: &f.userID,
	}))
	require.NoError(t, repo.SetHolderAndStatus(ctx, tx, &models.EquipmentHolderDTO{
		ID: kit.ID, UserID: &f.userID, Status: models.EquipmentStatusInUse,
	}))
	require.NoError(t, tx.Commit(ctx))

	open, err := repo.GetOpenAssignment(ctx, kit.ID)
	require.NoError(t, err)
	assert.Equal(t, f.userID, *open.UserID)

	// Складского периода ещё не было: возврату нечего восстанавливать, и «дом»
	// возвращает ErrNotFound (сервис тогда берёт текущее место единицы).
	_, _, err = repo.GetLastStoredPlace(ctx, kit.ID)
	assert.ErrorIs(t, err, models.ErrNotFound)

	// Возврат: выдача закрывается, открывается строка без держателя — это «дом»
	// единицы, куда её поставит следующий возврат.
	siteID, locationID := uuid.New(), uuid.New()
	_, err = pool.Exec(ctx, `INSERT INTO sites (id, name) VALUES ($1, $2)`, siteID, "ППРЗ")
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO site_locations (id, site_id, name) VALUES ($1, $2, $3)`,
		locationID, siteID, "Склад, полка A")
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM sites WHERE id = $1`, siteID) })

	tx, err = repo.BeginTx(ctx)
	require.NoError(t, err)
	require.NoError(t, repo.CloseAssignment(ctx, tx, open.ID, now, ""))
	require.NoError(t, repo.CreateAssignment(ctx, tx, &models.EquipmentAssignment{
		EquipmentID: kit.ID, SiteID: &siteID, LocationID: &locationID,
		AssignedAt: now.Add(time.Second), AssignedBy: &f.userID,
	}))
	require.NoError(t, tx.Commit(ctx))

	storedSite, storedLocation, err := repo.GetLastStoredPlace(ctx, kit.ID)
	require.NoError(t, err)
	require.NotNil(t, storedSite)
	assert.Equal(t, siteID, *storedSite)
	require.NotNil(t, storedLocation)
	assert.Equal(t, locationID, *storedLocation)

	history, err := repo.GetAssignmentHistory(ctx, f.realmID, kit.ID)
	require.NoError(t, err)
	require.Len(t, history, 2)
	// Свежий период — складской, держателя в нём нет; подписи ссылок в прошлой
	// выдаче резолвит SQL: клиент не тянет справочник пользователей ради строки
	// истории.
	assert.Empty(t, history[0].HolderFullName)
	assert.Equal(t, "ППРЗ", history[0].SiteName)
	assert.Equal(t, "Тестов Тест", history[1].HolderFullName)
	assert.Equal(t, "Тестов Тест", history[1].AssignedByName)

	// Последняя выдача читается тем же набором колонок, что и история. Регресс:
	// запрос собирался руками с неполными именами (`id`, `user_id`, …) поверх
	// JOIN'ов users/sites, и Postgres отвечал 42702 «column reference "id" is
	// ambiguous» — падала выдача единицы с autoStartOnFirstAssign и ручной запуск
	// периодической задачи (500).
	last, err := repo.GetLastAssignmentForEquipment(ctx, kit.ID)
	require.NoError(t, err)
	require.NotNil(t, last)
	assert.Equal(t, history[0].ID, last.ID)
	assert.Equal(t, siteID, *last.SiteID)
	assert.Equal(t, "ППРЗ", last.SiteName)

	// Нет выдач — nil без ошибки: сервис периодических задач на это опирается.
	none, err := repo.GetLastAssignmentForEquipment(ctx, comp.ID)
	require.NoError(t, err)
	assert.Nil(t, none)

	events, err := repo.GetEvents(ctx, f.realmID, kit.ID, 100, 0)
	require.NoError(t, err)
	require.Len(t, events, 1)
	assert.Equal(t, models.EquipmentEventComponentAdded, events[0].EventType)
	assert.Equal(t, "Тестов Тест", events[0].UserName)

	// Резолв подписей для снимка события: в запросе по id обязателен алиас
	// таблицы users — без него Postgres отвечает 42P01 «missing FROM-clause
	// entry for table "u"», и выдача падает с 500 (регресс, из-за которого
	// GetUserFullName собирал выражение по алиасу, а сам алиаса не объявлял).
	name, err := repo.GetUserFullName(ctx, f.userID)
	require.NoError(t, err)
	assert.Equal(t, "Тестов Тест", name)

	siteName, err := repo.GetSiteName(ctx, siteID)
	require.NoError(t, err)
	assert.Equal(t, "ППРЗ", siteName)

	// Акт.
	tx, err = repo.BeginTx(ctx)
	require.NoError(t, err)
	seq, err := repo.NextActSeq(ctx, tx, f.realmID)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, seq, 1)
	require.NoError(t, repo.CreateAct(ctx, tx, &models.EquipmentAct{
		RealmID: f.realmID, Number: "АКТ-2026-0001", KitEquipmentID: &kit.ID,
		RecipientUserID: &f.userID, IssuedBy: &f.userID, IssuedAt: now,
		Content: []byte(`[{"name":"Комплект A"}]`),
	}))
	require.NoError(t, tx.Commit(ctx))

	acts, total, err := repo.GetActs(ctx, &models.EquipmentActsFilter{RealmID: f.realmID, Limit: 10})
	require.NoError(t, err)
	assert.Equal(t, 1, total)
	require.Len(t, acts, 1)
	act, err := repo.GetActByID(ctx, &models.GetEquipmentActByIDDTO{ID: acts[0].ID, RealmID: f.realmID})
	require.NoError(t, err)
	assert.Equal(t, "АКТ-2026-0001", act.Number)

	// Закрытие состава.
	tx, err = repo.BeginTx(ctx)
	require.NoError(t, err)
	require.NoError(t, repo.CloseOpenByComponent(ctx, tx, comp.ID, &f.userID, "разборка", nil))
	require.NoError(t, tx.Commit(ctx))

	members, err = repo.GetOpenComposition(ctx, kit.ID)
	require.NoError(t, err)
	assert.Empty(t, members)

	compHistory, err := repo.GetCompositionHistory(ctx, kit.ID)
	require.NoError(t, err)
	require.Len(t, compHistory, 1)
	require.NotNil(t, compHistory[0].EndedAt)
	assert.Equal(t, "Модуль памяти", compHistory[0].ComponentName)
	assert.Equal(t, "Тестов Тест", compHistory[0].StartedByName)
	assert.Equal(t, "Тестов Тест", compHistory[0].EndedByName)
}

// TestEquipmentRepo_InventoryNumberCounter проверяет счётчик инвентарных номеров
// на реальном upsert: серии независимы, а откат транзакции возвращает счётчик
// назад — номер не «сгорает» при неудачном создании.
func TestEquipmentRepo_InventoryNumberCounter(t *testing.T) {
	pool := itPool(t)
	f := newEqFixture(t, pool)
	ctx := context.Background()

	repo := NewEquipmentRepo(pool, NewTransactionRepo(pool))

	tx, err := repo.BeginTx(ctx)
	require.NoError(t, err)
	first, err := repo.NextInventoryNumber(ctx, tx, f.realmID, models.InventorySeriesUnit)
	require.NoError(t, err)
	second, err := repo.NextInventoryNumber(ctx, tx, f.realmID, models.InventorySeriesUnit)
	require.NoError(t, err)
	kit, err := repo.NextInventoryNumber(ctx, tx, f.realmID, models.InventorySeriesKit)
	require.NoError(t, err)
	require.NoError(t, tx.Commit(ctx))

	assert.Equal(t, 1, first)
	assert.Equal(t, 2, second)
	assert.Equal(t, 1, kit, "у серии комплектов свой счётчик")

	// Откат не «сжигает» номер: счётчик откатывается вместе с транзакцией.
	tx, err = repo.BeginTx(ctx)
	require.NoError(t, err)
	_, err = repo.NextInventoryNumber(ctx, tx, f.realmID, models.InventorySeriesUnit)
	require.NoError(t, err)
	require.NoError(t, tx.Rollback(ctx))

	tx, err = repo.BeginTx(ctx)
	require.NoError(t, err)
	third, err := repo.NextInventoryNumber(ctx, tx, f.realmID, models.InventorySeriesUnit)
	require.NoError(t, err)
	require.NoError(t, tx.Commit(ctx))
	assert.Equal(t, 3, third, "после отката следующий номер — 3, а не 4")
}

// TestEquipmentRepo_InventoryNumberExists проверяет проверку занятости номера:
// сервис опирается на неё, чтобы пропустить значение, занятое ручным вводом.
func TestEquipmentRepo_InventoryNumberExists(t *testing.T) {
	pool := itPool(t)
	f := newEqFixture(t, pool)
	ctx := context.Background()

	repo := NewEquipmentRepo(pool, NewTransactionRepo(pool))

	exists, err := repo.InventoryNumberExists(ctx, nil, f.realmID, "000001")
	require.NoError(t, err)
	assert.False(t, exists)

	dto := newEquipmentDTO(f, &f.typeID, "Ноутбук с номером")
	dto.InventoryNumber = eqString("000001")
	_, err = repo.Create(ctx, nil, dto)
	require.NoError(t, err)

	exists, err = repo.InventoryNumberExists(ctx, nil, f.realmID, "000001")
	require.NoError(t, err)
	assert.True(t, exists)

	// Номер уникален в пределах реалма: в другом реалме то же значение свободно.
	other := newEqFixture(t, pool)
	exists, err = repo.InventoryNumberExists(ctx, nil, other.realmID, "000001")
	require.NoError(t, err)
	assert.False(t, exists, "уникальность номера — в пределах реалма")
}

// TestEquipmentRepo_ShopOrder проверяет реквизиты закупки: shop/order_number
// читаются и пишутся вместе с единицей, а название магазина из формы (freeSolo)
// попадает в справочник подсказок. Пустой магазин в справочник не добавляется,
// повторное сохранение того же названия не падает на уникальности (upsert).
func TestEquipmentRepo_ShopOrder(t *testing.T) {
	pool := itPool(t)
	f := newEqFixture(t, pool)
	ctx := context.Background()

	repo := NewEquipmentRepo(pool, NewTransactionRepo(pool))

	dto := newEquipmentDTO(f, &f.typeID, "Ноутбук из DNS")
	dto.Shop = eqString("DNS")
	dto.OrderNumber = eqString("DNS-2024-77312")
	unit, err := repo.Create(ctx, nil, dto)
	require.NoError(t, err)

	assert.Equal(t, "DNS", *unit.Shop)
	assert.Equal(t, "DNS-2024-77312", *unit.OrderNumber)

	// Create добавил магазин в справочник той же транзакцией.
	shops, err := repo.GetShops(ctx, &models.GetEquipmentShopsDTO{RealmID: f.realmID})
	require.NoError(t, err)
	require.Len(t, shops, 1)
	assert.Equal(t, "DNS", shops[0].Name)

	// Второе сохранение с тем же названием не падает (ON CONFLICT DO NOTHING).
	second := newEquipmentDTO(f, &f.typeID, "Мышь")
	second.Shop = eqString("DNS")
	_, err = repo.Create(ctx, nil, second)
	require.NoError(t, err)

	shops, err = repo.GetShops(ctx, &models.GetEquipmentShopsDTO{RealmID: f.realmID})
	require.NoError(t, err)
	assert.Len(t, shops, 1, "повторное название не дублируется")

	// Пустой магазин справочник не трогает (Shop == nil).
	third := newEquipmentDTO(f, &f.typeID, "Клавиатура")
	third.Shop = eqString("")
	_, err = repo.Create(ctx, nil, third)
	require.NoError(t, err)

	// Правка меняет реквизиты и добавляет новый магазин.
	upd := newEquipmentDTO(f, &f.typeID, "Ноутбук из DNS")
	upd.ID = &unit.ID
	upd.Shop = eqString("Ситилинк")
	upd.OrderNumber = eqString("S-42")
	updated, err := repo.Update(ctx, nil, upd)
	require.NoError(t, err)
	assert.Equal(t, "Ситилинк", *updated.Shop)
	assert.Equal(t, "S-42", *updated.OrderNumber)

	shops, err = repo.GetShops(ctx, &models.GetEquipmentShopsDTO{RealmID: f.realmID})
	require.NoError(t, err)
	assert.Len(t, shops, 2)
}

// TestEquipmentRepo_SearchByOrderNumber проверяет, что подстрочный поиск находит
// единицу и её комплектующие по номеру заказа. Закупка — реквизит каждой единицы,
// поэтому по одному заказу должны находиться и родитель, и его состав; формула
// поиска одна на плоский список (Get) и дерево (GetTree), иначе «нашлось в списке,
// но не в дереве» — регресс.
func TestEquipmentRepo_SearchByOrderNumber(t *testing.T) {
	pool := itPool(t)
	f := newEqFixture(t, pool)
	ctx := context.Background()

	repo := NewEquipmentRepo(pool, NewTransactionRepo(pool))

	// Родитель и комплектующее — из одного заказа.
	parent := newEquipmentDTO(f, &f.typeID, "Системный блок")
	parent.OrderNumber = eqString("ORD-777")
	parentUnit, err := repo.Create(ctx, nil, parent)
	require.NoError(t, err)

	child := newEquipmentDTO(f, &f.kitType, "Модуль памяти")
	child.OrderNumber = eqString("ORD-777")
	child.ParentID = &parentUnit.ID
	_, err = repo.Create(ctx, nil, child)
	require.NoError(t, err)

	// Единица из другого заказа — в выдачу не попадает.
	other := newEquipmentDTO(f, &f.typeID, "Ноутбук")
	other.OrderNumber = eqString("ORD-999")
	_, err = repo.Create(ctx, nil, other)
	require.NoError(t, err)

	search := "ORD-777"

	// Плоский список: и родитель, и комплектующее.
	items, total, err := repo.Get(ctx, &models.EquipmentFilter{RealmID: f.realmID, Search: &search, Limit: 50})
	require.NoError(t, err)
	names := make([]string, 0, len(items))
	for _, item := range items {
		names = append(names, item.Name)
	}
	assert.ElementsMatch(t, []string{"Системный блок", "Модуль памяти"}, names)
	assert.Equal(t, 2, total)

	// Дерево, корни: находится родитель (комплектующее — не корень, у него есть parent).
	roots, rootTotal, err := repo.GetTree(ctx, &models.GetEquipmentTreeDTO{RealmID: f.realmID, Search: &search, Limit: 50})
	require.NoError(t, err)
	require.Len(t, roots, 1)
	assert.Equal(t, "Системный блок", roots[0].Equipment.Name)
	assert.Equal(t, 1, rootTotal)

	// Дети узла с тем же поиском: находится комплектующее по номеру заказа.
	children, _, err := repo.GetTree(ctx, &models.GetEquipmentTreeDTO{RealmID: f.realmID, ParentID: &parentUnit.ID, Search: &search})
	require.NoError(t, err)
	require.Len(t, children, 1)
	assert.Equal(t, "Модуль памяти", children[0].Equipment.Name)

	// Поиск, который ни с чем не совпадает по номеру заказа, но совпадает по имени,
	// тоже работает — формула не свелась к одному полю.
	byName := "Ноутбук"
	onlyName, _, err := repo.Get(ctx, &models.EquipmentFilter{RealmID: f.realmID, Search: &byName})
	require.NoError(t, err)
	require.Len(t, onlyName, 1)
	assert.Equal(t, "Ноутбук", onlyName[0].Name)
}

// TestEquipmentRepo_RowMapping проверяет чтение единицы по именам колонок:
// подписи справочников (тип, площадка, ФИО держателя) попадают в свои поля, а
// отсутствие связи даёт пустую строку, а не NULL. Здесь же — тотал страницы:
// COUNT(*) OVER() едет вместе со строкой.
func TestEquipmentRepo_RowMapping(t *testing.T) {
	pool := itPool(t)
	f := newEqFixture(t, pool)
	ctx := context.Background()

	repo := NewEquipmentRepo(pool, NewTransactionRepo(pool))

	siteID := uuid.New()
	_, err := pool.Exec(ctx, `INSERT INTO sites (id, name) VALUES ($1, $2)`, siteID, "Склад-2")
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM sites WHERE id = $1`, siteID) })

	// Единица с площадкой и держателем: подписи справочников заполнены.
	withRefs := newEquipmentDTO(f, &f.typeID, "С терминалом")
	withRefs.SiteID = &siteID
	withRefs.HolderUserID = &f.userID
	created, err := repo.Create(ctx, nil, withRefs)
	require.NoError(t, err)

	assert.Equal(t, "Ноутбук", created.TypeName)
	assert.Equal(t, models.EquipmentTypeDevice, created.TypeKind)
	assert.Equal(t, "Склад-2", created.SiteName)
	assert.Equal(t, "Тестов Тест", created.HolderFullName)
	assert.Equal(t, "{}", string(created.Specs))

	// Единица без площадки: подпись площадки — пустая строка, а не NULL.
	// CHECK требует площадку или держателя, поэтому держим свободного
	// держателя; newEquipmentDTO по умолчанию подставляет площадку фикстуры.
	plain := newEquipmentDTO(f, &f.kitType, "Модуль")
	plain.SiteID, plain.LocationID = nil, nil
	plain.HolderName = eqString("Вне площадки")
	createdPlain, err := repo.Create(ctx, nil, plain)
	require.NoError(t, err)
	assert.Equal(t, "RAM", createdPlain.TypeName)
	assert.Equal(t, models.EquipmentTypeComponent, createdPlain.TypeKind)
	assert.Empty(t, createdPlain.SiteName)
	assert.Empty(t, createdPlain.HolderFullName)

	// У комплекта типа нет: type_id — NULL, подписи типа — пустые.
	kit, err := repo.Create(ctx, nil, newEquipmentDTO(f, nil, "Комплект"))
	require.NoError(t, err)
	assert.Nil(t, kit.TypeID)
	assert.Empty(t, kit.TypeName)
	assert.Empty(t, kit.TypeKind)

	// Тотал страницы едет вместе со строкой (COUNT(*) OVER()).
	items, total, err := repo.Get(ctx, &models.EquipmentFilter{RealmID: f.realmID, Limit: 50})
	require.NoError(t, err)
	assert.Len(t, items, 3)
	assert.Equal(t, 3, total)
}

// TestEquipmentRepo_GetStatsQuantity закрепляет счётчик шапки на реальном SQL:
// количественные позиции считаются по остатку (а не по одной карточке), дробные
// тысячные не округляются вверх, а количественная периферия попадает в запас.
func TestEquipmentRepo_GetStatsQuantity(t *testing.T) {
	pool := itPool(t)
	f := newEqFixture(t, pool)
	ctx := context.Background()

	consumableTypeID, peripheryTypeID := uuid.New(), uuid.New()
	_, err := pool.Exec(ctx, `INSERT INTO equipment_types (id, realm_id, name, kind, quantity_tracked, unit)
		VALUES ($1, $2, 'Бумага', 'consumable', true, 'piece'),
		       ($3, $2, 'Кабель', 'periphery', true, 'meter')`,
		consumableTypeID, f.realmID, peripheryTypeID)
	require.NoError(t, err)

	repo := NewEquipmentRepo(pool, NewTransactionRepo(pool))
	upsert := func(typeID uuid.UUID, name string, quantity int64) {
		status := models.EquipmentStatusInStock
		if quantity == 0 {
			status = models.EquipmentStatusOutOfStock
		}
		// vendor/model намеренно пустые: NOT NULL-колонки не должны
		// превращаться в NULL при вставке количественной позиции.
		_, _, err := repo.UpsertQuantity(ctx, nil, &models.EquipmentDTO{
			RealmID: f.realmID, TypeID: &typeID, Name: name,
			SiteID: &f.siteID, Status: status,
		}, quantity, false)
		require.NoError(t, err)
	}
	upsert(consumableTypeID, "Бумага А4", 12_500)
	upsert(peripheryTypeID, "Кабель USB", 2_700)
	upsert(consumableTypeID, "Тонер", 0) // «Закончился» — в запасе не участвует, но в выборке есть

	// Обычная карточка комплектующего по-прежнему даёт одну единицу запаса.
	_, err = repo.Create(ctx, nil, newEquipmentDTO(f, &f.kitType, "Модуль памяти"))
	require.NoError(t, err)

	var emptyStatus models.EquipmentStatus
	err = pool.QueryRow(ctx, `SELECT status FROM equipment WHERE realm_id = $1 AND name = 'Тонер'`, f.realmID).Scan(&emptyStatus)
	require.NoError(t, err)
	assert.Equal(t, models.EquipmentStatusOutOfStock, emptyStatus)

	stats, err := repo.GetStats(ctx, f.realmID)
	require.NoError(t, err)
	assert.Equal(t, 4, stats.Units, "три количественные позиции и одна обычная")
	assert.Equal(t, 0, stats.Kits)
	assert.Equal(t, 16, stats.StockParts, "1 карточка + floor((12500+2700)/1000) = 16")
}
