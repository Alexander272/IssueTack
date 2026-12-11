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

// fakeEquipmentRepo подменяет только методы, нужные проверке «в физический
// состав можно положить только комплектующее или расходник». Остальные методы
// интерфейса не вызываются.
type fakeEquipmentRepo struct {
	repository.Equipment
	eqType *models.EquipmentType
	parent *models.Equipment
	// current — обновляемая единица. Без него GetByID отдаёт parent на любой id,
	// и правка «себя» в тетах выглядит как правка родителя (в т.ч. по is_kit).
	current  *models.Equipment
	created  *models.EquipmentDTO
	updated  *models.EquipmentDTO
	events   []*models.EquipmentEvent
	invSeq   map[models.EquipmentInventorySeries]int
	invTaken map[string]bool
	// statuses — статус, выставленный SetStatus: дефект/списание проверяют
	// переход состояния, а вернуть его нужно отдельным методом репозитория.
	statuses []models.EquipmentStatus
	// openAssignment — открытая строка выдачи/размещения, если задана
	// (GetOpenAssignment её возвращает вместо ErrNotFound).
	openAssignment *models.EquipmentAssignment
	closedIDs      []uuid.UUID
	// placementDateUpdated/placementDate — фейк UpdateOpenPlacementDate.
	placementDateUpdated bool
	placementDate        time.Time
	// assignments — выдачи, созданные через Assign (импорт «в эксплуатации»).
	assignments []*models.EquipmentAssignment
	// locations — справочник для подписи locationName: настоящий репозиторий
	// резолвит её SQL-джойном при чтении единицы.
	locations repository.SiteLocations
}

func (f *fakeEquipmentRepo) locationName(ctx context.Context, siteID, locationID *uuid.UUID) string {
	if f.locations == nil || locationID == nil || siteID == nil {
		return ""
	}
	name, err := f.locations.GetName(ctx, *siteID, *locationID)
	if err != nil {
		return ""
	}
	return name
}

// SetStatus запоминает выставленный статус: AddDefect/WriteOff меняют состояние
// не через Update, а отдельным вызовом репозитория.
func (f *fakeEquipmentRepo) SetStatus(_ context.Context, _ repository.Tx, _, _ uuid.UUID, status models.EquipmentStatus) error {
	f.statuses = append(f.statuses, status)
	return nil
}

// NextInventoryNumber/InventoryNumberExists — счётчик инвентарных номеров
// в памяти: сервис генерирует номер при создании и правке, и без этих методов
// встроенный в структуру nil-интерфейс паниковал бы.
func (f *fakeEquipmentRepo) NextInventoryNumber(_ context.Context, _ repository.Tx, _ uuid.UUID, series models.EquipmentInventorySeries) (int, error) {
	if f.invSeq == nil {
		f.invSeq = map[models.EquipmentInventorySeries]int{}
	}
	f.invSeq[series]++
	return f.invSeq[series], nil
}

func (f *fakeEquipmentRepo) InventoryNumberExists(_ context.Context, _ repository.Tx, _ uuid.UUID, number string) (bool, error) {
	return f.invTaken[number], nil
}

func (f *fakeEquipmentRepo) GetTypeByID(_ context.Context, _ *models.GetEquipmentTypeByIdDTO) (*models.EquipmentType, error) {
	return f.eqType, nil
}

// GetByID отдаёт заданного родителя; по умолчанию — устройство, чтобы проверка
// «родитель способен содержать состав» не мешала кейсам про тип ребёнка.
// Статус по умолчанию — «на складе»: правка берёт сохранённый статус из этого
// состояния, а не из тела запроса (см. TestEquipmentService_UpdateKeepsStatus).
func (f *fakeEquipmentRepo) GetByID(_ context.Context, req *models.GetEquipmentByIdDTO) (*models.Equipment, error) {
	if f.current != nil && f.current.ID == req.ID {
		return f.current, nil
	}
	if f.parent == nil {
		return &models.Equipment{
			ID: req.ID, RealmID: req.RealmID, TypeKind: models.EquipmentTypeDevice,
			Status: models.EquipmentStatusInStock,
		}, nil
	}
	return f.parent, nil
}

