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

// fakeOperationTaskRepo хранит правила в памяти. Встроенный repository.Equipment
// заглушает остальные методы интерфейса — тесты трогают только правила и чтение
// единицы после операции.
type fakeOperationTaskRepo struct {
	repository.Equipment
	tasks   []*models.EquipmentOperationTask
	err     error
	unit    *models.Equipment
	deleted *models.DelEquipmentOperationTaskDTO
	due     []*models.EquipmentDueReturn
	sent    map[string]bool
}

func (f *fakeOperationTaskRepo) GetOperationTasks(_ context.Context, _ uuid.UUID, operation *models.EquipmentOperation) ([]*models.EquipmentOperationTask, error) {
	if f.err != nil {
		return nil, f.err
	}
	if operation == nil {
		return append([]*models.EquipmentOperationTask{}, f.tasks...), nil
	}
	tasks := []*models.EquipmentOperationTask{}
	for _, task := range f.tasks {
		if task.Operation == *operation {
			tasks = append(tasks, task)
		}
	}
	return tasks, nil
}

func (f *fakeOperationTaskRepo) GetByID(_ context.Context, _ *models.GetEquipmentByIdDTO) (*models.Equipment, error) {
	return f.unit, nil
}

func (f *fakeOperationTaskRepo) CreateOperationTask(_ context.Context, _ repository.Tx, dto *models.EquipmentOperationTaskDTO) (*models.EquipmentOperationTask, error) {
	id := uuid.New()
	return &models.EquipmentOperationTask{ID: id, RealmID: dto.RealmID, Name: dto.Name, Operation: dto.Operation,
		Action: dto.Action, CategoryID: dto.CategoryID, Priority: dto.Priority, DueDays: dto.DueDays, Enabled: dto.Enabled}, nil
}

func (f *fakeOperationTaskRepo) UpdateOperationTask(_ context.Context, _ repository.Tx, _ *models.EquipmentOperationTaskDTO) error {
	return nil
}

func (f *fakeOperationTaskRepo) DeleteOperationTask(_ context.Context, dto *models.DelEquipmentOperationTaskDTO) error {
	f.deleted = dto
	return nil
}

func (f *fakeOperationTaskRepo) GetReturnDueExpiring(_ context.Context, _ time.Time) ([]*models.EquipmentDueReturn, error) {
	return f.due, nil
}

func (f *fakeOperationTaskRepo) CanSendEquipmentReminder(_ context.Context, _ uuid.UUID, event string, _ time.Duration) (bool, error) {
	if f.sent == nil {
		f.sent = map[string]bool{}
	}
	if f.sent[event] {
		return false, nil
	}
	f.sent[event] = true
	return true, nil
}

func operationTaskFixture(op models.EquipmentOperation, enabled bool) *models.EquipmentOperationTask {
	return &models.EquipmentOperationTask{
		ID: uuid.New(), RealmID: uuid.New(), Name: "Передача в ERP", Operation: op,
		Action: models.EquipmentActionCreateTicket, Title: "Своя задача", Description: "Своё описание",
		CategoryID: uuid.New(), Priority: string(models.PriorityHigh), Enabled: enabled,
	}
}

