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
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// fakePeriodicRepo подменяет только методы, нужные проверке периодических задач
// оборудования; остальные методы интерфейса недостижимы (встраивает интерфейс).
type fakePeriodicRepo struct {
	repository.Equipment

	unit *models.Equipment
	// units — список для Get (сидирование/reconcile по нескольким единицам).
	units []*models.Equipment

	templates map[uuid.UUID]*models.EquipmentTypePeriodicTask

	pending []*models.EquipmentPeriodicTaskInstance
	// claimResult / claimCalled — поведение атомарного claim pending → created.
	claimResult  bool
	claimCalled  bool
	revertCalled bool
	// ticketSet — результат SetPeriodicTaskInstanceTicket.
	ticketSetInstance   *models.EquipmentPeriodicTaskInstance
	ticketSetTicketID   uuid.UUID
	ticketSetNextAt     time.Time
	ticketSetNextIsNull bool

	// Завершение цепочки (base_mode = completion).
	instanceByTicket *models.EquipmentPeriodicTaskInstance
	nextSetClaimed   bool
	nextSetCalled    bool
	nextSetAt        time.Time

	createdInstances []*models.EquipmentPeriodicTaskInstance
	// Поля install-ветки: createConflict имитирует конфликт уникального
	// индекса (pending уже существует), installed/moment — предикат и момент
	// установки, manualCancelAfter — ручная отмена после установки.
	createConflict     bool
	pendingInstall     []*models.EquipmentPeriodicTaskInstance
	staleCancelCalls   int
	installed          bool
	installationMoment *models.EquipmentInstallationMoment
	manualCancelAfter  bool
	cancelledReasons   []models.PeriodicCancelReason
	hasInstances       bool
	// rescheduleCalls — перезаписи расписания pending (manual run с shift).
	rescheduleCalls []struct {
		instanceID  uuid.UUID
		scheduledAt time.Time
	}
}

func (f *fakePeriodicRepo) GetByID(_ context.Context, req *models.GetEquipmentByIdDTO) (*models.Equipment, error) {
	if f.unit == nil {
		return nil, models.ErrNotFound
	}
	unit := *f.unit
	unit.ID, unit.RealmID = req.ID, req.RealmID
	return &unit, nil
}

func (f *fakePeriodicRepo) GetPeriodicTaskTemplates(_ context.Context, _ uuid.UUID, _ *uuid.UUID) ([]*models.EquipmentTypePeriodicTask, error) {
	result := []*models.EquipmentTypePeriodicTask{}
	for _, t := range f.templates {
		result = append(result, t)
	}
	return result, nil
}

func (f *fakePeriodicRepo) GetPeriodicTaskTemplateByID(_ context.Context, _ repository.Tx, id uuid.UUID, _ uuid.UUID) (*models.EquipmentTypePeriodicTask, error) {
	t, ok := f.templates[id]
	if !ok {
		return nil, models.ErrNotFound
	}
	return t, nil
}

func (f *fakePeriodicRepo) CreatePeriodicTaskTemplate(_ context.Context, _ repository.Tx, dto *models.EquipmentTypePeriodicTaskDTO) (*models.EquipmentTypePeriodicTask, error) {
	return &models.EquipmentTypePeriodicTask{
		ID:                     uuid.New(),
		RealmID:                dto.RealmID,
		EquipmentTypeID:        dto.EquipmentTypeID,
		Title:                  dto.Title,
		PeriodYears:            dto.PeriodYears,
		PeriodMonths:           dto.PeriodMonths,
		PeriodDays:             dto.PeriodDays,
		CategoryID:             dto.CategoryID,
		AutoStartOnFirstAssign: dto.AutoStartOnFirstAssign,
		AutoStartOnInstall:     dto.AutoStartOnInstall,
		Enabled:                dto.Enabled,
		CreatedBy:              dto.CreatedBy,
	}, nil
}

func (f *fakePeriodicRepo) GetPendingPeriodicTasks(_ context.Context, _ time.Time, _ int) ([]*models.EquipmentPeriodicTaskInstance, error) {
	return f.pending, nil
}

func (f *fakePeriodicRepo) CreatePeriodicTaskInstance(_ context.Context, _ repository.Tx, instance *models.EquipmentPeriodicTaskInstance) (bool, error) {
	if f.createConflict {
		return false, nil
	}
	f.createdInstances = append(f.createdInstances, instance)
	return true, nil
}

func (f *fakePeriodicRepo) CancelPendingPeriodicTaskInstances(_ context.Context, _, _ uuid.UUID, reason models.PeriodicCancelReason) error {
	f.cancelledReasons = append(f.cancelledReasons, reason)
	return nil
}

func (f *fakePeriodicRepo) HasManualCancelAfter(_ context.Context, _, _, _ uuid.UUID, _ time.Time) (bool, error) {
	return f.manualCancelAfter, nil
}

func (f *fakePeriodicRepo) IsInstalled(_ context.Context, _ uuid.UUID) (bool, error) {
	return f.installed, nil
}

func (f *fakePeriodicRepo) GetInstallationMoment(_ context.Context, _ uuid.UUID) (*models.EquipmentInstallationMoment, error) {
	return f.installationMoment, nil
}

func (f *fakePeriodicRepo) CancelStaleInstallPeriodicTasks(_ context.Context) (int64, error) {
	f.staleCancelCalls++
	if !f.installed && len(f.pendingInstall) > 0 {
		f.cancelledReasons = append(f.cancelledReasons, models.PeriodicCancelRemoval)
		return 1, nil
	}
	return 0, nil
}

func (f *fakePeriodicRepo) GetInstallReconcileCandidates(_ context.Context, _, _, _ uuid.UUID) ([]*models.Equipment, error) {
	// Имитирует SQL-фильтр кандидатов: установлена, жива, нет живых экземпляров.
	if !f.installed || f.hasInstances {
		return []*models.Equipment{}, nil
	}
	units := f.units
	if units == nil && f.unit != nil {
		units = []*models.Equipment{f.unit}
	}
	result := []*models.Equipment{}
	for _, u := range units {
		if u.Status != models.EquipmentStatusWrittenOff {
			result = append(result, u)
		}
	}
	return result, nil
}

func (f *fakePeriodicRepo) GetEnabledInstallPeriodicTaskTemplates(_ context.Context) ([]*models.EquipmentTypePeriodicTask, error) {
	result := []*models.EquipmentTypePeriodicTask{}
	for _, t := range f.templates {
		if t.Enabled && t.AutoStartOnInstall && t.CreatedBy != nil {
			result = append(result, t)
		}
	}
	return result, nil
}

func (f *fakePeriodicRepo) Get(_ context.Context, filter *models.EquipmentFilter) ([]*models.Equipment, int, error) {
	if f.units != nil {
		return f.units, len(f.units), nil
	}
	if f.unit == nil {
		return []*models.Equipment{}, 0, nil
	}
	return []*models.Equipment{f.unit}, 1, nil
}

func (f *fakePeriodicRepo) UpdatePeriodicTaskInstance(_ context.Context, _ repository.Tx, instance *models.EquipmentPeriodicTaskInstance) error {
	f.ticketSetInstance = instance
	return nil
}

func (f *fakePeriodicRepo) ClaimPeriodicTaskInstance(_ context.Context, _ repository.Tx, _ uuid.UUID, _ uuid.UUID) (bool, error) {
	f.claimCalled = true
	return f.claimResult, nil
}

func (f *fakePeriodicRepo) RevertPeriodicTaskClaim(_ context.Context, _ repository.Tx, _ uuid.UUID, _ uuid.UUID, _ time.Time, _ *uuid.UUID) error {
	f.revertCalled = true
	return nil
}

func (f *fakePeriodicRepo) SetPeriodicTaskInstanceTicket(_ context.Context, _ repository.Tx, instance *models.EquipmentPeriodicTaskInstance, ticketID uuid.UUID, nextScheduledAt *time.Time) error {
	f.ticketSetInstance = instance
	f.ticketSetTicketID = ticketID
	f.ticketSetNextIsNull = nextScheduledAt == nil
	if nextScheduledAt != nil {
		f.ticketSetNextAt = *nextScheduledAt
	}
	return nil
}

