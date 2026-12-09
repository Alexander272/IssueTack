package equipment

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/Alexander272/IssueTrack/backend/internal/services/mocks"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeStockRepo — минимальный двойник репозитория для количественного учёта.
// Состояние и ключ слития живут в памяти; блокировка имитирует транзакционную
// сериализацию, чтобы тест параллельного прихода проверял именно сервис.
type fakeStockRepo struct {
	repository.Equipment

	mu        sync.Mutex
	items     map[string]*models.Equipment
	movements []*models.EquipmentStockMovement
	events    []*models.EquipmentEvent
	typeItem  *models.EquipmentType
	typeCount int
}

func newFakeStockRepo() *fakeStockRepo {
	typeID := uuid.New()
	return &fakeStockRepo{
		items: map[string]*models.Equipment{},
		typeItem: &models.EquipmentType{
			ID: typeID, Name: "Расходник", Kind: models.EquipmentTypeConsumable,
			QuantityTracked: true, Unit: models.EquipmentUnitPiece,
		},
	}
}

func (f *fakeStockRepo) GetTypeByID(_ context.Context, _ *models.GetEquipmentTypeByIdDTO) (*models.EquipmentType, error) {
	return f.typeItem, nil
}

// GetTypes нужен импорту: справочник типов загружается один раз на файл.
func (f *fakeStockRepo) GetTypes(_ context.Context, _ *models.GetEquipmentTypesDTO) ([]*models.EquipmentType, error) {
	return []*models.EquipmentType{f.typeItem}, nil
}

func (f *fakeStockRepo) CountByType(_ context.Context, _, _ uuid.UUID) (int, error) {
	return f.typeCount, nil
}

func (f *fakeStockRepo) GetByID(_ context.Context, req *models.GetEquipmentByIdDTO) (*models.Equipment, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, item := range f.items {
		if item.ID == req.ID {
			copy := *item
			return &copy, nil
		}
	}
	return nil, models.ErrNotFound
}

func (f *fakeStockRepo) UpsertQuantity(_ context.Context, _ repository.Tx, dto *models.EquipmentDTO, quantity int64, set bool) (*models.Equipment, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	key := mergeKey(dto)
	item, ok := f.items[key]
	if !ok {
		item = &models.Equipment{
			ID: uuid.New(), RealmID: dto.RealmID, TypeID: dto.TypeID, Name: dto.Name,
			Vendor: dto.Vendor, Model: dto.Model, SiteID: dto.SiteID, LocationID: dto.LocationID,
			Status: models.EquipmentStatusInStock, Unit: f.typeItem.Unit, QuantityTracked: true,
		}
		f.items[key] = item
	}
	if set {
		item.QuantityMilli = quantity
	} else {
		item.QuantityMilli += quantity
	}
	item.Quantity = models.FormatQuantity(item.QuantityMilli)
	item.Status = models.EquipmentStatusInStock
	if item.QuantityMilli == 0 {
		item.Status = models.EquipmentStatusOutOfStock
	}
	copy := *item
	return &copy, !ok, nil
}

func (f *fakeStockRepo) FindByMergeKey(_ context.Context, _ repository.Tx, _ uuid.UUID, exclude uuid.UUID, key string) (*uuid.UUID, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	item, ok := f.items[key]
	if !ok || item.ID == exclude {
		return nil, nil
	}
	id := item.ID
	return &id, nil
}

func (f *fakeStockRepo) LockQuantity(_ context.Context, _ repository.Tx, _, id uuid.UUID) (*models.Equipment, error) {
	return f.GetByID(context.Background(), &models.GetEquipmentByIdDTO{ID: id})
}

func (f *fakeStockRepo) ChangeQuantity(_ context.Context, _ repository.Tx, _, id uuid.UUID, delta int64) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, item := range f.items {
		if item.ID != id {
			continue
		}
		after := item.QuantityMilli + delta
		if after < 0 {
			return 0, models.ErrEquipmentInsufficientQuantity
		}
		item.QuantityMilli = after
		return after, nil
	}
	return 0, models.ErrNotFound
}