// TestOperationTask_RunForOperation_UsesRulesAndEquipmentSite: правила в БД
// полностью заменяют конфиг; площадка заявки берётся у единицы, а не из правила
// или заказчика.
func TestOperationTask_RunForOperation_UsesRulesAndEquipmentSite(t *testing.T) {
	ctx := context.Background()
	realmID, equipmentID := uuid.New(), uuid.New()
	equipmentSite := uuid.New()
	actor := &models.Actor{ID: uuid.New()}
	task := operationTaskFixture(models.EquipmentOperationAssign, true)
	task.RealmID = realmID

	repo := &fakeOperationTaskRepo{
		tasks: []*models.EquipmentOperationTask{task, operationTaskFixture(models.EquipmentOperationAssign, false)},
		unit:  &models.Equipment{ID: equipmentID, RealmID: realmID, Name: "Ноутбук", SiteID: &equipmentSite},
	}
	creator := &fakeTicketCreator{}
	svc := NewEquipmentOperationTaskService(repo, &mocks.MockTransactionManager{}, creator)

	handled := svc.RunForOperation(ctx, models.EquipmentOperationAssign, equipmentID, realmID, actor)
	assert.True(t, handled)
	require.Len(t, creator.created, 1)

	ticket := creator.created[0]
	assert.Equal(t, "Своя задача", ticket.Title)
	assert.Equal(t, "Своё описание", ticket.Description)
	assert.Equal(t, equipmentSite, ticket.SiteID)
	assert.Equal(t, task.CategoryID, ticket.CategoryID)
	// Группа в правиле не хранится — её выводит TicketService.Create из категории.
	assert.Nil(t, ticket.GroupID)
	assert.Equal(t, models.PriorityHigh, ticket.Priority)
	assert.Equal(t, actor.ID, ticket.CreatorID)
	require.NotNil(t, ticket.OwnerID)
	assert.Equal(t, actor.ID, *ticket.OwnerID)
	require.NotNil(t, ticket.AssigneeID)
	assert.Equal(t, actor.ID, *ticket.AssigneeID)
	require.NotNil(t, ticket.EquipmentID)
	assert.Equal(t, equipmentID, *ticket.EquipmentID)
}

// TestOperationTask_RunForOperation_NoRulesFallsBack: без правил реалм живёт по
// старому конфигу — EquipmentService сам вызовет createERPTicket.
func TestOperationTask_RunForOperation_NoRulesFallsBack(t *testing.T) {
	ctx := context.Background()
	realmID, equipmentID := uuid.New(), uuid.New()
	repo := &fakeOperationTaskRepo{}
	svc := NewEquipmentOperationTaskService(repo, &mocks.MockTransactionManager{}, nil)

	assert.False(t, svc.RunForOperation(ctx, models.EquipmentOperationAssign, equipmentID, realmID, &models.Actor{ID: uuid.New()}))
}

// TestOperationTask_RunForOperation_DisabledRulesWin: выключенные правила — это
// осознанный отказ от задач, а не повод вернуться к конфигу.
func TestOperationTask_RunForOperation_DisabledRulesWin(t *testing.T) {
	ctx := context.Background()
	realmID, equipmentID := uuid.New(), uuid.New()
	repo := &fakeOperationTaskRepo{tasks: []*models.EquipmentOperationTask{operationTaskFixture(models.EquipmentOperationAssign, false)}}
	creator := &fakeTicketCreator{}
	svc := NewEquipmentOperationTaskService(repo, &mocks.MockTransactionManager{}, creator)

	assert.True(t, svc.RunForOperation(ctx, models.EquipmentOperationAssign, equipmentID, realmID, &models.Actor{ID: uuid.New()}))
	assert.Empty(t, creator.created)
}

// TestOperationTask_ProcessReturnDueExpiring: правило срабатывает только внутри
// своего окна days_before, берёт площадку и автора из выдачи и не дублирует
// заявку при повторном прогоне cron по той же выдаче.
func TestOperationTask_ProcessReturnDueExpiring(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	realmID, equipmentID, siteID := uuid.New(), uuid.New(), uuid.New()
	actorID, assignmentID := uuid.New(), uuid.New()

	rule := operationTaskFixture(models.EquipmentOperationReturnDueExpiring, true)
	rule.RealmID = realmID
	rule.DaysBefore = 7
	// Пустые заголовок/описание — проверяем стандартный текст правила.
	rule.Title = ""
	rule.Description = ""

	item := &models.EquipmentDueReturn{
		AssignmentID: assignmentID,
		EquipmentID:  equipmentID,
		RealmID:      realmID,
		IssuedBy:     actorID,
		HolderName:   "Иванов Иван",
		SiteID:       &siteID,
		SiteName:     "Офис",
		Name:         "Ноутбук",
		ReturnDueAt:  now.AddDate(0, 0, 5),
	}

	repo := &fakeOperationTaskRepo{tasks: []*models.EquipmentOperationTask{rule}, due: []*models.EquipmentDueReturn{item}}
	creator := &fakeTicketCreator{}
	svc := NewEquipmentOperationTaskService(repo, &mocks.MockTransactionManager{}, creator)

	require.NoError(t, svc.ProcessReturnDueExpiring(ctx, now, 30*24*time.Hour))
	require.Len(t, creator.created, 1)

	ticket := creator.created[0]
	assert.Contains(t, ticket.Title, "Ноутбук")
	assert.Equal(t, siteID, ticket.SiteID)
	assert.Equal(t, rule.CategoryID, ticket.CategoryID)
	assert.Nil(t, ticket.GroupID)
	assert.Equal(t, actorID, ticket.CreatorID)
	require.NotNil(t, ticket.EquipmentID)
	assert.Equal(t, equipmentID, *ticket.EquipmentID)

	// Повторный прогон по той же выдаче не создаёт вторую заявку.
	require.NoError(t, svc.ProcessReturnDueExpiring(ctx, now, 30*24*time.Hour))
	assert.Len(t, creator.created, 1)

	// Срок возврата дальше окна правила — заявка не создаётся.
	rule.DaysBefore = 3
	item.AssignmentID = uuid.New()
	item.ReturnDueAt = now.AddDate(0, 0, 5)
	require.NoError(t, svc.ProcessReturnDueExpiring(ctx, now, 30*24*time.Hour))
	assert.Len(t, creator.created, 1)
}