func (f *fakePeriodicRepo) GetPeriodicTaskInstanceByTicketID(_ context.Context, _ uuid.UUID) (*models.EquipmentPeriodicTaskInstance, error) {
	return f.instanceByTicket, nil
}

func (f *fakePeriodicRepo) SetPeriodicTaskInstanceNextScheduledAt(_ context.Context, _ repository.Tx, _ uuid.UUID, _ uuid.UUID, nextAt time.Time) (bool, error) {
	f.nextSetCalled = true
	f.nextSetAt = nextAt
	return f.nextSetClaimed, nil
}

func (f *fakePeriodicRepo) ReschedulePendingInstance(_ context.Context, _ repository.Tx, instance *models.EquipmentPeriodicTaskInstance, scheduledAt time.Time) error {
	f.rescheduleCalls = append(f.rescheduleCalls, struct {
		instanceID  uuid.UUID
		scheduledAt time.Time
	}{instance.ID, scheduledAt})
	return nil
}

func (f *fakePeriodicRepo) HasPeriodicTaskInstances(_ context.Context, templateID, equipmentID, _ uuid.UUID) (bool, error) {
	if f.hasInstances {
		return true, nil
	}
	for _, i := range f.createdInstances {
		if i.TemplateID == templateID && i.EquipmentID == equipmentID && i.Status != models.TaskInstanceCancelled {
			return true, nil
		}
	}
	return false, nil
}

func (f *fakePeriodicRepo) GetPendingPeriodicTaskInstance(_ context.Context, templateID, equipmentID, realmID uuid.UUID) (*models.EquipmentPeriodicTaskInstance, error) {
	for _, i := range f.pending {
		if i.TemplateID == templateID && i.EquipmentID == equipmentID && i.RealmID == realmID && i.Status == models.TaskInstancePending {
			return i, nil
		}
	}
	return nil, nil
}

func (f *fakePeriodicRepo) GetLastAssignmentForEquipment(_ context.Context, _ uuid.UUID) (*models.EquipmentAssignment, error) {
	return nil, nil
}

// TestEquipmentPeriodicTaskService_CreateTemplate_InvalidPeriod: период должен быть
// задан хотя бы одним ненулевым компонентом (годы/месяцы/дни).
func TestEquipmentPeriodicTaskService_CreateTemplate_InvalidPeriod(t *testing.T) {
	svc := NewEquipmentPeriodicTaskService(&EquipmentPeriodicTaskDeps{
		Repo:      &fakePeriodicRepo{},
		TxManager: &mocks.MockTransactionManager{},
	})

	_, err := svc.CreatePeriodicTaskTemplate(context.Background(), &models.EquipmentTypePeriodicTaskDTO{
		RealmID:         uuid.New(),
		EquipmentTypeID: uuid.New(),
		Title:           "Проверка оборудования",
		CategoryID:      uuid.New(),
		PeriodYears:     0,
		PeriodMonths:    0,
		PeriodDays:      0,
	})
	require.Error(t, err)

	_, err = svc.CreatePeriodicTaskTemplate(context.Background(), &models.EquipmentTypePeriodicTaskDTO{
		RealmID:         uuid.New(),
		EquipmentTypeID: uuid.New(),
		Title:           "Проверка оборудования",
		CategoryID:      uuid.New(),
		PeriodYears:     0,
		PeriodMonths:    3,
		PeriodDays:      0,
	})
	require.NoError(t, err)
}

// TestEquipmentPeriodicTaskService_CreateTemplate_CreateAheadDays: аванс обязан
// быть меньше периода. Иначе pending создаётся после claim'а текущей заявки и
// сразу попадает в окно создания — цепочка плодила бы заявку на каждом тике.
func TestEquipmentPeriodicTaskService_CreateTemplate_CreateAheadDays(t *testing.T) {
	svc := NewEquipmentPeriodicTaskService(&EquipmentPeriodicTaskDeps{
		Repo:      &fakePeriodicRepo{},
		TxManager: &mocks.MockTransactionManager{},
	})

	makeDTO := func(ahead int) *models.EquipmentTypePeriodicTaskDTO {
		return &models.EquipmentTypePeriodicTaskDTO{
			RealmID:         uuid.New(),
			EquipmentTypeID: uuid.New(),
			Title:           "Проверка оборудования",
			CategoryID:      uuid.New(),
			PeriodMonths:    1,
			BaseMode:        models.PeriodicBasePlan,
			CreateAheadDays: ahead,
		}
	}

	// Месяц — минимум 28 дней: аванс, равный периоду или больше, отклоняется.
	for _, ahead := range []int{28, 90} {
		_, err := svc.CreatePeriodicTaskTemplate(context.Background(), makeDTO(ahead))
		require.Error(t, err)
	}

	// Меньше периода — принимается.
	_, err := svc.CreatePeriodicTaskTemplate(context.Background(), makeDTO(27))
	require.NoError(t, err)
}

// TestEquipmentPeriodicTaskService_ProcessPendingTask_CreatesTicket: pending → claim →
// заявка (создателем = автор шаблона) → следующий pending на расписании + период.
func TestEquipmentPeriodicTaskService_ProcessPendingTask_CreatesTicket(t *testing.T) {
	ctx := context.Background()
	authorID := uuid.New()
	realmID := uuid.New()
	templateID := uuid.New()
	categoryID := uuid.New()
	equipmentID := uuid.New()
	assignmentID := uuid.New()

	template := &models.EquipmentTypePeriodicTask{
		ID:                     templateID,
		RealmID:                realmID,
		EquipmentTypeID:        uuid.New(),
		Title:                  "Проверка оборудования",
		Description:            "Проверить исправность",
		PeriodYears:            2,
		CategoryID:             categoryID,
		Priority:               "medium",
		AutoStartOnFirstAssign: false,
		Enabled:                true,
		CreatedBy:              &authorID,
	}
	eq := &models.Equipment{ID: equipmentID, RealmID: realmID, Name: "Ноутбук", InventoryNumber: mocks.StrPtr("000001")}
	scheduledAt := time.Now().UTC().AddDate(-2, 0, 0)

	repo := &fakePeriodicRepo{
		unit:      eq,
		templates: map[uuid.UUID]*models.EquipmentTypePeriodicTask{templateID: template},
		pending: []*models.EquipmentPeriodicTaskInstance{{
			ID:               uuid.New(),
			RealmID:          realmID,
			TemplateID:       templateID,
			EquipmentID:      equipmentID,
			Status:           models.TaskInstancePending,
			ScheduledAt:      scheduledAt,
			LastAssignmentID: &assignmentID,
			CreatedBy:        &authorID,
		}},
		claimResult: true,
	}
	creator := &fakeTicketCreator{}
	cats := &mocks.FakeCategoriesSvc{}
	cats.GetByIDFn = func(_ context.Context, req *models.GetCategoryByIdDTO) (*models.Category, error) {
		return &models.Category{ID: req.ID, Name: "IT", GroupID: uuid.New()}, nil
	}
	svc := NewEquipmentPeriodicTaskService(&EquipmentPeriodicTaskDeps{
		Repo:       repo,
		TxManager:  &mocks.MockTransactionManager{},
		Tickets:    creator,
		Categories: cats,
	})

	require.NoError(t, svc.ProcessPendingTasks(ctx))

	require.Len(t, creator.created, 1)
	ticket := creator.created[0]
	require.NotNil(t, ticket.ID)
	assert.Equal(t, authorID, ticket.CreatorID)
	require.NotNil(t, ticket.OwnerID)
	assert.Equal(t, authorID, *ticket.OwnerID)
	require.NotNil(t, ticket.GroupID)
	assert.NotEqual(t, uuid.Nil, *ticket.GroupID)
	require.NotNil(t, ticket.EquipmentID)
	assert.Equal(t, equipmentID, *ticket.EquipmentID)
	assert.Equal(t, authorID, ticket.Actor.ID)
	assert.True(t, ticket.Status == models.StatusOpen || ticket.Status == "")
	assert.Equal(t, models.Priority("medium"), ticket.Priority)

	// Заявка привязана к созданному экземпляру, следующий старт — от расписания + период.
	require.NotNil(t, repo.ticketSetInstance)
	assert.Equal(t, *ticket.ID, repo.ticketSetTicketID)
	nextAt := scheduledAt.AddDate(2, 0, 0)
	assert.True(t, repo.ticketSetNextAt.Equal(nextAt), "next scheduled at %v, want %v", repo.ticketSetNextAt, nextAt)
	require.Len(t, repo.createdInstances, 1)
	assert.True(t, repo.createdInstances[0].ScheduledAt.Equal(nextAt))
}