func (f *fakeStockRepo) SetStatus(_ context.Context, _ repository.Tx, _, id uuid.UUID, status models.EquipmentStatus) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, item := range f.items {
		if item.ID == id {
			item.Status = status
			return nil
		}
	}
	return models.ErrNotFound
}

func (f *fakeStockRepo) CreateMovement(_ context.Context, _ repository.Tx, m *models.EquipmentStockMovement) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	// Настоящий репозиторий форматирует тысячные при чтении; здесь делаем то же,
	// чтобы тест проверял контракт JSON, а не внутренние поля.
	m.Quantity = models.FormatQuantity(m.QuantityMilli)
	m.QuantityAfter = models.FormatQuantity(m.AfterMilli)
	f.movements = append(f.movements, m)
	return nil
}

func (f *fakeStockRepo) GetMovements(_ context.Context, _, _ uuid.UUID) ([]*models.EquipmentStockMovement, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]*models.EquipmentStockMovement(nil), f.movements...), nil
}

func (f *fakeStockRepo) CreateEvent(_ context.Context, _ repository.Tx, e *models.EquipmentEvent) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.events = append(f.events, e)
	return nil
}

func (f *fakeStockRepo) LockQuantityKey(_ context.Context, _ repository.Tx, _ string) error {
	return nil // UpsertQuantity в фейке уже сериализован f.mu
}

func (f *fakeStockRepo) UpdateType(_ context.Context, dto *models.EquipmentTypeDTO) error {
	f.typeItem.QuantityTracked = dto.QuantityTracked
	f.typeItem.Unit = dto.Unit
	return nil
}

func newStockService(repo *fakeStockRepo) *EquipmentService {
	return NewEquipmentService(&EquipmentDeps{Repo: repo, TxManager: &mocks.MockTransactionManager{}})
}

func ptrString(value string) *string { return &value }

func quantityDTO(realmID, typeID uuid.UUID, name, vendor, quantity string) *models.CreateQuantityEquipmentDTO {
	return &models.CreateQuantityEquipmentDTO{
		RealmID: realmID, TypeID: &typeID, Name: name, Vendor: vendor,
		Quantity: quantity, Actor: &models.Actor{ID: uuid.New()},
	}
}

func TestEquipmentQuantity_CreateMergeAndMovement(t *testing.T) {
	repo := newFakeStockRepo()
	service := newStockService(repo)
	realmID, typeID := uuid.New(), repo.typeItem.ID
	ctx := context.Background()

	first, err := service.CreateQuantity(ctx, quantityDTO(realmID, typeID, "Картридж HP 85A", "HP", "12.500"))
	require.NoError(t, err)
	assert.False(t, first.Merged)
	assert.Equal(t, "12.500", first.Equipment.Quantity)
	require.Len(t, repo.movements, 1)
	assert.Equal(t, models.EquipmentMovementIncome, repo.movements[0].MovementType)
	assert.Equal(t, "12.500", repo.movements[0].Quantity)
	assert.Equal(t, "12.500", repo.movements[0].QuantityAfter)

	// Регистр и пробелы в ключевых полях не мешают слитию, а остальные поля
	// новой формы (магазин, примечание) существующую карточку не меняют.
	secondDTO := quantityDTO(realmID, typeID, " картридж hp 85a ", "hp", "2.500")
	secondDTO.Shop = ptrString("другой магазин")
	secondDTO.Notes = "другое примечание"
	second, err := service.CreateQuantity(ctx, secondDTO)
	require.NoError(t, err)
	assert.True(t, second.Merged)
	assert.Equal(t, first.Equipment.ID, second.Equipment.ID)
	assert.Equal(t, "15.000", second.Equipment.Quantity)
	assert.Equal(t, "HP", second.Equipment.Vendor)
	require.Len(t, repo.movements, 2)
	assert.Equal(t, "2.500", repo.movements[1].Quantity)
	assert.Equal(t, "15.000", repo.movements[1].QuantityAfter)
}