// TestEquipmentOperation_ReturnDueExpiringIsValid: новый вариант проходит
// валидацию enum, чтобы не отсекаться на границе DTO.
func TestEquipmentOperation_ReturnDueExpiringIsValid(t *testing.T) {
	assert.True(t, models.EquipmentOperationReturnDueExpiring.IsValid())
}

func TestEquipmentService_SkipOperationTasks(t *testing.T) {
	ctx := context.Background()
	siteID, userID := uuid.New(), uuid.New()
	actor := &models.Actor{ID: uuid.New()}
	creator := &fakeTicketCreator{}
	svc := NewEquipmentService(&EquipmentDeps{
		Repo:      &fakeAssignRepo{unit: &models.Equipment{Name: "Ноутбук", SiteID: &siteID}},
		TxManager: &mocks.MockTransactionManager{},
		Conf:      testEquipmentConf(t),
		ERPConfig: erpTestConfig(),
		Tickets:   creator,
	})

	err := svc.Assign(ctx, &models.AssignEquipmentDTO{
		ID: uuid.New(), RealmID: uuid.New(), UserID: &userID, SiteID: &siteID,
		SkipAct: true, SkipOperationTasks: true, Actor: actor,
	})
	require.NoError(t, err)
	assert.Empty(t, creator.created)
}

// TestOperationTask_CRUDValidate: обязательные поля правил проверяются на
// границе сервиса, а не только CHECK'ом в базе.
func TestOperationTask_CRUDValidate(t *testing.T) {
	ctx := context.Background()
	realmID := uuid.New()
	svc := NewEquipmentOperationTaskService(&fakeOperationTaskRepo{}, &mocks.MockTransactionManager{}, nil)

	base := func() *models.EquipmentOperationTaskDTO {
		return &models.EquipmentOperationTaskDTO{
			RealmID: realmID, Name: "Передача", Operation: models.EquipmentOperationAssign,
			CategoryID: uuid.New(),
		}
	}

	_, err := svc.CreateOperationTask(ctx, &models.EquipmentOperationTaskDTO{RealmID: realmID})
	assert.ErrorIs(t, err, models.ErrNotValid)

	created, err := svc.CreateOperationTask(ctx, base())
	require.NoError(t, err)
	assert.Equal(t, models.EquipmentActionCreateTicket, created.Action)
	assert.NotEqual(t, uuid.Nil, created.ID)

	err = svc.UpdateOperationTask(ctx, base())
	assert.ErrorIs(t, err, models.ErrNotValid)

	id := uuid.New()
	dto := base()
	dto.ID = &id
	err = svc.UpdateOperationTask(ctx, dto)
	require.NoError(t, err)

	err = svc.DeleteOperationTask(ctx, &models.DelEquipmentOperationTaskDTO{ID: id, RealmID: realmID})
	require.NoError(t, err)
}