// TestEquipmentPeriodicTaskService_ProcessPendingTask_ClaimFail_Skips: если claim не
// удался (уже обработан конкурентным тиком) — заявка не создаётся.
func TestEquipmentPeriodicTaskService_ProcessPendingTask_ClaimFail_Skips(t *testing.T) {
	ctx := context.Background()
	authorID := uuid.New()
	realmID := uuid.New()
	templateID := uuid.New()
	categoryID := uuid.New()
	equipmentID := uuid.New()
	assignmentID := uuid.New()

	template := &models.EquipmentTypePeriodicTask{
		ID:              templateID,
		RealmID:         realmID,
		EquipmentTypeID: uuid.New(),
		Title:           "Проверка оборудования",
		Description:     "Проверить исправность",
		PeriodYears:     2,
		CategoryID:      categoryID,
		Priority:        "medium",
		Enabled:         true,
		CreatedBy:       &authorID,
	}
	eq := &models.Equipment{ID: equipmentID, RealmID: realmID, Name: "Ноутбук", InventoryNumber: mocks.StrPtr("000001")}
	scheduledAt := time.Now().UTC().AddDate(-2, 0, 0)

	repo := &fakePeriodicRepo{
		unit:      eq,
		templates: map[uuid.UUID]*models.EquipmentTypePeriodicTask{templateID: template},
		pending: []*models.EquipmentPeriodicTaskInstance{{
			ID:               uuid.New(),
			RealmID:          realmID,
			TemplateID:       templateID,
			EquipmentID:      equipmentID,
			Status:           models.TaskInstancePending,
			ScheduledAt:      scheduledAt,
			LastAssignmentID: &assignmentID,
			CreatedBy:        &authorID,
		}},
		claimResult: false,
	}
	creator := &fakeTicketCreator{}
	cats := &mocks.FakeCategoriesSvc{}
	cats.GetByIDFn = func(_ context.Context, req *models.GetCategoryByIdDTO) (*models.Category, error) {
		return &models.Category{ID: req.ID, Name: "IT", GroupID: uuid.New()}, nil
	}
	svc := NewEquipmentPeriodicTaskService(&EquipmentPeriodicTaskDeps{
		Repo:       repo,
		TxManager:  &mocks.MockTransactionManager{},
		Tickets:    creator,
		Categories: cats,
	})

	require.NoError(t, svc.ProcessPendingTasks(ctx))
	assert.Empty(t, creator.created)
	assert.False(t, repo.revertCalled)
}

// TestEquipmentPeriodicTaskService_ProcessPendingTask_TicketFail_RevertsClaim: сбой
// создания заявки откатывает claim — задача не потеряется, повторится на следующем тике.
func TestEquipmentPeriodicTaskService_ProcessPendingTask_TicketFail_RevertsClaim(t *testing.T) {
	ctx := context.Background()
	authorID := uuid.New()
	realmID := uuid.New()
	templateID := uuid.New()
	categoryID := uuid.New()
	equipmentID := uuid.New()
	assignmentID := uuid.New()

	template := &models.EquipmentTypePeriodicTask{
		ID:              templateID,
		RealmID:         realmID,
		EquipmentTypeID: uuid.New(),
		Title:           "Проверка оборудования",
		Description:     "Проверить исправность",
		PeriodYears:     2,
		CategoryID:      categoryID,
		Priority:        "medium",
		Enabled:         true,
		CreatedBy:       &authorID,
	}
	eq := &models.Equipment{ID: equipmentID, RealmID: realmID, Name: "Ноутбук", InventoryNumber: mocks.StrPtr("000001")}
	scheduledAt := time.Now().UTC().AddDate(-2, 0, 0)

	repo := &fakePeriodicRepo{
		unit:      eq,
		templates: map[uuid.UUID]*models.EquipmentTypePeriodicTask{templateID: template},
		pending: []*models.EquipmentPeriodicTaskInstance{{
			ID:               uuid.New(),
			RealmID:          realmID,
			TemplateID:       templateID,
			EquipmentID:      equipmentID,
			Status:           models.TaskInstancePending,
			ScheduledAt:      scheduledAt,
			LastAssignmentID: &assignmentID,
			CreatedBy:        &authorID,
		}},
		claimResult: true,
	}
	creator := &fakeTicketCreator{err: assert.AnError}
	cats := &mocks.FakeCategoriesSvc{}
	cats.GetByIDFn = func(_ context.Context, req *models.GetCategoryByIdDTO) (*models.Category, error) {
		return &models.Category{ID: req.ID, Name: "IT", GroupID: uuid.New()}, nil
	}
	svc := NewEquipmentPeriodicTaskService(&EquipmentPeriodicTaskDeps{
		Repo:       repo,
		TxManager:  &mocks.MockTransactionManager{},
		Tickets:    creator,
		Categories: cats,
	})

	assert.NoError(t, svc.ProcessPendingTasks(ctx))
	assert.True(t, repo.revertCalled)
	assert.Nil(t, repo.ticketSetInstance)
}

// TestEquipmentPeriodicTaskService_ManualRun_ShiftReschedulesChain: ручной запуск с
// shift=true создаёт заявку сейчас и перепланирует следующий старт на now + период.
func TestEquipmentPeriodicTaskService_ManualRun_ShiftReschedulesChain(t *testing.T) {
	ctx := context.Background()
	authorID := uuid.New()
	realmID := uuid.New()
	templateID := uuid.New()
	categoryID := uuid.New()
	equipmentID := uuid.New()
	assignmentID := uuid.New()
	actorID := uuid.New()

	template := &models.EquipmentTypePeriodicTask{
		ID:              templateID,
		RealmID:         realmID,
		EquipmentTypeID: uuid.New(),
		Title:           "Проверка оборудования",
		Description:     "Проверить исправность",
		PeriodYears:     0,
		PeriodMonths:    0,
		PeriodDays:      7,
		CategoryID:      categoryID,
		Priority:        "medium",
		Enabled:         true,
		CreatedBy:       &authorID,
	}
	eq := &models.Equipment{ID: equipmentID, RealmID: realmID, Name: "Ноутбук", InventoryNumber: mocks.StrPtr("000001")}
	pending := &models.EquipmentPeriodicTaskInstance{
		ID:               uuid.New(),
		RealmID:          realmID,
		TemplateID:       templateID,
		EquipmentID:      equipmentID,
		Status:           models.TaskInstancePending,
		ScheduledAt:      time.Now().UTC().AddDate(0, 0, -3),
		LastAssignmentID: &assignmentID,
		CreatedBy:        &authorID,
	}

	repo := &fakePeriodicRepo{
		unit:      eq,
		templates: map[uuid.UUID]*models.EquipmentTypePeriodicTask{templateID: template},
		pending:   []*models.EquipmentPeriodicTaskInstance{pending},
	}
	creator := &fakeTicketCreator{}
	cats := &mocks.FakeCategoriesSvc{}
	cats.GetByIDFn = func(_ context.Context, req *models.GetCategoryByIdDTO) (*models.Category, error) {
		return &models.Category{ID: req.ID, Name: "IT", GroupID: uuid.New()}, nil
	}
	svc := NewEquipmentPeriodicTaskService(&EquipmentPeriodicTaskDeps{
		Repo:       repo,
		TxManager:  &mocks.MockTransactionManager{},
		Tickets:    creator,
		Categories: cats,
	})

	err := svc.ManualRunTask(ctx, &models.ManualPeriodicTaskRunDTO{
		RealmID:     realmID,
		TemplateID:  templateID,
		EquipmentID: equipmentID,
		ShiftNext:   true,
	}, &models.Actor{ID: actorID, Name: "Ручной запуск"})
	require.NoError(t, err)
	require.Len(t, creator.created, 1)

	// Расписание заменено на «сейчас»: ручной запуск заменяет ближайший плановый.
	require.Len(t, repo.rescheduleCalls, 1)
	assert.WithinDuration(t, time.Now().UTC(), repo.rescheduleCalls[0].scheduledAt, time.Minute)
	assert.Equal(t, pending.ID, repo.rescheduleCalls[0].instanceID)

	// Заявка создана от имени инициатора ручного запуска.
	ticket := creator.created[0]
	assert.Equal(t, actorID, ticket.CreatorID)

	// Следующий автоматический старт — ровно через период (now + 7 дней), а не через два.
	require.Len(t, repo.createdInstances, 1)
	wantNext := time.Now().UTC().AddDate(0, 0, 7)
	assert.WithinDuration(t, wantNext, repo.createdInstances[0].ScheduledAt, time.Minute)
}