func TestEquipmentQuantity_ParallelCreate(t *testing.T) {
	repo := newFakeStockRepo()
	service := newStockService(repo)
	realmID, typeID := uuid.New(), repo.typeItem.ID

	const calls = 12
	var wg sync.WaitGroup
	errs := make(chan error, calls)
	for i := 0; i < calls; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := service.CreateQuantity(context.Background(), quantityDTO(realmID, typeID, "Бумага А4", "SvetoCopy", "1"))
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}

	require.Len(t, repo.items, 1)
	for _, item := range repo.items {
		assert.Equal(t, int64(12_000), item.QuantityMilli)
		assert.Equal(t, "12.000", item.Quantity)
	}
	assert.Len(t, repo.movements, calls)
}

func TestEquipmentQuantity_AddWriteOffAndZeroStock(t *testing.T) {
	repo := newFakeStockRepo()
	service := newStockService(repo)
	realmID, typeID := uuid.New(), repo.typeItem.ID
	ctx := context.Background()

	created, err := service.CreateQuantity(ctx, quantityDTO(realmID, typeID, "Пленка", "3M", "3"))
	require.NoError(t, err)
	id := created.Equipment.ID

	_, err = service.WriteOffQuantity(ctx, &models.WriteOffQuantityDTO{
		ID: id, RealmID: realmID, Quantity: "1", Reason: "  ", Actor: &models.Actor{ID: uuid.New()},
	})
	assert.ErrorIs(t, err, models.ErrEquipmentWriteOffReasonEmpty)

	_, err = service.WriteOffQuantity(ctx, &models.WriteOffQuantityDTO{
		ID: id, RealmID: realmID, Quantity: "5", Reason: "порча", Actor: &models.Actor{ID: uuid.New()},
	})
	assert.ErrorIs(t, err, models.ErrEquipmentInsufficientQuantity)

	after, err := service.WriteOffQuantity(ctx, &models.WriteOffQuantityDTO{
		ID: id, RealmID: realmID, Quantity: "3", Reason: "израсходовано", Actor: &models.Actor{ID: uuid.New()},
	})
	require.NoError(t, err)
	assert.Equal(t, "0.000", after.Quantity)
	assert.Equal(t, models.EquipmentStatusOutOfStock, after.Status)

	last := repo.movements[len(repo.movements)-1]
	assert.Equal(t, models.EquipmentMovementWriteOff, last.MovementType)
	assert.Equal(t, "израсходовано", last.Reason)
	assert.Equal(t, "0.000", last.QuantityAfter)

	replenished, err := service.AddQuantity(ctx, &models.AddQuantityDTO{
		ID: id, RealmID: realmID, Quantity: "0.500", Actor: &models.Actor{ID: uuid.New()},
	})
	require.NoError(t, err)
	assert.Equal(t, "0.500", replenished.Quantity)
	assert.Equal(t, models.EquipmentStatusInStock, replenished.Status)
}

