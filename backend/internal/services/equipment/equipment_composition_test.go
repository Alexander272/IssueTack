package equipment

import (
	"context"
	"testing"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/Alexander272/IssueTrack/backend/internal/services/mocks"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeCompositionRepo подменяет методы, нужные составу логического комплекта:
// сам комплект, составные единицы и открытые членства. Проверяется доменное
// правило «в комплект входят только устройства и периферия».
type fakeCompositionRepo struct {
	repository.Equipment

	kit *models.Equipment
	// units — составные единицы по id (GetByID отдаёт их как компоненты).
	units map[uuid.UUID]*models.Equipment
	// openByComponent — открытые членства компонентов.
	openByComponent map[uuid.UUID]*models.KitComposition

	opened []*models.KitComposition
	// lastEnd — ended_at последней закрытой записи состава (граница бэкдейта).
	lastEnd *time.Time
	events  []*models.EquipmentEvent
	// updates — сохранённые обновления единицы (физический состав через Update).
	updates []*models.EquipmentDTO
	// kitReads — сколько раз GetByID вернул комплект (для диагностики).
	kitReads int
}

func (f *fakeCompositionRepo) GetByID(_ context.Context, req *models.GetEquipmentByIdDTO) (*models.Equipment, error) {
	if f.kit != nil && req.ID == f.kit.ID {
		f.kitReads++
		kit := *f.kit
		kit.RealmID = req.RealmID
		return &kit, nil
	}
	if unit, ok := f.units[req.ID]; ok {
		copied := *unit
		return &copied, nil
	}
	return nil, models.ErrNotFound
}

func (f *fakeCompositionRepo) GetOpenByComponent(_ context.Context, componentID uuid.UUID) (*models.KitComposition, error) {
	if open, ok := f.openByComponent[componentID]; ok {
		return open, nil
	}
	return nil, models.ErrNotFound
}

func (f *fakeCompositionRepo) OpenComposition(_ context.Context, _ repository.Tx, c *models.KitComposition) error {
	f.opened = append(f.opened, c)
	return nil
}

func (f *fakeCompositionRepo) GetLastClosedCompositionEnd(_ context.Context, _ uuid.UUID) (*time.Time, error) {
	return f.lastEnd, nil
}

func (f *fakeCompositionRepo) CloseOpenByComponent(_ context.Context, _ repository.Tx, componentID uuid.UUID, _ *uuid.UUID, _ string, _ *uuid.UUID) error {
	delete(f.openByComponent, componentID)
	return nil
}

// Create — для теста создания комплекта со стартовым составом.
func (f *fakeCompositionRepo) Create(_ context.Context, _ repository.Tx, dto *models.EquipmentDTO) (*models.Equipment, error) {
	id := uuid.New()
	dto.ID = &id
	return &models.Equipment{ID: id, RealmID: dto.RealmID, Name: dto.Name, IsKit: dto.IsKit}, nil
}

func (f *fakeCompositionRepo) NextInventoryNumber(_ context.Context, _ repository.Tx, _ uuid.UUID, _ models.EquipmentInventorySeries) (int, error) {
	return 1, nil
}

func (f *fakeCompositionRepo) InventoryNumberExists(_ context.Context, _ repository.Tx, _ uuid.UUID, _ string) (bool, error) {
	return false, nil
}

func (f *fakeCompositionRepo) CreateEvent(_ context.Context, _ repository.Tx, e *models.EquipmentEvent) error {
	f.events = append(f.events, e)
	return nil
}

func (f *fakeCompositionRepo) Update(_ context.Context, _ repository.Tx, dto *models.EquipmentDTO) (*models.Equipment, error) {
	f.updates = append(f.updates, dto)
	return &models.Equipment{ID: *dto.ID, RealmID: dto.RealmID, Name: dto.Name, Status: dto.Status, ParentID: dto.ParentID, IsKit: dto.IsKit}, nil
}

func (f *fakeCompositionRepo) SetParent(_ context.Context, _ repository.Tx, realmID, id uuid.UUID, parentID *uuid.UUID) error {
	f.updates = append(f.updates, &models.EquipmentDTO{ID: &id, RealmID: realmID, ParentID: parentID})
	return nil
}

// TestEquipmentService_AddComponents_RejectsParts закрепляет: комплектующее или
// расходник в логический комплект не входит. Логический комплект — это про
// устройства (ноутбук, монитор, мышь), а комплектующие — про физический состав
// (parent_id): оси разные, и смешивать их нельзя. Раньше AddComponents принимал
// любую единицу, и в «Стандартном рабочем месте» оказывалась оперативная память.
func TestEquipmentService_AddComponents_RejectsParts(t *testing.T) {
	ctx := context.Background()
	realmID := uuid.New()
	kitID := uuid.New()
	ramID := uuid.New()

	repo := &fakeCompositionRepo{
		kit: &models.Equipment{ID: kitID, RealmID: realmID, IsKit: true},
		units: map[uuid.UUID]*models.Equipment{
			ramID: {ID: ramID, RealmID: realmID, Name: "Память 16 ГБ", TypeKind: models.EquipmentTypeComponent},
		},
	}
	svc := NewEquipmentService(&EquipmentDeps{Repo: repo, TxManager: &mocks.MockTransactionManager{}, Conf: testEquipmentConf(t)})

	err := svc.AddComponents(ctx, &models.KitCompositionOpDTO{
		ID: kitID, RealmID: realmID,
		Components: []models.ComponentOpItem{{ComponentID: ramID}},
	})

	require.ErrorIs(t, err, models.ErrEquipmentPartInKit)
	assert.Empty(t, repo.opened, "членство не должно открываться")
	assert.Empty(t, repo.events, "событие журнала не должно писаться")
}

// TestEquipmentService_AddComponents_AllowsDevices — зеркальный кейс: устройство
// и периферию в комплект по-прежнему можно включить.
func TestEquipmentService_AddComponents_AllowsDevices(t *testing.T) {
	ctx := context.Background()
	realmID := uuid.New()
	kitID := uuid.New()
	monitorID := uuid.New()

	repo := &fakeCompositionRepo{
		kit: &models.Equipment{ID: kitID, RealmID: realmID, IsKit: true},
		units: map[uuid.UUID]*models.Equipment{
			monitorID: {ID: monitorID, RealmID: realmID, Name: "Монитор 27\"", TypeKind: models.EquipmentTypePeriphery},
		},
		openByComponent: map[uuid.UUID]*models.KitComposition{},
	}
	svc := NewEquipmentService(&EquipmentDeps{Repo: repo, TxManager: &mocks.MockTransactionManager{}, Conf: testEquipmentConf(t)})

	err := svc.AddComponents(ctx, &models.KitCompositionOpDTO{
		ID: kitID, RealmID: realmID,
		Components: []models.ComponentOpItem{{ComponentID: monitorID}},
	})

	require.NoError(t, err)
	require.Len(t, repo.opened, 1)
	assert.Equal(t, monitorID, repo.opened[0].ComponentID)
}

// TestEquipmentService_AttachComponents_WritesEvent — операция физического
// состава прикрепляет компонент к хосту (parent_id) и пишет событие
// component_added в журнал. Этап состава закрывается операцией, а не апдейтом
// единицы через PUT.
func TestEquipmentService_AttachComponents_WritesEvent(t *testing.T) {
	ctx := context.Background()
	realmID := uuid.New()
	hostID := uuid.New()
	partID := uuid.New()

	repo := &fakeCompositionRepo{
		units: map[uuid.UUID]*models.Equipment{
			hostID: {ID: hostID, RealmID: realmID, Name: "Ноутбук", TypeKind: models.EquipmentTypeDevice},
			partID: {ID: partID, RealmID: realmID, Name: "SSD 1 ТБ", TypeKind: models.EquipmentTypeComponent},
		},
	}
	svc := NewEquipmentService(&EquipmentDeps{Repo: repo, TxManager: &mocks.MockTransactionManager{}, Conf: testEquipmentConf(t)})

	err := svc.AttachComponents(ctx, &models.PhysicalComponentOpDTO{
		ID: hostID, RealmID: realmID,
		Components: []models.ComponentOpItem{{ComponentID: partID}},
		Reason:     "Установка",
	})
	require.NoError(t, err)

	require.Len(t, repo.updates, 1)
	require.NotNil(t, repo.updates[0].ParentID)
	assert.Equal(t, hostID, *repo.updates[0].ParentID)

	require.Len(t, repo.events, 1)
	assert.Equal(t, models.EquipmentEventComponentAdded, repo.events[0].EventType)
	assert.Equal(t, hostID, repo.events[0].EquipmentID)
	require.NotNil(t, repo.events[0].ComponentID)
	assert.Equal(t, partID, *repo.events[0].ComponentID)
}

// TestEquipmentService_AttachComponents_RejectsPartHost — хостом физического
// состава может быть только устройство или периферия: комплектующий/расходник
// не может содержать вложения, а комплект ведёт состав логически.
func TestEquipmentService_AttachComponents_RejectsPartHost(t *testing.T) {
	ctx := context.Background()
	realmID := uuid.New()
	hostID := uuid.New()
	partID := uuid.New()

	repo := &fakeCompositionRepo{
		units: map[uuid.UUID]*models.Equipment{
			hostID: {ID: hostID, RealmID: realmID, Name: "Память 16 ГБ", TypeKind: models.EquipmentTypeComponent},
			partID: {ID: partID, RealmID: realmID, Name: "SSD 1 ТБ", TypeKind: models.EquipmentTypeComponent},
		},
	}
	svc := NewEquipmentService(&EquipmentDeps{Repo: repo, TxManager: &mocks.MockTransactionManager{}, Conf: testEquipmentConf(t)})

	err := svc.AttachComponents(ctx, &models.PhysicalComponentOpDTO{
		ID: hostID, RealmID: realmID,
		Components: []models.ComponentOpItem{{ComponentID: partID}},
	})

	require.ErrorIs(t, err, models.ErrEquipmentParentCannotHost)
	assert.Empty(t, repo.events, "событие журнала не должно писаться")
}

// TestEquipmentService_DetachComponents_ClearsParent — открепление компонента
// от хоста проставляет parent_id = NULL и пишет component_removed.
func TestEquipmentService_DetachComponents_ClearsParent(t *testing.T) {
	ctx := context.Background()
	realmID := uuid.New()
	hostID := uuid.New()
	partID := uuid.New()
	attachedTo := hostID

	repo := &fakeCompositionRepo{
		units: map[uuid.UUID]*models.Equipment{
			hostID: {ID: hostID, RealmID: realmID, Name: "Ноутбук", TypeKind: models.EquipmentTypeDevice},
			partID: {ID: partID, RealmID: realmID, Name: "SSD 1 ТБ", TypeKind: models.EquipmentTypeComponent, ParentID: &attachedTo},
		},
	}
	svc := NewEquipmentService(&EquipmentDeps{Repo: repo, TxManager: &mocks.MockTransactionManager{}, Conf: testEquipmentConf(t)})

	err := svc.DetachComponents(ctx, &models.PhysicalComponentOpDTO{
		ID: hostID, RealmID: realmID,
		Components: []models.ComponentOpItem{{ComponentID: partID}},
	})
	require.NoError(t, err)

	require.Len(t, repo.updates, 1)
	require.Nil(t, repo.updates[0].ParentID)

	require.Len(t, repo.events, 1)
	assert.Equal(t, models.EquipmentEventComponentRemoved, repo.events[0].EventType)
	assert.Equal(t, hostID, repo.events[0].EquipmentID)
	require.NotNil(t, repo.events[0].ComponentID)
	assert.Equal(t, partID, *repo.events[0].ComponentID)
}

// TestEquipmentService_DetachComponents_NotAttached — открепление компонента,
// который не состоит в этом хосте, отклоняется.
func TestEquipmentService_DetachComponents_NotAttached(t *testing.T) {
	ctx := context.Background()
	realmID := uuid.New()
	hostID := uuid.New()
	partID := uuid.New()

	repo := &fakeCompositionRepo{
		units: map[uuid.UUID]*models.Equipment{
			hostID: {ID: hostID, RealmID: realmID, Name: "Ноутбук", TypeKind: models.EquipmentTypeDevice},
			partID: {ID: partID, RealmID: realmID, Name: "SSD 1 ТБ", TypeKind: models.EquipmentTypeComponent},
		},
	}
	svc := NewEquipmentService(&EquipmentDeps{Repo: repo, TxManager: &mocks.MockTransactionManager{}, Conf: testEquipmentConf(t)})

	err := svc.DetachComponents(ctx, &models.PhysicalComponentOpDTO{
		ID: hostID, RealmID: realmID,
		Components: []models.ComponentOpItem{{ComponentID: partID}},
	})

	require.ErrorIs(t, err, models.ErrEquipmentComponentNotAttached)
	assert.Empty(t, repo.events, "событие журнала не должно писаться")
}

// attachFixture собирает репозиторий из хоста и компонента заданного
// родителя компонента (nil — не прикреплён).
func attachFixture(hostParent *uuid.UUID) (*fakeCompositionRepo, uuid.UUID, uuid.UUID, uuid.UUID) {
	realmID := uuid.New()
	hostID := uuid.New()
	partID := uuid.New()
	repo := &fakeCompositionRepo{
		units: map[uuid.UUID]*models.Equipment{
			hostID: {ID: hostID, RealmID: realmID, Name: "Ноутбук", TypeKind: models.EquipmentTypeDevice},
			partID: {ID: partID, RealmID: realmID, Name: "SSD 1 ТБ", TypeKind: models.EquipmentTypeComponent, ParentID: hostParent},
		},
	}
	return repo, realmID, hostID, partID
}

// TestEquipmentService_AttachComponents_StartsPeriodicOnInstall: установка
// компонента после коммита стартует install-цепочку от даты установки.
func TestEquipmentService_AttachComponents_StartsPeriodicOnInstall(t *testing.T) {
	ctx := context.Background()
	repo, realmID, hostID, partID := attachFixture(nil)
	starter := &fakePeriodicStarter{}
	svc := NewEquipmentService(&EquipmentDeps{
		Repo:            repo,
		TxManager:       &mocks.MockTransactionManager{},
		Conf:            testEquipmentConf(t),
		PeriodicStarter: starter,
	})

	installedAt := time.Now().UTC().AddDate(0, 0, -3)
	err := svc.AttachComponents(ctx, &models.PhysicalComponentOpDTO{
		ID:          hostID,
		RealmID:     realmID,
		Components:  []models.ComponentOpItem{{ComponentID: partID}},
		InstalledAt: &installedAt,
	})
	require.NoError(t, err)
	assert.Equal(t, []uuid.UUID{partID}, starter.installedIDs)
	require.Len(t, starter.installedAts, 1)
	assert.True(t, starter.installedAts[0].Equal(installedAt), "бэкдейт уходит в старт как есть")
	assert.Empty(t, starter.cancelledIDs)
}

// TestEquipmentService_AttachComponents_AlreadyAttachedSkips: компонент уже
// у этого хоста — идемпотентно: ни parent_id заново, ни события, ни старта.
func TestEquipmentService_AttachComponents_AlreadyAttachedSkips(t *testing.T) {
	ctx := context.Background()
	host := uuid.New()
	repo, realmID, hostID, partID := attachFixture(&host)
	// Родитель компонента в фикстуре — host; хост операции тот же.
	repo.units[hostID].ID = hostID
	starter := &fakePeriodicStarter{}
	svc := NewEquipmentService(&EquipmentDeps{
		Repo:            repo,
		TxManager:       &mocks.MockTransactionManager{},
		Conf:            testEquipmentConf(t),
		PeriodicStarter: starter,
	})
	*repo.units[partID].ParentID = hostID

	err := svc.AttachComponents(ctx, &models.PhysicalComponentOpDTO{
		ID:         hostID,
		RealmID:    realmID,
		Components: []models.ComponentOpItem{{ComponentID: partID}},
	})
	require.NoError(t, err)
	assert.Empty(t, repo.updates)
	assert.Empty(t, repo.events)
	assert.Empty(t, starter.installedIDs)
	assert.Empty(t, starter.cancelledIDs)
}

// TestEquipmentService_AttachComponents_MoveBetweenHosts: перенос компонента
// к другому хосту без явного Detach — «снятие + установка»: сначала отмена
// (force, предикат пропущен), затем старт от даты операции.
func TestEquipmentService_AttachComponents_MoveBetweenHosts(t *testing.T) {
	ctx := context.Background()
	otherHost := uuid.New()
	repo, realmID, hostID, partID := attachFixture(&otherHost)
	starter := &fakePeriodicStarter{}
	svc := NewEquipmentService(&EquipmentDeps{
		Repo:            repo,
		TxManager:       &mocks.MockTransactionManager{},
		Conf:            testEquipmentConf(t),
		PeriodicStarter: starter,
	})

	err := svc.AttachComponents(ctx, &models.PhysicalComponentOpDTO{
		ID:         hostID,
		RealmID:    realmID,
		Components: []models.ComponentOpItem{{ComponentID: partID}},
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"cancel", "install"}, starter.events, "перенос: отмена строго перед новым стартом")
	assert.Equal(t, []bool{true}, starter.cancelForces)
	require.Len(t, repo.updates, 1)
	require.NotNil(t, repo.updates[0].ParentID)
	assert.Equal(t, hostID, *repo.updates[0].ParentID)
}

// TestEquipmentService_AttachComponents_InstallDateInFuture: дата установки
// в будущем отклоняется до транзакции.
func TestEquipmentService_AttachComponents_InstallDateInFuture(t *testing.T) {
	ctx := context.Background()
	repo, realmID, hostID, partID := attachFixture(nil)
	svc := NewEquipmentService(&EquipmentDeps{
		Repo:      repo,
		TxManager: &mocks.MockTransactionManager{},
		Conf:      testEquipmentConf(t),
	})

	future := time.Now().UTC().AddDate(0, 0, 1)
	err := svc.AttachComponents(ctx, &models.PhysicalComponentOpDTO{
		ID:          hostID,
		RealmID:     realmID,
		Components:  []models.ComponentOpItem{{ComponentID: partID}},
		InstalledAt: &future,
	})
	require.ErrorIs(t, err, models.ErrEquipmentInstallDateInFuture)
	assert.Empty(t, repo.updates)
	assert.Empty(t, repo.events)
}

// recordingTxManager фиксирует момент «коммита» в общий журнал вызовов.
type recordingTxManager struct{ seq *[]string }

func (m *recordingTxManager) WithinTransaction(_ context.Context, fn func(tx repository.Tx) error) error {
	if err := fn(nil); err != nil {
		return err
	}
	*m.seq = append(*m.seq, "commit")
	return nil
}

// TestEquipmentService_DetachComponents_CancelsPeriodicAfterCommit: отмена
// install-цепочки при снятии вызывается строго после коммита транзакции —
// предикат «всё ещё установлена» внутри отмены обязан видеть новое состояние.
func TestEquipmentService_DetachComponents_CancelsPeriodicAfterCommit(t *testing.T) {
	ctx := context.Background()
	host := uuid.New()
	repo, realmID, hostID, partID := attachFixture(&host)
	*repo.units[partID].ParentID = hostID
	seq := []string{}
	starter := &fakePeriodicStarter{seq: &seq}
	svc := NewEquipmentService(&EquipmentDeps{
		Repo:            repo,
		TxManager:       &recordingTxManager{seq: &seq},
		Conf:            testEquipmentConf(t),
		PeriodicStarter: starter,
	})

	err := svc.DetachComponents(ctx, &models.PhysicalComponentOpDTO{
		ID:         hostID,
		RealmID:    realmID,
		Components: []models.ComponentOpItem{{ComponentID: partID}},
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"commit", "cancel"}, seq, "отмена — только после коммита")
	assert.Equal(t, []uuid.UUID{partID}, starter.cancelledIDs)
	assert.Equal(t, []bool{false}, starter.cancelForces, "обычное снятие идёт через предикат")
}

// kitFixture собирает комплект и устройство-кандидат в его состав.
func kitFixture() (*fakeCompositionRepo, uuid.UUID, uuid.UUID, uuid.UUID) {
	realmID := uuid.New()
	kitID := uuid.New()
	monitorID := uuid.New()
	repo := &fakeCompositionRepo{
		kit: &models.Equipment{ID: kitID, RealmID: realmID, IsKit: true},
		units: map[uuid.UUID]*models.Equipment{
			monitorID: {ID: monitorID, RealmID: realmID, Name: "Монитор 27\"", TypeKind: models.EquipmentTypePeriphery},
		},
		openByComponent: map[uuid.UUID]*models.KitComposition{},
	}
	return repo, realmID, kitID, monitorID
}

func kitSvc(t *testing.T, repo *fakeCompositionRepo, starter *fakePeriodicStarter) *EquipmentService {
	t.Helper()
	return NewEquipmentService(&EquipmentDeps{
		Repo:            repo,
		TxManager:       &mocks.MockTransactionManager{},
		Conf:            testEquipmentConf(t),
		PeriodicStarter: starter,
	})
}

// TestEquipmentService_AddComponents_StartsPeriodicForNewlyOpened: добавление
// устройства в комплект после коммита стартует install-цепочку от
// бизнес-даты добавления (пишется также в started_at).
func TestEquipmentService_AddComponents_StartsPeriodicForNewlyOpened(t *testing.T) {
	ctx := context.Background()
	repo, realmID, kitID, monitorID := kitFixture()
	starter := &fakePeriodicStarter{}
	svc := kitSvc(t, repo, starter)

	installedAt := time.Now().UTC().AddDate(0, 0, -2)
	err := svc.AddComponents(ctx, &models.KitCompositionOpDTO{
		ID: kitID, RealmID: realmID,
		Components:  []models.ComponentOpItem{{ComponentID: monitorID}},
		InstalledAt: &installedAt,
	})
	require.NoError(t, err)
	require.Len(t, repo.opened, 1)
	assert.True(t, repo.opened[0].StartedAt.Equal(installedAt))
	assert.Equal(t, []uuid.UUID{monitorID}, starter.installedIDs)
	require.Len(t, starter.installedAts, 1)
	assert.True(t, starter.installedAts[0].Equal(installedAt))
}

// TestEquipmentService_AddComponents_AlreadyInKitNoSecondStart: компонент уже
// в этом комплекте — идемпотентный пропуск без второго старта и без записи.
func TestEquipmentService_AddComponents_AlreadyInKitNoSecondStart(t *testing.T) {
	ctx := context.Background()
	repo, realmID, kitID, monitorID := kitFixture()
	repo.openByComponent[monitorID] = &models.KitComposition{KitID: kitID, ComponentID: monitorID}
	starter := &fakePeriodicStarter{}
	svc := kitSvc(t, repo, starter)

	err := svc.AddComponents(ctx, &models.KitCompositionOpDTO{
		ID: kitID, RealmID: realmID,
		Components: []models.ComponentOpItem{{ComponentID: monitorID}},
	})
	require.NoError(t, err)
	assert.Empty(t, repo.opened, "уже открытое членство повторно не открывается")
	assert.Empty(t, repo.events)
	assert.Empty(t, starter.installedIDs, "идемпотентный continue не даёт второй старт")
}

// TestEquipmentService_AddComponents_BackdateOverlap: бизнес-дата раньше
// ended_at предыдущей закрытой записи отклоняется; дата, равная ended_at, —
// граница стыка интервалов и разрешена.
func TestEquipmentService_AddComponents_BackdateOverlap(t *testing.T) {
	ctx := context.Background()
	lastEnd := time.Now().UTC().AddDate(0, 0, -1).Truncate(time.Second)

	t.Run("раньше ended_at — отказ", func(t *testing.T) {
		repo, realmID, kitID, monitorID := kitFixture()
		repo.lastEnd = &lastEnd
		starter := &fakePeriodicStarter{}
		svc := kitSvc(t, repo, starter)

		before := lastEnd.Add(-time.Second)
		err := svc.AddComponents(ctx, &models.KitCompositionOpDTO{
			ID: kitID, RealmID: realmID,
			Components:  []models.ComponentOpItem{{ComponentID: monitorID}},
			InstalledAt: &before,
		})
		require.ErrorIs(t, err, models.ErrInvalidInput)
		assert.Empty(t, repo.opened)
		assert.Empty(t, starter.installedIDs)
	})

	t.Run("ровно ended_at — разрешено (граница)", func(t *testing.T) {
		repo, realmID, kitID, monitorID := kitFixture()
		repo.lastEnd = &lastEnd
		starter := &fakePeriodicStarter{}
		svc := kitSvc(t, repo, starter)

		err := svc.AddComponents(ctx, &models.KitCompositionOpDTO{
			ID: kitID, RealmID: realmID,
			Components:  []models.ComponentOpItem{{ComponentID: monitorID}},
			InstalledAt: &lastEnd,
		})
		require.NoError(t, err)
		require.Len(t, repo.opened, 1)
		assert.True(t, repo.opened[0].StartedAt.Equal(lastEnd))
		assert.Equal(t, []uuid.UUID{monitorID}, starter.installedIDs)
	})
}

// TestEquipmentService_AddComponents_InstallDateInFuture: будущее отклоняется
// до транзакции, как у физического состава.
func TestEquipmentService_AddComponents_InstallDateInFuture(t *testing.T) {
	ctx := context.Background()
	repo, realmID, kitID, monitorID := kitFixture()
	svc := kitSvc(t, repo, &fakePeriodicStarter{})

	future := time.Now().UTC().AddDate(0, 0, 1)
	err := svc.AddComponents(ctx, &models.KitCompositionOpDTO{
		ID: kitID, RealmID: realmID,
		Components:  []models.ComponentOpItem{{ComponentID: monitorID}},
		InstalledAt: &future,
	})
	require.ErrorIs(t, err, models.ErrEquipmentInstallDateInFuture)
	assert.Empty(t, repo.opened)
}

// TestEquipmentService_RemoveComponents_CancelsPeriodicAfterCommit: исключение
// из комплекта после коммита отменяет install-цепочку через предикат.
func TestEquipmentService_RemoveComponents_CancelsPeriodicAfterCommit(t *testing.T) {
	ctx := context.Background()
	repo, realmID, kitID, monitorID := kitFixture()
	repo.openByComponent[monitorID] = &models.KitComposition{
		KitID: kitID, ComponentID: monitorID, ComponentName: "Монитор 27\"",
	}
	seq := []string{}
	starter := &fakePeriodicStarter{seq: &seq}
	svc := NewEquipmentService(&EquipmentDeps{
		Repo:            repo,
		TxManager:       &recordingTxManager{seq: &seq},
		Conf:            testEquipmentConf(t),
		PeriodicStarter: starter,
	})

	err := svc.RemoveComponents(ctx, &models.KitCompositionOpDTO{
		ID:         kitID,
		RealmID:    realmID,
		Components: []models.ComponentOpItem{{ComponentID: monitorID}},
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"commit", "cancel"}, seq)
	assert.Equal(t, []uuid.UUID{monitorID}, starter.cancelledIDs)
	assert.Equal(t, []bool{false}, starter.cancelForces)
}

// TestEquipmentService_RemovalCrossAxis_KeepsOtherBranchPending: единица
// установлена одновременно по двум осям (фейковый предикат периодического
// сервиса — installed=true за счёт другой оси): снятие по одной оси не
// отменяет install-pending, пока жива вторая.
func TestEquipmentService_RemovalCrossAxis_KeepsOtherBranchPending(t *testing.T) {
	ctx := context.Background()

	newPeriodicSvc := func() (*EquipmentPeriodicTaskService, *fakePeriodicRepo) {
		repo := &fakePeriodicRepo{installed: true}
		return NewEquipmentPeriodicTaskService(&EquipmentPeriodicTaskDeps{
			Repo:      repo,
			TxManager: &mocks.MockTransactionManager{},
		}), repo
	}

	t.Run("Detach при живом комплекте", func(t *testing.T) {
		host := uuid.New()
		repo, realmID, hostID, partID := attachFixture(&host)
		*repo.units[partID].ParentID = hostID
		repo.openByComponent = map[uuid.UUID]*models.KitComposition{
			partID: {KitID: uuid.New(), ComponentID: partID},
		}

		periodicSvc, periodicRepo := newPeriodicSvc()
		svc := NewEquipmentService(&EquipmentDeps{
			Repo:            repo,
			TxManager:       &mocks.MockTransactionManager{},
			Conf:            testEquipmentConf(t),
			PeriodicStarter: periodicSvc,
		})
		require.NoError(t, svc.DetachComponents(ctx, &models.PhysicalComponentOpDTO{
			ID: hostID, RealmID: realmID,
			Components: []models.ComponentOpItem{{ComponentID: partID}},
		}))
		assert.Empty(t, periodicRepo.cancelledReasons, "членство в комплекте живо — pending не отменяется")
	})

	t.Run("исключение из комплекта при живом хосте", func(t *testing.T) {
		repo, realmID, kitID, monitorID := kitFixture()
		repo.openByComponent[monitorID] = &models.KitComposition{
			KitID: kitID, ComponentID: monitorID, ComponentName: "Монитор 27\"",
		}

		periodicSvc, periodicRepo := newPeriodicSvc()
		svc := NewEquipmentService(&EquipmentDeps{
			Repo:            repo,
			TxManager:       &mocks.MockTransactionManager{},
			Conf:            testEquipmentConf(t),
			PeriodicStarter: periodicSvc,
		})
		require.NoError(t, svc.RemoveComponents(ctx, &models.KitCompositionOpDTO{
			ID: kitID, RealmID: realmID,
			Components: []models.ComponentOpItem{{ComponentID: monitorID}},
		}))
		assert.Empty(t, periodicRepo.cancelledReasons, "физический родитель жив — pending не отменяется")
	})
}

// TestEquipmentService_CreateKitWithComposition_StartsPeriodic: стартовый
// состав нового комплекта стартует install-цепочки участников после коммита.
func TestEquipmentService_CreateKitWithComposition_StartsPeriodic(t *testing.T) {
	ctx := context.Background()
	repo, realmID, _, monitorID := kitFixture()
	starter := &fakePeriodicStarter{}
	svc := kitSvc(t, repo, starter)

	_, err := svc.Create(ctx, &models.CreateEquipmentDTO{
		EquipmentDTO: models.EquipmentDTO{
			RealmID: realmID, Name: "Комплект", Status: models.EquipmentStatusInStock, IsKit: true,
		},
		Components: []models.ComponentOpItem{{ComponentID: monitorID}},
	})
	require.NoError(t, err)
	require.Len(t, repo.opened, 1)
	assert.Equal(t, []uuid.UUID{monitorID}, starter.installedIDs,
		"участники стартового состава получают install-старт")
}