// TestEquipmentPeriodicTaskService_ManualRun_NoPending_CreatesChainStart: при отсутствии
// pending ручной запуск создаёт старт цепочки (now) и заявку сейчас.
func TestEquipmentPeriodicTaskService_ManualRun_NoPending_CreatesChainStart(t *testing.T) {
	ctx := context.Background()
	authorID := uuid.New()
	realmID := uuid.New()
	templateID := uuid.New()
	categoryID := uuid.New()
	equipmentID := uuid.New()
	actorID := uuid.New()

	template := &models.EquipmentTypePeriodicTask{
		ID:              templateID,
		RealmID:         realmID,
		EquipmentTypeID: uuid.New(),
		Title:           "Проверка оборудования",
		Description:     "Проверить испправность",
		PeriodYears:     0,
		PeriodMonths:    0,
		PeriodDays:      7,
		CategoryID:      categoryID,
		Priority:        "medium",
		Enabled:         true,
		CreatedBy:       &authorID,
	}
	eq := &models.Equipment{ID: equipmentID, RealmID: realmID, Name: "Ноутбук", InventoryNumber: mocks.StrPtr("000001")}

	repo := &fakePeriodicRepo{
		unit:      eq,
		templates: map[uuid.UUID]*models.EquipmentTypePeriodicTask{templateID: template},
	}
	creator := &fakeTicketCreator{}
	cats := &mocks.FakeCategoriesSvc{}
	cats.GetByIDFn = func(_ context.Context, req *models.GetCategoryByIdDTO) (*models.Category, error) {
		return &models.Category{ID: req.ID, Name: "IT", GroupID: uuid.New()}, nil
	}
	svc := NewEquipmentPeriodicTaskService(&EquipmentPeriodicTaskDeps{
		Repo:       repo,
		TxManager:  &mocks.MockTransactionManager{},
		Tickets:    creator,
		Categories: cats,
	})

	err := svc.ManualRunTask(ctx, &models.ManualPeriodicTaskRunDTO{
		RealmID:     realmID,
		TemplateID:  templateID,
		EquipmentID: equipmentID,
		ShiftNext:   false,
	}, &models.Actor{ID: actorID, Name: "Ручной запуск"})
	require.NoError(t, err)
	require.Len(t, creator.created, 1)

	// Старт цепочки создан на now, следующий — через период: initial + next.
	require.Len(t, repo.createdInstances, 2)
	wantNext := time.Now().UTC().AddDate(0, 0, 7)
	assert.WithinDuration(t, wantNext, repo.createdInstances[len(repo.createdInstances)-1].ScheduledAt, time.Minute)
}

// TestEquipmentPeriodicTaskService_ManualRun_CreateAhead_SetsFutureDueDate: ручной
// запуск создаёт заявку сейчас, поэтому её срок — «сейчас + аванс» (тот же
// интервал «заявка появляется за N дней до срока»). Срок «сейчас» сделал бы
// заявку просроченной сразу после создания.
func TestEquipmentPeriodicTaskService_ManualRun_CreateAhead_SetsFutureDueDate(t *testing.T) {
	ctx := context.Background()
	authorID := uuid.New()
	realmID := uuid.New()
	templateID := uuid.New()
	equipmentID := uuid.New()

	template := &models.EquipmentTypePeriodicTask{
		ID:              templateID,
		RealmID:         realmID,
		EquipmentTypeID: uuid.New(),
		Title:           "Проверка оборудования",
		PeriodDays:      30,
		CategoryID:      uuid.New(),
		Priority:        "medium",
		Enabled:         true,
		CreatedBy:       &authorID,
		CreateAheadDays: 3,
	}
	eq := &models.Equipment{ID: equipmentID, RealmID: realmID, Name: "Ноутбук", InventoryNumber: mocks.StrPtr("000001")}
	repo := &fakePeriodicRepo{
		unit:      eq,
		templates: map[uuid.UUID]*models.EquipmentTypePeriodicTask{templateID: template},
	}
	creator := &fakeTicketCreator{}
	cats := &mocks.FakeCategoriesSvc{}
	cats.GetByIDFn = func(_ context.Context, req *models.GetCategoryByIdDTO) (*models.Category, error) {
		return &models.Category{ID: req.ID, Name: "IT", GroupID: uuid.New()}, nil
	}
	svc := NewEquipmentPeriodicTaskService(&EquipmentPeriodicTaskDeps{
		Repo:       repo,
		TxManager:  &mocks.MockTransactionManager{},
		Tickets:    creator,
		Categories: cats,
	})

	err := svc.ManualRunTask(ctx, &models.ManualPeriodicTaskRunDTO{
		RealmID:     realmID,
		TemplateID:  templateID,
		EquipmentID: equipmentID,
		ShiftNext:   false,
	}, &models.Actor{ID: uuid.New(), Name: "Ручной запуск"})
	require.NoError(t, err)
	require.Len(t, creator.created, 1)
	require.NotNil(t, creator.created[0].DueDate)
	assert.WithinDuration(t, time.Now().UTC().AddDate(0, 0, 3), *creator.created[0].DueDate, time.Minute)
}

// TestEquipmentPeriodicTaskService_StartPeriodicTasksForAssignment: при выдаче единицы
// автостарт создаёт pending на дату выдачи + период, если цепочка ещё не заводилась.
func TestEquipmentPeriodicTaskService_StartPeriodicTasksForAssignment(t *testing.T) {
	ctx := context.Background()
	authorID := uuid.New()
	realmID := uuid.New()
	equipmentID := uuid.New()
	assignedAt := time.Now().UTC().AddDate(-1, 0, 0)

	repo := &fakePeriodicRepo{
		unit: &models.Equipment{ID: equipmentID, RealmID: realmID, Name: "Ноутбук", TypeID: mocks.Ptr(uuid.New())},
		templates: map[uuid.UUID]*models.EquipmentTypePeriodicTask{uuid.New(): {
			ID:                     uuid.New(),
			RealmID:                realmID,
			EquipmentTypeID:        uuid.New(),
			Title:                  "Проверка оборудования",
			Description:            "Проверить исправность",
			PeriodYears:            1,
			CategoryID:             uuid.New(),
			Priority:               "medium",
			AutoStartOnFirstAssign: true,
			Enabled:                true,
			CreatedBy:              &authorID,
		}},
	}
	svc := NewEquipmentPeriodicTaskService(&EquipmentPeriodicTaskDeps{
		Repo:      repo,
		TxManager: &mocks.MockTransactionManager{},
	})

	require.NoError(t, svc.StartPeriodicTasksForAssignment(ctx, equipmentID, realmID, assignedAt))
	require.Len(t, repo.createdInstances, 1)
	wantStart := assignedAt.AddDate(1, 0, 0)
	assert.True(t, repo.createdInstances[0].ScheduledAt.Equal(wantStart))
	assert.Equal(t, models.TaskInstancePending, repo.createdInstances[0].Status)
}