func TestEquipmentQuantity_ImportSetMode(t *testing.T) {
	repo := newFakeStockRepo()
	service := newStockService(repo)
	realmID, typeID := uuid.New(), repo.typeItem.ID
	dto := quantityDTO(realmID, typeID, "Тонер", "Kyocera", "10").ToEquipmentDTO()
	ctx := context.Background()

	first, err := service.ApplyQuantity(ctx, dto, "10", QuantityModeSet)
	require.NoError(t, err)
	require.Len(t, repo.movements, 1)
	assert.Equal(t, models.EquipmentMovementAdjustment, repo.movements[0].MovementType)
	assert.Equal(t, stockImportReason, repo.movements[0].Reason)
	require.Len(t, repo.events, 2, "создание карточки и установка остатка — разные события")
	assert.Equal(t, models.EquipmentEventStockAdjusted, repo.events[1].EventType)
	assert.Equal(t, "0.000", first.QuantityBefore, "отчёт импорта знает прежний остаток")

	_, err = service.ApplyQuantity(ctx, dto, "10", QuantityModeSet)
	require.NoError(t, err)
	assert.Len(t, repo.movements, 1, "повтор инвентаризации с тем же остатком не пишет движение")

	decreased, err := service.ApplyQuantity(ctx, dto, "4", QuantityModeSet)
	require.NoError(t, err)
	require.Len(t, repo.movements, 2)
	assert.Equal(t, models.EquipmentMovementAdjustment, repo.movements[1].MovementType)
	assert.Equal(t, stockImportReason, repo.movements[1].Reason)
	assert.Equal(t, "6.000", repo.movements[1].Quantity)
	assert.Equal(t, "4.000", repo.movements[1].QuantityAfter)
	assert.Equal(t, "10.000", decreased.QuantityBefore)

	stock, err := service.GetStock(ctx, realmID, repo.movements[1].EquipmentID)
	require.NoError(t, err)
	assert.Equal(t, "4.000", stock.Quantity)
	assert.Len(t, stock.Movements, 2)

	// Установка нуля — «Закончился», а не списание. Подъём из нуля возвращает
	// «На складе». Ноль разрешён только режиму set: приход нуля — ошибка.
	zero, err := service.ApplyQuantity(ctx, dto, "0", QuantityModeSet)
	require.NoError(t, err)
	assert.Equal(t, "0.000", zero.Equipment.Quantity)
	assert.Equal(t, models.EquipmentStatusOutOfStock, zero.Equipment.Status)
	require.Len(t, repo.movements, 3)
	assert.Equal(t, models.EquipmentMovementAdjustment, repo.movements[2].MovementType)
	assert.Equal(t, "4.000", repo.movements[2].Quantity)

	_, err = service.ApplyQuantity(ctx, dto, "0", QuantityModeIncome)
	assert.ErrorIs(t, err, models.ErrEquipmentInvalidQuantity)

	replenished, err := service.ApplyQuantity(ctx, dto, "2", QuantityModeSet)
	require.NoError(t, err)
	assert.Equal(t, models.EquipmentStatusInStock, replenished.Equipment.Status)
	assert.Equal(t, "2.000", replenished.Equipment.Quantity)
}

func TestEquipmentQuantity_RegularOperationsRejectQuantityType(t *testing.T) {
	repo := newFakeStockRepo()
	service := newStockService(repo)
	realmID := uuid.New()
	ctx := context.Background()

	dto := &models.EquipmentDTO{
		RealmID: realmID, TypeID: &repo.typeItem.ID, Name: "Расходник",
		Status: models.EquipmentStatusInStock, Actor: &models.Actor{ID: uuid.New()},
	}
	_, err := service.Create(ctx, &models.CreateEquipmentDTO{EquipmentDTO: *dto})
	assert.ErrorIs(t, err, models.ErrEquipmentQuantityMode)
	assert.Empty(t, repo.items)

	typeDTO := &models.EquipmentTypeDTO{
		ID: &[]uuid.UUID{uuid.New()}[0], RealmID: realmID, Name: "Устройство",
		Kind: models.EquipmentTypeDevice, QuantityTracked: true,
	}
	assert.ErrorIs(t, service.CreateType(ctx, typeDTO), models.ErrInvalidInput)

	repo.typeCount = 1
	typeDTO = &models.EquipmentTypeDTO{
		ID: &repo.typeItem.ID, RealmID: realmID, Name: "Расходник",
		Kind: models.EquipmentTypeConsumable, QuantityTracked: false, Unit: models.EquipmentUnitMeter,
	}
	assert.ErrorIs(t, service.UpdateType(ctx, typeDTO), models.ErrEquipmentQuantityModeChange)

	repo.typeCount = 0
	typeDTO.Unit = "" // форма не прислала единицу — прежняя сохраняется
	assert.NoError(t, service.UpdateType(ctx, typeDTO))
	assert.Equal(t, models.EquipmentUnitPiece, repo.typeItem.Unit, "пустая единица измерения не сбрасывает прежнюю")
}