func (f *fakeEquipmentRepo) GetAncestors(_ context.Context, _, _ uuid.UUID) ([]uuid.UUID, error) {
	return nil, nil
}

func (f *fakeEquipmentRepo) Create(ctx context.Context, _ repository.Tx, dto *models.EquipmentDTO) (*models.Equipment, error) {
	f.created = dto
	id := uuid.New()
	dto.ID = &id
	return &models.Equipment{
		ID: id, RealmID: dto.RealmID, TypeID: dto.TypeID, ParentID: dto.ParentID, Name: dto.Name,
		SerialNumber: dto.SerialNumber, InventoryNumber: dto.InventoryNumber,
		Status: dto.Status, HolderUserID: dto.HolderUserID, HolderName: dto.HolderName,
		SiteID: dto.SiteID, LocationID: dto.LocationID, CommissionedAt: dto.CommissionedAt,
		LocationName: f.locationName(ctx, dto.SiteID, dto.LocationID),
	}, nil
}

func (f *fakeEquipmentRepo) Update(ctx context.Context, _ repository.Tx, dto *models.EquipmentDTO) (*models.Equipment, error) {
	f.updated = dto
	id := uuid.Nil
	if dto.ID != nil {
		id = *dto.ID
	}
	return &models.Equipment{
		ID: id, RealmID: dto.RealmID, TypeID: dto.TypeID, ParentID: dto.ParentID, Name: dto.Name,
		Status: dto.Status, HolderUserID: dto.HolderUserID, HolderName: dto.HolderName,
		SiteID: dto.SiteID, LocationID: dto.LocationID, CommissionedAt: dto.CommissionedAt,
		LocationName: f.locationName(ctx, dto.SiteID, dto.LocationID),
	}, nil
}

func (f *fakeEquipmentRepo) SetParent(_ context.Context, _ repository.Tx, _ uuid.UUID, id uuid.UUID, parentID *uuid.UUID) error {
	f.updated = &models.EquipmentDTO{ID: &id, ParentID: parentID}
	return nil
}

// CreateEvent копит события: по ним проверяется, что сервис пишет журнал.
func (f *fakeEquipmentRepo) CreateEvent(_ context.Context, _ repository.Tx, e *models.EquipmentEvent) error {
	f.events = append(f.events, e)
	return nil
}

// GetLastClosedCompositionEnd — закрытых членств у фейковых единиц нет.
func (f *fakeEquipmentRepo) GetLastClosedCompositionEnd(_ context.Context, _ uuid.UUID) (*time.Time, error) {
	return nil, nil
}

// GetChildren — состав комплекта: у только что созданной единицы потомков нет.
func (f *fakeEquipmentRepo) GetChildren(_ context.Context, _ uuid.UUID, _ uuid.UUID) ([]*models.Equipment, error) {
	return nil, nil
}

// GetOpenAssignment — выдач у только что созданной единицы ещё нет.
func (f *fakeEquipmentRepo) GetOpenAssignment(_ context.Context, _ uuid.UUID) (*models.EquipmentAssignment, error) {
	if f.openAssignment != nil {
		return f.openAssignment, nil
	}
	return nil, models.ErrNotFound
}

// CloseAssignment — возврат закрывает выдачу: у свежей единицы открытой нет.
func (f *fakeEquipmentRepo) CloseAssignment(_ context.Context, _ repository.Tx, id uuid.UUID, _ time.Time, _ string) error {
	f.closedIDs = append(f.closedIDs, id)
	return nil
}

func (f *fakeEquipmentRepo) UpdateOpenPlacementDate(_ context.Context, _ repository.Tx, _ uuid.UUID, at time.Time) (bool, error) {
	f.placementDate = at
	return f.placementDateUpdated, nil
}