// TestEquipmentPeriodicTaskService_ProcessPendingTask_CreateAhead_SetsDueDate:
// при create_ahead_days > 0 заявка создаётся раньше плановой даты, а срок
// (due_date) совпадает с плановой датой экземпляра.
func TestEquipmentPeriodicTaskService_ProcessPendingTask_CreateAhead_SetsDueDate(t *testing.T) {
	ctx := context.Background()
	authorID := uuid.New()
	realmID := uuid.New()
	templateID := uuid.New()
	equipmentID := uuid.New()

	template := &models.EquipmentTypePeriodicTask{
		ID:              templateID,
		RealmID:         realmID,
		EquipmentTypeID: uuid.New(),
		Title:           "Проверка оборудования",
		PeriodMonths:    1,
		CategoryID:      uuid.New(),
		Priority:        "medium",
		CreateAheadDays: 3,
		Enabled:         true,
		CreatedBy:       &authorID,
	}
	scheduledAt := time.Now().UTC().AddDate(0, 0, 2)

	repo := &fakePeriodicRepo{
		unit:      &models.Equipment{ID: equipmentID, RealmID: realmID, Name: "Ноутбук", InventoryNumber: mocks.StrPtr("000001")},
		templates: map[uuid.UUID]*models.EquipmentTypePeriodicTask{templateID: template},
		pending: []*models.EquipmentPeriodicTaskInstance{{
			ID:          uuid.New(),
			RealmID:     realmID,
			TemplateID:  templateID,
			EquipmentID: equipmentID,
			Status:      models.TaskInstancePending,
			ScheduledAt: scheduledAt,
			CreatedBy:   &authorID,
		}},
		claimResult: true,
	}
	creator := &fakeTicketCreator{}
	cats := &mocks.FakeCategoriesSvc{}
	cats.GetByIDFn = func(_ context.Context, req *models.GetCategoryByIdDTO) (*models.Category, error) {
		return &models.Category{ID: req.ID, GroupID: uuid.New()}, nil
	}
	svc := NewEquipmentPeriodicTaskService(&EquipmentPeriodicTaskDeps{
		Repo:       repo,
		TxManager:  &mocks.MockTransactionManager{},
		Tickets:    creator,
		Categories: cats,
	})

	require.NoError(t, svc.ProcessPendingTasks(ctx))
	require.Len(t, creator.created, 1)
	require.NotNil(t, creator.created[0].DueDate)
	assert.True(t, creator.created[0].DueDate.Equal(scheduledAt))
	// Плановая цепочка не сдвигается: следующий запуск по-прежнему от расписания + период.
	assert.True(t, repo.ticketSetNextAt.Equal(scheduledAt.AddDate(0, 1, 0)))
}

// TestEquipmentPeriodicTaskService_ProcessPendingTask_CompletionMode_NoNext:
// в режиме «от даты выполнения» следующий pending не создаётся вместе с заявкой —
// его планирует OnTicketCompleted по факту завершения.
func TestEquipmentPeriodicTaskService_ProcessPendingTask_CompletionMode_NoNext(t *testing.T) {
	ctx := context.Background()
	authorID := uuid.New()
	realmID := uuid.New()
	templateID := uuid.New()
	categoryID := uuid.New()
	equipmentID := uuid.New()

	template := &models.EquipmentTypePeriodicTask{
		ID:              templateID,
		RealmID:         realmID,
		EquipmentTypeID: uuid.New(),
		Title:           "Проверка оборудования",
		PeriodMonths:    1,
		CategoryID:      categoryID,
		Priority:        "medium",
		BaseMode:        models.PeriodicBaseCompletion,
		Enabled:         true,
		CreatedBy:       &authorID,
	}
	eq := &models.Equipment{ID: equipmentID, RealmID: realmID, Name: "Ноутбук", InventoryNumber: mocks.StrPtr("000001")}

	repo := &fakePeriodicRepo{
		unit:      eq,
		templates: map[uuid.UUID]*models.EquipmentTypePeriodicTask{templateID: template},
		pending: []*models.EquipmentPeriodicTaskInstance{{
			ID:          uuid.New(),
			RealmID:     realmID,
			TemplateID:  templateID,
			EquipmentID: equipmentID,
			Status:      models.TaskInstancePending,
			ScheduledAt: time.Now().UTC().Add(-time.Hour),
			CreatedBy:   &authorID,
		}},
		claimResult: true,
	}
	creator := &fakeTicketCreator{}
	cats := &mocks.FakeCategoriesSvc{}
	cats.GetByIDFn = func(_ context.Context, req *models.GetCategoryByIdDTO) (*models.Category, error) {
		return &models.Category{ID: req.ID, GroupID: uuid.New()}, nil
	}
	svc := NewEquipmentPeriodicTaskService(&EquipmentPeriodicTaskDeps{
		Repo:       repo,
		TxManager:  &mocks.MockTransactionManager{},
		Tickets:    creator,
		Categories: cats,
	})

	require.NoError(t, svc.ProcessPendingTasks(ctx))
	require.Len(t, creator.created, 1)
	require.NotNil(t, repo.ticketSetInstance)
	assert.True(t, repo.ticketSetNextIsNull, "в completion-режиме next_scheduled_at не проставляется")
	assert.Empty(t, repo.createdInstances, "следующий pending создаётся только по завершении заявки")
}

// TestEquipmentPeriodicTaskService_OnTicketCompleted_SchedulesNext: завершение
// заявки в completion-режиме создаёт следующий pending от даты выполнения.
func TestEquipmentPeriodicTaskService_OnTicketCompleted_SchedulesNext(t *testing.T) {
	ctx := context.Background()
	realmID := uuid.New()
	instanceID := uuid.New()
	templateID := uuid.New()
	equipmentID := uuid.New()
	assignmentID := uuid.New()
	authorID := uuid.New()
	completedAt := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

	instance := &models.EquipmentPeriodicTaskInstance{
		ID:               instanceID,
		RealmID:          realmID,
		TemplateID:       templateID,
		EquipmentID:      equipmentID,
		Status:           models.TaskInstanceCreated,
		ScheduledAt:      completedAt.AddDate(0, -1, 0),
		LastAssignmentID: &assignmentID,
		CreatedBy:        &authorID,
	}
	repo := &fakePeriodicRepo{
		templates: map[uuid.UUID]*models.EquipmentTypePeriodicTask{templateID: {
			ID:           templateID,
			RealmID:      realmID,
			PeriodMonths: 2,
			BaseMode:     models.PeriodicBaseCompletion,
			Enabled:      true,
			CreatedBy:    &authorID,
		}},
		instanceByTicket: instance,
		nextSetClaimed:   true,
	}
	svc := NewEquipmentPeriodicTaskService(&EquipmentPeriodicTaskDeps{
		Repo:      repo,
		TxManager: &mocks.MockTransactionManager{},
	})

	require.NoError(t, svc.OnTicketCompleted(ctx, uuid.New(), completedAt))
	require.True(t, repo.nextSetCalled)
	require.Len(t, repo.createdInstances, 1)
	wantNext := completedAt.AddDate(0, 2, 0)
	assert.True(t, repo.nextSetAt.Equal(wantNext))
	assert.True(t, repo.createdInstances[0].ScheduledAt.Equal(wantNext))
	assert.Equal(t, models.TaskInstancePending, repo.createdInstances[0].Status)
	assert.Equal(t, &assignmentID, repo.createdInstances[0].LastAssignmentID)
	assert.Equal(t, &authorID, repo.createdInstances[0].CreatedBy)
}

// TestEquipmentPeriodicTaskService_OnTicketCompleted_Idempotent: повторное завершение
// (resolved → closed) не создаёт вторую цепочку.
func TestEquipmentPeriodicTaskService_OnTicketCompleted_Idempotent(t *testing.T) {
	ctx := context.Background()
	realmID := uuid.New()
	templateID := uuid.New()

	repo := &fakePeriodicRepo{
		templates: map[uuid.UUID]*models.EquipmentTypePeriodicTask{templateID: {
			ID:           templateID,
			RealmID:      realmID,
			PeriodMonths: 1,
			BaseMode:     models.PeriodicBaseCompletion,
			Enabled:      true,
		}},
		instanceByTicket: &models.EquipmentPeriodicTaskInstance{
			ID:         uuid.New(),
			RealmID:    realmID,
			TemplateID: templateID,
			Status:     models.TaskInstanceCreated,
		},
		nextSetClaimed: false,
	}
	svc := NewEquipmentPeriodicTaskService(&EquipmentPeriodicTaskDeps{
		Repo:      repo,
		TxManager: &mocks.MockTransactionManager{},
	})

	require.NoError(t, svc.OnTicketCompleted(ctx, uuid.New(), time.Now().UTC()))
	assert.Empty(t, repo.createdInstances)
	// Plan-шаблон не должен реагировать на завершение вовсе.
	repo.templates[templateID].BaseMode = models.PeriodicBasePlan
	repo.nextSetCalled = false
	require.NoError(t, svc.OnTicketCompleted(ctx, uuid.New(), time.Now().UTC()))
	assert.False(t, repo.nextSetCalled)
}