func TestEquipmentQuantity_AggregateImportRows(t *testing.T) {
	repo := newFakeStockRepo()
	columns, err := mapImportColumns([]string{
		"Наименование", "Тип", "Производитель", "Модель", "Площадка", "Локация", "Количество",
	})
	require.NoError(t, err)
	siteID := uuid.New()
	refs := &importRefs{
		types:     map[string]*models.EquipmentType{"расходник": repo.typeItem},
		sites:     map[string]*models.Site{"офис": {ID: siteID}},
		locations: map[uuid.UUID]map[string]*models.SiteLocation{},
	}
	table := &importTable{rows: [][]string{
		{"Бумага А4", "Расходник", "SvetoCopy", "A4", "Офис", "", "1.500"},
		{" БУМАГА А4 ", "расходник", "svetocopy", "a4", "офис", "", "2.250"},
	}}

	quantities := aggregateImportQuantities(columns, table, refs, QuantityModeIncome)
	require.Len(t, quantities, 1)
	for _, quantity := range quantities {
		assert.Equal(t, "3.750", quantity)
	}
}

func TestEquipmentQuantity_ParseQuantity(t *testing.T) {
	value, err := models.ParseQuantity("12.5")
	require.NoError(t, err)
	assert.Equal(t, int64(12_500), value)
	assert.Equal(t, "12.500", models.FormatQuantity(value))

	for _, raw := range []string{"", "abc", "-1", "1.0001", "1.2.3"} {
		_, err := models.ParseQuantity(raw)
		assert.True(t, err != nil, "ожидалась ошибка для %q", raw)
	}
}

func TestEquipmentQuantity_WriteOffWithoutStockType(t *testing.T) {
	repo := newFakeStockRepo()
	repo.typeItem.QuantityTracked = false
	service := newStockService(repo)
	_, err := service.CreateQuantity(context.Background(), quantityDTO(uuid.New(), repo.typeItem.ID, "Ноутбук", "Dell", "1"))
	assert.True(t, errors.Is(err, models.ErrEquipmentQuantityMode))
}

// TestEquipmentQuantity_UpdateDuplicate закрепляет: ключевые поля карточки
// править можно, но результат не должен совпасть с другой позицией. Автослитие
// двух существующих карточек невозможно — сервер возвращает EQ032.
func TestEquipmentQuantity_UpdateDuplicate(t *testing.T) {
	repo := newFakeStockRepo()
	service := newStockService(repo)
	realmID, typeID := uuid.New(), repo.typeItem.ID
	ctx := context.Background()

	first, err := service.CreateQuantity(ctx, quantityDTO(realmID, typeID, "Картридж HP", "HP", "1"))
	require.NoError(t, err)
	_, err = service.CreateQuantity(ctx, quantityDTO(realmID, typeID, "Картридж Canon", "Canon", "1"))
	require.NoError(t, err)

	update := &models.EquipmentDTO{
		ID: &first.Equipment.ID, RealmID: realmID, TypeID: &typeID,
		// Регистр и пробелы не спасают: ключ нормализуется так же, как в БД.
		Name: " картридж canon ", Vendor: " canon ", Status: models.EquipmentStatusInStock,
		Actor: &models.Actor{ID: uuid.New()},
	}
	_, err = service.Update(ctx, update)
	assert.ErrorIs(t, err, models.ErrEquipmentQuantityDuplicate)

	// Тип количественной карточки менять нельзя: иначе денормализованный
	// quantity_tracked разойдётся со справочником.
	otherType := uuid.New()
	update.TypeID = &otherType
	update.Name = "Уникальное название"
	_, err = service.Update(ctx, update)
	assert.ErrorIs(t, err, models.ErrEquipmentQuantityMode)
}