// TestOperationTask_DueDays: срок из правила проставляется от создания заявки;
// при отказе в праве на срок заявка создаётся без него, а не теряется.
func TestOperationTask_DueDays(t *testing.T) {
	ctx := context.Background()
	realmID, equipmentID := uuid.New(), uuid.New()
	actor := &models.Actor{ID: uuid.New()}
	task := operationTaskFixture(models.EquipmentOperationAssign, true)
	task.RealmID = realmID
	task.DueDays = 4

	makeSvc := func(creator *fakeTicketCreator) (*EquipmentOperationTaskService, *fakeOperationTaskRepo) {
		repo := &fakeOperationTaskRepo{
			tasks: []*models.EquipmentOperationTask{task},
			unit:  &models.Equipment{ID: equipmentID, RealmID: realmID, Name: "Ноутбук"},
		}
		return NewEquipmentOperationTaskService(repo, &mocks.MockTransactionManager{}, creator), repo
	}

	creator := &fakeTicketCreator{}
	svc, _ := makeSvc(creator)
	require.True(t, svc.RunForOperation(ctx, models.EquipmentOperationAssign, equipmentID, realmID, actor))
	require.Len(t, creator.created, 1)
	require.NotNil(t, creator.created[0].DueDate)
	assert.WithinDuration(t, time.Now().UTC().AddDate(0, 0, 4), *creator.created[0].DueDate, time.Minute)

	creator = &fakeTicketCreator{denyDue: true}
	svc, _ = makeSvc(creator)
	require.True(t, svc.RunForOperation(ctx, models.EquipmentOperationAssign, equipmentID, realmID, actor))
	require.Len(t, creator.created, 1, "отказ по сроку не должен терять заявку")
	assert.Nil(t, creator.created[0].DueDate)

	// CRUD: DueDays сохраняется, отрицательный отклоняется.
	svc, repo := makeSvc(&fakeTicketCreator{})
	createdTask, err := svc.CreateOperationTask(ctx, &models.EquipmentOperationTaskDTO{
		RealmID: realmID, Name: "Правило", Operation: models.EquipmentOperationAssign,
		CategoryID: uuid.New(), Priority: "high", DueDays: 3, Enabled: true,
	})
	require.NoError(t, err)
	assert.Equal(t, 3, createdTask.DueDays)
	_ = repo
	_, err = svc.CreateOperationTask(ctx, &models.EquipmentOperationTaskDTO{
		RealmID: realmID, Name: "Правило", Operation: models.EquipmentOperationAssign,
		CategoryID: uuid.New(), DueDays: -1, Enabled: true,
	})
	assert.ErrorIs(t, err, models.ErrNotValid)

	// Невалидный приоритет в DTO — отказ, а не молчаливая замена на medium.
	_, err = svc.CreateOperationTask(ctx, &models.EquipmentOperationTaskDTO{
		RealmID: realmID, Name: "Правило", Operation: models.EquipmentOperationAssign,
		CategoryID: uuid.New(), Priority: "bogus", Enabled: true,
	})
	assert.ErrorIs(t, err, models.ErrNotValid)
}

// TestOperationTask_EmptyPriorityUsesCategoryDefault: пустой приоритет правила
// уходит в заявку пустым — TicketService подставит дефолт категории, а не
// жёсткий medium.
func TestOperationTask_EmptyPriorityUsesCategoryDefault(t *testing.T) {
	ctx := context.Background()
	realmID, equipmentID := uuid.New(), uuid.New()
	actor := &models.Actor{ID: uuid.New()}
	task := operationTaskFixture(models.EquipmentOperationAssign, true)
	task.RealmID = realmID
	task.Priority = ""

	repo := &fakeOperationTaskRepo{
		tasks: []*models.EquipmentOperationTask{task},
		unit:  &models.Equipment{ID: equipmentID, RealmID: realmID, Name: "Ноутбук"},
	}
	creator := &fakeTicketCreator{}
	svc := NewEquipmentOperationTaskService(repo, &mocks.MockTransactionManager{}, creator)

	require.True(t, svc.RunForOperation(ctx, models.EquipmentOperationAssign, equipmentID, realmID, actor))
	require.Len(t, creator.created, 1)
	assert.Equal(t, models.Priority(""), creator.created[0].Priority)
}