// TestEquipmentPeriodicTaskService_AuthorName фиксирует подпись автора
// периодической задачи: «Фамилия Имя (username)», без скобок при пустом логине.
// Пустое ФИО с логином сейчас даёт " (username)" — ведущий пробел подозрителен,
// но поведение сохраняется до отдельного решения (см. TODO.md).
func TestEquipmentPeriodicTaskService_AuthorName(t *testing.T) {
	userID := uuid.New()

	newSvc := func(mockUsers *mocks.MockUserService) *EquipmentPeriodicTaskService {
		return NewEquipmentPeriodicTaskService(&EquipmentPeriodicTaskDeps{Users: mockUsers})
	}

	t.Run("полные данные", func(t *testing.T) {
		mockUsers := new(mocks.MockUserService)
		mockUsers.On("GetByID", mock.Anything, userID).
			Return(&models.UserData{ID: userID, LastName: "Иванов", FirstName: "Иван", Username: "iivanov"}, nil).Once()
		assert.Equal(t, "Иванов Иван (iivanov)", newSvc(mockUsers).authorName(context.Background(), userID))
		mockUsers.AssertExpectations(t)
	})

	t.Run("без логина", func(t *testing.T) {
		mockUsers := new(mocks.MockUserService)
		mockUsers.On("GetByID", mock.Anything, userID).
			Return(&models.UserData{ID: userID, LastName: "Иванов", FirstName: "Иван"}, nil).Once()
		assert.Equal(t, "Иванов Иван", newSvc(mockUsers).authorName(context.Background(), userID))
		mockUsers.AssertExpectations(t)
	})

	t.Run("только логин — ведущий пробел", func(t *testing.T) {
		mockUsers := new(mocks.MockUserService)
		mockUsers.On("GetByID", mock.Anything, userID).
			Return(&models.UserData{ID: userID, Username: "iivanov"}, nil).Once()
		assert.Equal(t, " (iivanov)", newSvc(mockUsers).authorName(context.Background(), userID))
		mockUsers.AssertExpectations(t)
	})

	t.Run("ошибка загрузки", func(t *testing.T) {
		mockUsers := new(mocks.MockUserService)
		mockUsers.On("GetByID", mock.Anything, userID).Return(nil, models.ErrNotFound).Once()
		assert.Equal(t, "", newSvc(mockUsers).authorName(context.Background(), userID))
		mockUsers.AssertExpectations(t)
	})

	t.Run("пользователь не найден", func(t *testing.T) {
		mockUsers := new(mocks.MockUserService)
		mockUsers.On("GetByID", mock.Anything, userID).Return(nil, nil).Once()
		assert.Equal(t, "", newSvc(mockUsers).authorName(context.Background(), userID))
		mockUsers.AssertExpectations(t)
	})

	t.Run("сервис пользователей не задан", func(t *testing.T) {
		svc := NewEquipmentPeriodicTaskService(&EquipmentPeriodicTaskDeps{})
		assert.Equal(t, "", svc.authorName(context.Background(), userID))
	})
}

// installTemplateFixture — шаблон с автостартом от установки для install-тестов.
func installTemplateFixture(realmID, typeID, authorID uuid.UUID) *models.EquipmentTypePeriodicTask {
	return &models.EquipmentTypePeriodicTask{
		ID:                 uuid.New(),
		RealmID:            realmID,
		EquipmentTypeID:    typeID,
		Title:              "ТО после установки",
		PeriodMonths:       6,
		CategoryID:         uuid.New(),
		Priority:           "medium",
		AutoStartOnInstall: true,
		Enabled:            true,
		CreatedBy:          &authorID,
	}
}

// TestEquipmentPeriodicTaskService_StartForInstallation: установка заводит
// pending от даты установки + период с origin install; assign-старт после
// этого не перезаписывает цепочку (guard видит экземпляры, origin — первый
// наступивший триггер).
func TestEquipmentPeriodicTaskService_StartForInstallation(t *testing.T) {
	ctx := context.Background()
	authorID := uuid.New()
	realmID := uuid.New()
	typeID := uuid.New()
	equipmentID := uuid.New()
	installedAt := time.Now().UTC().AddDate(0, -2, 0)

	template := installTemplateFixture(realmID, typeID, authorID)
	template.AutoStartOnFirstAssign = true
	repo := &fakePeriodicRepo{
		unit:      &models.Equipment{ID: equipmentID, RealmID: realmID, Name: "SSD", TypeID: &typeID},
		templates: map[uuid.UUID]*models.EquipmentTypePeriodicTask{template.ID: template},
	}
	svc := NewEquipmentPeriodicTaskService(&EquipmentPeriodicTaskDeps{
		Repo:      repo,
		TxManager: &mocks.MockTransactionManager{},
	})

	require.NoError(t, svc.StartPeriodicTasksForInstallation(ctx, equipmentID, realmID, installedAt))
	require.Len(t, repo.createdInstances, 1)
	assert.Equal(t, models.PeriodicStartInstall, repo.createdInstances[0].StartSource)
	assert.True(t, repo.createdInstances[0].ScheduledAt.Equal(installedAt.AddDate(0, 6, 0)))

	// Выдача после установки цепочку не перезаводит и origin не меняет.
	require.NoError(t, svc.StartPeriodicTasksForAssignment(ctx, equipmentID, realmID, time.Now().UTC()))
	assert.Len(t, repo.createdInstances, 1, "assign-старт обязан упереться в guard по install-цепочке")
}

// TestEquipmentPeriodicTaskService_StartForInstallation_Conflict: конкурентный
// старт при живом pending не плодит второй (fake имитирует конфликт
// частичного уникального индекса) и не возвращает ошибку.
func TestEquipmentPeriodicTaskService_StartForInstallation_Conflict(t *testing.T) {
	ctx := context.Background()
	authorID := uuid.New()
	realmID := uuid.New()
	typeID := uuid.New()
	equipmentID := uuid.New()

	template := installTemplateFixture(realmID, typeID, authorID)
	repo := &fakePeriodicRepo{
		unit:           &models.Equipment{ID: equipmentID, RealmID: realmID, Name: "SSD", TypeID: &typeID},
		templates:      map[uuid.UUID]*models.EquipmentTypePeriodicTask{template.ID: template},
		createConflict: true,
	}
	svc := NewEquipmentPeriodicTaskService(&EquipmentPeriodicTaskDeps{
		Repo:      repo,
		TxManager: &mocks.MockTransactionManager{},
	})

	require.NoError(t, svc.StartPeriodicTasksForInstallation(ctx, equipmentID, realmID, time.Now().UTC()))
	assert.Empty(t, repo.createdInstances)
}

// TestEquipmentPeriodicTaskService_CancelOnRemoval: отмена при снятии — только
// если единица больше не установлена (force — перенос между хостами).
func TestEquipmentPeriodicTaskService_CancelOnRemoval(t *testing.T) {
	ctx := context.Background()
	realmID := uuid.New()
	equipmentID := uuid.New()

	svc := func(repo *fakePeriodicRepo) *EquipmentPeriodicTaskService {
		return NewEquipmentPeriodicTaskService(&EquipmentPeriodicTaskDeps{
			Repo:      repo,
			TxManager: &mocks.MockTransactionManager{},
		})
	}

	repo := &fakePeriodicRepo{installed: false}
	require.NoError(t, svc(repo).CancelPeriodicTasksOnRemoval(ctx, equipmentID, realmID, false))
	assert.Equal(t, []models.PeriodicCancelReason{models.PeriodicCancelRemoval}, repo.cancelledReasons)

	repo = &fakePeriodicRepo{installed: true}
	require.NoError(t, svc(repo).CancelPeriodicTasksOnRemoval(ctx, equipmentID, realmID, false))
	assert.Empty(t, repo.cancelledReasons, "всё ещё установлена — отменять нельзя")

	repo = &fakePeriodicRepo{installed: true}
	require.NoError(t, svc(repo).CancelPeriodicTasksOnRemoval(ctx, equipmentID, realmID, true))
	assert.Equal(t, []models.PeriodicCancelReason{models.PeriodicCancelRemoval}, repo.cancelledReasons,
		"перенос между хостами отменяет принудительно")
}