// TestEquipmentQuantity_ImportModes проверяет полный путь импорта: дубли одного
// ключа внутри файла складываются, по умолчанию остаток устанавливается (повтор
// файла не удваивает количество), а явный «приход» прибавляет.
func TestEquipmentQuantity_ImportModes(t *testing.T) {
	ctx := context.Background()
	csvData := strings.Join([]string{
		"Наименование;Тип;Производитель;Площадка;Количество",
		"Бумага А4;Расходник;SvetoCopy;Офис;1.500",
		" бумага а4 ;расходник; svetocopy ;офис;2.250",
	}, "\n")
	siteID, realmID := uuid.New(), uuid.New()
	actor := &models.Actor{ID: uuid.New()}

	newImport := func(repo *fakeStockRepo) *EquipmentImportService {
		return NewEquipmentImportService(&EquipmentImportDeps{
			Equipment: newStockService(repo),
			Sites:     &fakeImportSitesRepo{sites: []*models.Site{{ID: siteID, Name: "Офис"}}},
			Users:     &fakeImportUsersRepo{},
		})
	}
	run := func(svc *EquipmentImportService, mode string) *models.EquipmentImportResult {
		result, err := svc.Import(ctx, &models.EquipmentImportDTO{
			RealmID: realmID, FileName: "stock.csv", File: strings.NewReader(csvData),
			QuantityMode: mode, Actor: actor,
		})
		require.NoError(t, err)
		return result
	}
	assertQuantity := func(t *testing.T, repo *fakeStockRepo, expected int64) {
		t.Helper()
		require.Len(t, repo.items, 1, "дубли внутри файла — одна карточка")
		for _, item := range repo.items {
			assert.Equal(t, expected, item.QuantityMilli)
		}
	}

	// По умолчанию режим «установить остаток»: две строки одного товара —
	// одна карточка с суммарным количеством и одним движением. Повтор файла
	// инвентаризации движения не пишет.
	setRepo := newFakeStockRepo()
	setSvc := newImport(setRepo)
	setResult := run(setSvc, "")
	require.Equal(t, 1, setResult.Total, "дубли внутри файла не считаются за две позиции")
	assert.Equal(t, 1, setResult.Created)
	assert.Equal(t, 0, setResult.Failed)
	assertQuantity(t, setRepo, 3_750)
	require.Len(t, setRepo.movements, 1)
	assert.Equal(t, "3.750", setRepo.movements[0].Quantity)
	assert.Equal(t, models.EquipmentMovementAdjustment, setRepo.movements[0].MovementType)
	require.Len(t, setResult.Rows, 1)
	assert.Equal(t, "0.000", setResult.Rows[0].QuantityBefore)
	assert.Equal(t, "3.750", setResult.Rows[0].QuantityAfter)
	_, err := setSvc.Import(ctx, &models.EquipmentImportDTO{
		RealmID: realmID, FileName: "stock.csv", File: strings.NewReader(csvData), Actor: actor,
	})
	require.NoError(t, err)
	assertQuantity(t, setRepo, 3_750)
	assert.Len(t, setRepo.movements, 1, "повтор инвентаризации с тем же остатком не пишет движение")

	// Явный приход: тот же файл добавляет количество к уже существующей карточке.
	incomeRepo := newFakeStockRepo()
	incomeSvc := newImport(incomeRepo)
	incomeResult := run(incomeSvc, string(QuantityModeIncome))
	require.Equal(t, 1, incomeResult.Total)
	assertQuantity(t, incomeRepo, 3_750)
	require.Len(t, incomeRepo.movements, 1)
	run(incomeSvc, string(QuantityModeIncome))
	assertQuantity(t, incomeRepo, 7_500)
	assert.Len(t, incomeRepo.movements, 2)
}