// CreateAssignment — копит выдачи: импорт «в эксплуатации» должен их создавать.
func (f *fakeEquipmentRepo) CreateAssignment(_ context.Context, _ repository.Tx, a *models.EquipmentAssignment) error {
	f.assignments = append(f.assignments, a)
	return nil
}

// SetHolderAndStatus — держатель уже проставлен при создании, повторяем без записи.
func (f *fakeEquipmentRepo) SetHolderAndStatus(_ context.Context, _ repository.Tx, _ *models.EquipmentHolderDTO) error {
	return nil
}

// GetUserFullName / GetSiteName — подписи для снимка события выдачи.
func (f *fakeEquipmentRepo) GetUserFullName(_ context.Context, _ uuid.UUID) (string, error) {
	return "Иванов Иван", nil
}

func (f *fakeEquipmentRepo) GetSiteName(_ context.Context, _ uuid.UUID) (string, error) {
	return "Офис на Мира 10", nil
}

// TestEquipmentService_ParentRequiresPart закрепляет правило: родитель
// (физический состав, parent_id) допустим только у комплектующего или расходника.
func TestEquipmentService_ParentRequiresPart(t *testing.T) {
	ctx := context.Background()
	realmID := uuid.New()
	parentID := uuid.New()

	cases := []struct {
		name       string
		kind       models.EquipmentTypeKind
		withParent bool
		allowed    bool
	}{
		{name: "комплектующее с родителем", kind: models.EquipmentTypeComponent, withParent: true, allowed: true},
		{name: "расходник с родителем", kind: models.EquipmentTypeConsumable, withParent: true, allowed: true},
		{name: "устройство с родителем", kind: models.EquipmentTypeDevice, withParent: true, allowed: false},
		{name: "периферия с родителем", kind: models.EquipmentTypePeriphery, withParent: true, allowed: false},
		{name: "устройство без родителя", kind: models.EquipmentTypeDevice, withParent: false, allowed: true},
		{name: "периферия без родителя", kind: models.EquipmentTypePeriphery, withParent: false, allowed: true},
	}

	for _, tt := range cases {
		t.Run("create/"+tt.name, func(t *testing.T) {
			typeID := uuid.New()
			repo := &fakeEquipmentRepo{
				eqType: &models.EquipmentType{ID: typeID, RealmID: realmID, Kind: tt.kind},
			}
			svc := NewEquipmentService(&EquipmentDeps{Repo: repo, TxManager: &mocks.MockTransactionManager{}, Conf: testEquipmentConf(t)})

			dto := &models.EquipmentDTO{
				RealmID: realmID,
				TypeID:  &typeID,
				Name:    "Единица",
				Status:  models.EquipmentStatusInStock,
			}
			if tt.withParent {
				dto.ParentID = &parentID
			}

			_, err := svc.Create(ctx, &models.CreateEquipmentDTO{EquipmentDTO: *dto})

			if tt.allowed {
				require.NoError(t, err)
				assert.NotNil(t, repo.created)
				return
			}
			require.ErrorIs(t, err, models.ErrEquipmentParentNotPart)
			assert.Nil(t, repo.created)
		})

		t.Run("update/"+tt.name, func(t *testing.T) {
			typeID := uuid.New()
			repo := &fakeEquipmentRepo{
				eqType: &models.EquipmentType{ID: typeID, RealmID: realmID, Kind: tt.kind},
			}
			svc := NewEquipmentService(&EquipmentDeps{Repo: repo, TxManager: &mocks.MockTransactionManager{}, Conf: testEquipmentConf(t)})

			id := uuid.New()
			dto := &models.EquipmentDTO{
				ID:      &id,
				RealmID: realmID,
				TypeID:  &typeID,
				Name:    "Единица",
				Status:  models.EquipmentStatusInStock,
			}
			if tt.withParent {
				dto.ParentID = &parentID
			}

			_, err := svc.Update(ctx, dto)

			if tt.allowed {
				require.NoError(t, err)
				assert.NotNil(t, repo.updated)
				return
			}
			require.ErrorIs(t, err, models.ErrEquipmentParentNotPart)
			assert.Nil(t, repo.updated)
		})
	}
}