// TestEquipmentPeriodicTaskService_Reconcile: reconcile доводит установленные
// единицы без цепочки и не воскрешает остальные случаи.
func TestEquipmentPeriodicTaskService_Reconcile(t *testing.T) {
	ctx := context.Background()
	authorID := uuid.New()
	realmID := uuid.New()
	typeID := uuid.New()
	equipmentID := uuid.New()
	recordedAt := time.Now().UTC().AddDate(0, -3, 0)
	moment := &models.EquipmentInstallationMoment{At: recordedAt, RecordedAt: recordedAt}

	makeSvc := func(mutate func(repo *fakePeriodicRepo)) (*EquipmentPeriodicTaskService, *fakePeriodicRepo) {
		template := installTemplateFixture(realmID, typeID, authorID)
		repo := &fakePeriodicRepo{
			unit:               &models.Equipment{ID: equipmentID, RealmID: realmID, Name: "SSD", TypeID: &typeID},
			templates:          map[uuid.UUID]*models.EquipmentTypePeriodicTask{template.ID: template},
			installed:          true,
			installationMoment: moment,
		}
		if mutate != nil {
			mutate(repo)
		}
		return NewEquipmentPeriodicTaskService(&EquipmentPeriodicTaskDeps{
			Repo:      repo,
			TxManager: &mocks.MockTransactionManager{},
		}), repo
	}

	t.Run("доводит потерянный старт", func(t *testing.T) {
		svc, repo := makeSvc(nil)
		require.NoError(t, svc.ReconcileInstalledPeriodicStarts(ctx))
		require.Len(t, repo.createdInstances, 1)
		assert.Equal(t, models.PeriodicStartInstall, repo.createdInstances[0].StartSource)
		assert.True(t, repo.createdInstances[0].ScheduledAt.Equal(recordedAt.AddDate(0, 6, 0)))
	})

	t.Run("не трогает единицу с живой историей", func(t *testing.T) {
		svc, repo := makeSvc(func(r *fakePeriodicRepo) { r.hasInstances = true })
		require.NoError(t, svc.ReconcileInstalledPeriodicStarts(ctx))
		assert.Empty(t, repo.createdInstances)
	})

	t.Run("не трогает неустановленную", func(t *testing.T) {
		svc, repo := makeSvc(func(r *fakePeriodicRepo) { r.installed = false })
		require.NoError(t, svc.ReconcileInstalledPeriodicStarts(ctx))
		assert.Empty(t, repo.createdInstances)
	})

	t.Run("не угадывает дату без момента", func(t *testing.T) {
		svc, repo := makeSvc(func(r *fakePeriodicRepo) { r.installationMoment = nil })
		require.NoError(t, svc.ReconcileInstalledPeriodicStarts(ctx))
		assert.Empty(t, repo.createdInstances)
	})

	t.Run("не воскрешает ручную отмену", func(t *testing.T) {
		// Ручной отмены pending в продукте пока нет (cancelled никто не пишет) —
		// строки здесь напрямую заданы фейком. Тест нельзя удалять как мёртвый:
		// он фиксирует семантику HasManualCancelAfter для reconcile.
		svc, repo := makeSvc(func(r *fakePeriodicRepo) { r.manualCancelAfter = true })
		require.NoError(t, svc.ReconcileInstalledPeriodicStarts(ctx))
		assert.Empty(t, repo.createdInstances)
	})

	t.Run("повторный ввод той же датой: reconcile доводит без дублирования", func(t *testing.T) {
		// Сценарий «снятие → ввод той же датой»: размещение создано заново,
		// единица установлена, экземпляров нет — reconcile заводит pending
		// от той же даты; повторный прогон дубль не плодит (кандидат-фильтр
		// после создания пуст).
		svc, repo := makeSvc(nil)
		require.NoError(t, svc.ReconcileInstalledPeriodicStarts(ctx))
		require.Len(t, repo.createdInstances, 1)
		assert.True(t, repo.createdInstances[0].ScheduledAt.Equal(recordedAt.AddDate(0, 6, 0)))
		repo.hasInstances = true
		require.NoError(t, svc.ReconcileInstalledPeriodicStarts(ctx))
		assert.Len(t, repo.createdInstances, 1, "второй проход pending не дублирует")
	})

	t.Run("не заводит задачи списанной единице", func(t *testing.T) {
		svc, repo := makeSvc(func(r *fakePeriodicRepo) {
			r.unit.Status = models.EquipmentStatusWrittenOff
		})
		require.NoError(t, svc.ReconcileInstalledPeriodicStarts(ctx))
		assert.Empty(t, repo.createdInstances)
	})

	t.Run("пропускает выключенные шаблоны и шаблоны без флага", func(t *testing.T) {
		svc, repo := makeSvc(nil)
		for _, tmpl := range repo.templates {
			tmpl.Enabled = false
		}
		require.NoError(t, svc.ReconcileInstalledPeriodicStarts(ctx))
		assert.Empty(t, repo.createdInstances)
	})
}

// TestEquipmentPeriodicTaskService_OnTicketCompleted_InstallGuard: completion-
// преемник install-цепочки не воскресает после снятия установки, а при
// установленной единице наследует origin install.
func TestEquipmentPeriodicTaskService_OnTicketCompleted_InstallGuard(t *testing.T) {
	ctx := context.Background()
	authorID := uuid.New()
	realmID := uuid.New()
	typeID := uuid.New()
	equipmentID := uuid.New()
	ticketID := uuid.New()

	template := installTemplateFixture(realmID, typeID, authorID)
	template.BaseMode = models.PeriodicBaseCompletion
	instance := &models.EquipmentPeriodicTaskInstance{
		ID:          uuid.New(),
		RealmID:     realmID,
		TemplateID:  template.ID,
		EquipmentID: equipmentID,
		TicketID:    &ticketID,
		Status:      models.TaskInstanceCreated,
		StartSource: models.PeriodicStartInstall,
	}
	makeSvc := func(installed bool) (*EquipmentPeriodicTaskService, *fakePeriodicRepo) {
		repo := &fakePeriodicRepo{
			templates:        map[uuid.UUID]*models.EquipmentTypePeriodicTask{template.ID: template},
			instanceByTicket: instance,
			nextSetClaimed:   true,
			installed:        installed,
		}
		return NewEquipmentPeriodicTaskService(&EquipmentPeriodicTaskDeps{
			Repo:      repo,
			TxManager: &mocks.MockTransactionManager{},
		}), repo
	}

	svc, repo := makeSvc(false)
	require.NoError(t, svc.OnTicketCompleted(ctx, ticketID, time.Now().UTC()))
	assert.False(t, repo.nextSetCalled, "снятая единица: преемник планироваться не должен")

	svc, repo = makeSvc(true)
	require.NoError(t, svc.OnTicketCompleted(ctx, ticketID, time.Now().UTC()))
	require.Len(t, repo.createdInstances, 1)
	assert.Equal(t, models.PeriodicStartInstall, repo.createdInstances[0].StartSource,
		"преемник наследует origin install")
}

// TestEquipmentPeriodicTaskService_CreateTemplate_InstallSeeding: создание
// шаблона с install-флагом массово досоздаёт pending уже установленным
// единицам типа от дат их установки (как досев от выдачи).
func TestEquipmentPeriodicTaskService_CreateTemplate_InstallSeeding(t *testing.T) {
	ctx := context.Background()
	authorID := uuid.New()
	realmID := uuid.New()
	typeID := uuid.New()
	momentAt := time.Now().UTC().AddDate(0, -1, 0)

	units := []*models.Equipment{
		{ID: uuid.New(), RealmID: realmID, Name: "SSD 1", TypeID: &typeID},
		{ID: uuid.New(), RealmID: realmID, Name: "SSD 2", TypeID: &typeID},
		{ID: uuid.New(), RealmID: realmID, Name: "SSD 3", TypeID: &typeID},
	}
	repo := &fakePeriodicRepo{
		units:              units,
		installed:          true,
		installationMoment: &models.EquipmentInstallationMoment{At: momentAt, RecordedAt: momentAt},
	}
	svc := NewEquipmentPeriodicTaskService(&EquipmentPeriodicTaskDeps{
		Repo:      repo,
		TxManager: &mocks.MockTransactionManager{},
	})

	_, err := svc.CreatePeriodicTaskTemplate(ctx, &models.EquipmentTypePeriodicTaskDTO{
		RealmID:            realmID,
		EquipmentTypeID:    typeID,
		Title:              "ТО после установки",
		CategoryID:         uuid.New(),
		PeriodMonths:       6,
		AutoStartOnInstall: true,
		CreatedBy:          &authorID,
	})
	require.NoError(t, err)
	require.Len(t, repo.createdInstances, len(units), "все уже установленные единицы получают первый запуск")
	for _, inst := range repo.createdInstances {
		assert.Equal(t, models.PeriodicStartInstall, inst.StartSource)
		assert.True(t, inst.ScheduledAt.Equal(momentAt.AddDate(0, 6, 0)))
	}
}