// TestEquipmentQuantity_ImportZeroRestocks закрепляет нулевой остаток как
// нормальное состояние инвентаризации: статус «Закончился», но карточку можно
// пополнить, и отчёт показывает оба значения.
func TestEquipmentQuantity_ImportZeroRestocks(t *testing.T) {
	ctx := context.Background()
	siteID, realmID := uuid.New(), uuid.New()
	repo := newFakeStockRepo()
	svc := NewEquipmentImportService(&EquipmentImportDeps{
		Equipment: newStockService(repo),
		Sites:     &fakeImportSitesRepo{sites: []*models.Site{{ID: siteID, Name: "Офис"}}},
		Users:     &fakeImportUsersRepo{},
	})
	zeroCSV := "Наименование;Тип;Площадка;Количество\nБумага А4;Расходник;Офис;0\n"
	result, err := svc.Import(ctx, &models.EquipmentImportDTO{
		RealmID: realmID, FileName: "zero.csv", File: strings.NewReader(zeroCSV),
		Actor: &models.Actor{ID: uuid.New()},
	})
	require.NoError(t, err)
	require.Len(t, repo.items, 1)
	for _, item := range repo.items {
		assert.Equal(t, int64(0), item.QuantityMilli)
		assert.Equal(t, models.EquipmentStatusOutOfStock, item.Status)
	}
	assert.Equal(t, "0.000", result.Rows[0].QuantityBefore)

	restockCSV := strings.Replace(zeroCSV, ";0\n", ";3\n", 1)
	_, err = svc.Import(ctx, &models.EquipmentImportDTO{
		RealmID: realmID, FileName: "restock.csv", File: strings.NewReader(restockCSV),
		Actor: &models.Actor{ID: uuid.New()},
	})
	require.NoError(t, err)
	for _, item := range repo.items {
		assert.Equal(t, int64(3_000), item.QuantityMilli)
		assert.Equal(t, models.EquipmentStatusInStock, item.Status)
	}
	require.Len(t, repo.movements, 1)
	assert.Equal(t, models.EquipmentMovementAdjustment, repo.movements[0].MovementType)
	assert.Equal(t, "3.000", repo.movements[0].Quantity)
}

// TestEquipmentQuantity_NormalizeWhitespace проверяет, что неразрывные пробелы
// и табуляции из Excel не разводят одинаковые позиции по разным карточкам.
func TestEquipmentQuantity_NormalizeWhitespace(t *testing.T) {
	repo := newFakeStockRepo()
	service := newStockService(repo)
	realmID, typeID := uuid.New(), repo.typeItem.ID
	ctx := context.Background()

	first, err := service.CreateQuantity(ctx, quantityDTO(realmID, typeID, "Бумага\u00a0А4", "\tSvetoCopy\t", "1"))
	require.NoError(t, err)
	assert.Equal(t, "Бумага А4", first.Equipment.Name)
	assert.Equal(t, "SvetoCopy", first.Equipment.Vendor)

	second, err := service.CreateQuantity(ctx, quantityDTO(realmID, typeID, "Бумага А4", "SvetoCopy", "2"))
	require.NoError(t, err)
	assert.True(t, second.Merged)
	assert.Equal(t, first.Equipment.ID, second.Equipment.ID)
	assert.Equal(t, "3.000", second.Equipment.Quantity)
}

func TestEquipmentQuantity_UnitChangeWithItems(t *testing.T) {
	repo := newFakeStockRepo()
	repo.typeCount = 1
	service := newStockService(repo)
	dto := &models.EquipmentTypeDTO{
		ID: &repo.typeItem.ID, RealmID: uuid.New(), Name: "Расходник",
		Kind: models.EquipmentTypeConsumable, QuantityTracked: true, Unit: models.EquipmentUnitMeter,
	}
	assert.ErrorIs(t, service.UpdateType(context.Background(), dto), models.ErrEquipmentUnitChange)
}