// TestEquipmentService_ParentMustHost закрепляет правило: родителем в физическом
// составе (parent_id) может быть только устройство или периферия — в комплектующее
// или расходник вложить оборудование нельзя.
func TestEquipmentService_ParentMustHost(t *testing.T) {
	ctx := context.Background()
	realmID := uuid.New()
	parentID := uuid.New()

	cases := []struct {
		name        string
		parentKind  models.EquipmentTypeKind
		parentIsKit bool
		allowed     bool
	}{
		{name: "устройство-родитель", parentKind: models.EquipmentTypeDevice, allowed: true},
		{name: "периферия-родитель", parentKind: models.EquipmentTypePeriphery, allowed: true},
		{name: "комплектующее-родитель", parentKind: models.EquipmentTypeComponent, allowed: false},
		{name: "расходник-родитель", parentKind: models.EquipmentTypeConsumable, allowed: false},
		// Комплект ведёт состав логически (kit_compositions), parent_id ему не место.
		{name: "комплект-родитель", parentKind: models.EquipmentTypeDevice, parentIsKit: true, allowed: false},
	}

	for _, tt := range cases {
		t.Run("create/"+tt.name, func(t *testing.T) {
			typeID := uuid.New()
			repo := &fakeEquipmentRepo{
				eqType: &models.EquipmentType{ID: typeID, RealmID: realmID, Kind: models.EquipmentTypeComponent},
				parent: &models.Equipment{ID: parentID, RealmID: realmID, TypeKind: tt.parentKind, IsKit: tt.parentIsKit},
			}
			svc := NewEquipmentService(&EquipmentDeps{Repo: repo, TxManager: &mocks.MockTransactionManager{}, Conf: testEquipmentConf(t)})

			dto := &models.EquipmentDTO{
				RealmID:  realmID,
				TypeID:   &typeID,
				Name:     "Комплектующее",
				Status:   models.EquipmentStatusInStock,
				ParentID: &parentID,
			}

			_, err := svc.Create(ctx, &models.CreateEquipmentDTO{EquipmentDTO: *dto})

			if tt.allowed {
				require.NoError(t, err)
				assert.NotNil(t, repo.created)
				return
			}
			require.ErrorIs(t, err, models.ErrEquipmentParentCannotHost)
			assert.Nil(t, repo.created)
		})

		t.Run("update/"+tt.name, func(t *testing.T) {
			typeID := uuid.New()
			repo := &fakeEquipmentRepo{
				eqType: &models.EquipmentType{ID: typeID, RealmID: realmID, Kind: models.EquipmentTypeComponent},
				parent: &models.Equipment{ID: parentID, RealmID: realmID, TypeKind: tt.parentKind, IsKit: tt.parentIsKit},
			}
			svc := NewEquipmentService(&EquipmentDeps{Repo: repo, TxManager: &mocks.MockTransactionManager{}, Conf: testEquipmentConf(t)})

			id := uuid.New()
			repo.current = &models.Equipment{
				ID: id, RealmID: realmID, TypeKind: models.EquipmentTypeComponent,
				Status: models.EquipmentStatusInStock,
			}
			dto := &models.EquipmentDTO{
				ID:       &id,
				RealmID:  realmID,
				TypeID:   &typeID,
				Name:     "Комплектующее",
				Status:   models.EquipmentStatusInStock,
				ParentID: &parentID,
			}

			_, err := svc.Update(ctx, dto)

			if tt.allowed {
				require.NoError(t, err)
				assert.NotNil(t, repo.updated)
				return
			}
			require.ErrorIs(t, err, models.ErrEquipmentParentCannotHost)
			assert.Nil(t, repo.updated)
		})
	}
}