// TestEquipmentPeriodicTaskService_Reconcile_CancelsStaleInstallPending:
// симметричный проход — install-pending снятой единицы (хук отмены потерян)
// отменяется с причиной removal; установленная по любой ветке единица и
// дубли pending одной единицы отмену не плодят.
func TestEquipmentPeriodicTaskService_Reconcile_CancelsStaleInstallPending(t *testing.T) {
	ctx := context.Background()
	authorID := uuid.New()
	realmID := uuid.New()
	typeID := uuid.New()
	equipmentID := uuid.New()
	template := installTemplateFixture(realmID, typeID, authorID)

	pendingInst := func() *models.EquipmentPeriodicTaskInstance {
		return &models.EquipmentPeriodicTaskInstance{
			ID: uuid.New(), RealmID: realmID, TemplateID: template.ID, EquipmentID: equipmentID,
			Status: models.TaskInstancePending, StartSource: models.PeriodicStartInstall,
		}
	}
	makeSvc := func(installed bool, pending []*models.EquipmentPeriodicTaskInstance) (*EquipmentPeriodicTaskService, *fakePeriodicRepo) {
		repo := &fakePeriodicRepo{
			unit:           &models.Equipment{ID: equipmentID, RealmID: realmID, TypeID: &typeID},
			templates:      map[uuid.UUID]*models.EquipmentTypePeriodicTask{template.ID: template},
			installed:      installed,
			pendingInstall: pending,
		}
		return NewEquipmentPeriodicTaskService(&EquipmentPeriodicTaskDeps{
			Repo:      repo,
			TxManager: &mocks.MockTransactionManager{},
		}), repo
	}

	t.Run("снятая единица: pending отменён", func(t *testing.T) {
		svc, repo := makeSvc(false, []*models.EquipmentPeriodicTaskInstance{pendingInst()})
		require.NoError(t, svc.ReconcileInstalledPeriodicStarts(ctx))
		assert.Equal(t, []models.PeriodicCancelReason{models.PeriodicCancelRemoval}, repo.cancelledReasons)
	})

	t.Run("дубли pending одной единицы — одна отмена", func(t *testing.T) {
		svc, repo := makeSvc(false, []*models.EquipmentPeriodicTaskInstance{pendingInst(), pendingInst()})
		require.NoError(t, svc.ReconcileInstalledPeriodicStarts(ctx))
		assert.Len(t, repo.cancelledReasons, 1)
	})

	t.Run("установленная по другой оси единица не отменяется", func(t *testing.T) {
		svc, repo := makeSvc(true, []*models.EquipmentPeriodicTaskInstance{pendingInst()})
		require.NoError(t, svc.ReconcileInstalledPeriodicStarts(ctx))
		assert.Empty(t, repo.cancelledReasons)
	})
}

// TestEquipmentPeriodicTaskService_ProcessPendingTask_DueDaysWinsOverAhead:
// срок из аванса (плановая дата) не перекрывается DueDays; без аванса срок —
// DueDays дней от создания заявки.
func TestEquipmentPeriodicTaskService_ProcessPendingTask_AheadWinsOverDueDays(t *testing.T) {
	ctx := context.Background()
	authorID := uuid.New()
	realmID := uuid.New()
	templateID := uuid.New()
	categoryID := uuid.New()
	equipmentID := uuid.New()

	template := &models.EquipmentTypePeriodicTask{
		ID:              templateID,
		RealmID:         realmID,
		EquipmentTypeID: uuid.New(),
		Title:           "Проверка оборудования",
		PeriodMonths:    1,
		CategoryID:      categoryID,
		Priority:        "medium",
		CreateAheadDays: 3,
		DueDays:         5,
		Enabled:         true,
		CreatedBy:       &authorID,
	}
	scheduledAt := time.Now().UTC().AddDate(0, 0, 2)
	repo := &fakePeriodicRepo{
		unit:      &models.Equipment{ID: equipmentID, RealmID: realmID, Name: "Ноутбук", InventoryNumber: mocks.StrPtr("000001")},
		templates: map[uuid.UUID]*models.EquipmentTypePeriodicTask{templateID: template},
		pending: []*models.EquipmentPeriodicTaskInstance{{
			ID: uuid.New(), RealmID: realmID, TemplateID: templateID, EquipmentID: equipmentID,
			Status: models.TaskInstancePending, ScheduledAt: scheduledAt, CreatedBy: &authorID,
		}},
		claimResult: true,
	}
	creator := &fakeTicketCreator{}
	cats := &mocks.FakeCategoriesSvc{}
	cats.GetByIDFn = func(_ context.Context, req *models.GetCategoryByIdDTO) (*models.Category, error) {
		return &models.Category{ID: req.ID, GroupID: uuid.New()}, nil
	}
	svc := NewEquipmentPeriodicTaskService(&EquipmentPeriodicTaskDeps{
		Repo:       repo,
		TxManager:  &mocks.MockTransactionManager{},
		Tickets:    creator,
		Categories: cats,
	})

	require.NoError(t, svc.ProcessPendingTasks(ctx))
	require.Len(t, creator.created, 1)
	require.NotNil(t, creator.created[0].DueDate)
	assert.True(t, creator.created[0].DueDate.Equal(scheduledAt),
		"при авансе срок — плановая дата, DueDays его не перекрывает")

	// С тумблером суммирования: срок = плановая дата + DueDays
	// (окно от создания = аванс + срок).
	template.SumAheadAndDue = true
	repo.pending = []*models.EquipmentPeriodicTaskInstance{{
		ID: uuid.New(), RealmID: realmID, TemplateID: templateID, EquipmentID: equipmentID,
		Status: models.TaskInstancePending, ScheduledAt: scheduledAt, CreatedBy: &authorID,
	}}
	require.NoError(t, svc.ProcessPendingTasks(ctx))
	require.Len(t, creator.created, 2)
	require.NotNil(t, creator.created[1].DueDate)
	assert.True(t, creator.created[1].DueDate.Equal(scheduledAt.AddDate(0, 0, 5)),
		"с тумблером срок = плановая дата + DueDays")

	// Без аванса DueDays применяется от создания заявки.
	template.CreateAheadDays = 0
	repo.pending = []*models.EquipmentPeriodicTaskInstance{{
		ID: uuid.New(), RealmID: realmID, TemplateID: templateID, EquipmentID: equipmentID,
		Status: models.TaskInstancePending, ScheduledAt: time.Now().UTC().AddDate(0, 0, 10), CreatedBy: &authorID,
	}}
	require.NoError(t, svc.ProcessPendingTasks(ctx))
	require.Len(t, creator.created, 3)
	require.NotNil(t, creator.created[2].DueDate)
	assert.WithinDuration(t, time.Now().UTC().AddDate(0, 0, 5), *creator.created[2].DueDate, time.Minute,
		"без аванса срок — от создания + DueDays")

	// Отрицательный DueDays в шаблоне отклоняется.
	_, err := svc.CreatePeriodicTaskTemplate(ctx, &models.EquipmentTypePeriodicTaskDTO{
		RealmID: realmID, EquipmentTypeID: uuid.New(), Title: "Проверка",
		CategoryID: categoryID, PeriodMonths: 1, DueDays: -1, CreatedBy: &authorID,
	})
	assert.ErrorIs(t, err, models.ErrNotValid)
}
