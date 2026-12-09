package audit

import (
	"context"
	"errors"
	"runtime"
	"testing"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/events"
	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/Alexander272/IssueTrack/backend/internal/services/mocks"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

var (
	errAuditRepo   = errors.New("audit repo error")
	errTxBegin     = errors.New("begin tx error")
	errTxCommit    = errors.New("commit tx error")
	auditTestRealm = uuid.New()
	auditTestUser  = uuid.New()
	auditTestEnt   = uuid.New()
)

func newAuditTestDTO() *models.AuditLogDTO {
	entity := "Заявка №1"
	entityID := auditTestEnt
	realmID := auditTestRealm
	return &models.AuditLogDTO{
		ChangedBy:     auditTestUser,
		ChangedByName: "Иванов Иван",
		Action:        "update",
		EntityType:    "ticket",
		Entity:        &entity,
		EntityID:      &entityID,
		RealmID:       &realmID,
		RealmName:     "Первый реалм",
		OldValues:     []byte(`{"status":"open"}`),
		NewValues:     []byte(`{"status":"closed"}`),
	}
}

type repoCreateCall struct {
	tx  repository.Tx
	dto *models.AuditLogDTO
}

// captureRepoCreate регистрирует ожидание repo.Create и складывает каждый
// вызов в канал (вызов идёт из горутины слушателя — канал даёт happens-before
// для последующих чтений в тесте, без этого -race ругается).
func captureRepoCreate(repo *mocks.MockAuditLogsRepo, retErr error, ch chan<- repoCreateCall) *mock.Call {
	call := repo.On("Create", mock.Anything, mock.Anything, mock.Anything)
	if ch != nil {
		call.Run(func(args mock.Arguments) {
			tx, _ := args.Get(1).(repository.Tx)
			dto, _ := args.Get(2).(*models.AuditLogDTO)
			ch <- repoCreateCall{tx: tx, dto: dto}
		})
	}
	return call.Return(retErr)
}

func receiveCreate(t *testing.T, ch <-chan repoCreateCall) repoCreateCall {
	t.Helper()
	select {
	case call := <-ch:
		return call
	case <-time.After(2 * time.Second):
		t.Fatal("таймаут ожидания вызова repo.Create из горутины слушателя")
		return repoCreateCall{}
	}
}

// waitGoroutinesAtMost ждёт, пока число горутин не вернётся к baseline:
// так проверяется именно выход горутины слушателя, а не только отсутствие
// новых записей. Поллинг — вручную по тикеру в главной горутине:
// require.Eventually запускает собственную горутину для условия, и счётчик
// внутри него никогда не опустится до baseline.
func waitGoroutinesAtMost(t *testing.T, baseline int) {
	t.Helper()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	deadline := time.NewTimer(2 * time.Second)
	defer deadline.Stop()
	for {
		if n := runtime.NumGoroutine(); n <= baseline {
			return
		}
		select {
		case <-deadline.C:
			t.Fatalf("горутина слушателя не завершилась: baseline=%d, сейчас=%d", baseline, runtime.NumGoroutine())
		case <-ticker.C:
		}
	}
}

func TestAuditLogService_Create_WithExternalTx_Success(t *testing.T) {
	repo := &mocks.MockAuditLogsRepo{}
	tm := &mocks.MockTransactionManager{}
	svc := NewAuditLogService(repo, tm)

	tx := &mocks.MockTx{}
	dto := newAuditTestDTO()
	repo.On("Create", mock.Anything, tx, dto).Return(nil)

	err := svc.Create(context.Background(), tx, dto)

	assert.NoError(t, err)
	assert.Equal(t, 0, tm.CallCount(), "при переданной транзакции менеджер не должен вызываться")
	assert.Equal(t, 0, tx.CommitCalls(), "audit сам транзакцию не завершает")
	assert.Equal(t, 0, tx.RollbackCalls(), "audit сам транзакцию не откатывает")
	repo.AssertExpectations(t)
}

func TestAuditLogService_Create_WithExternalTx_RepoError(t *testing.T) {
	repo := &mocks.MockAuditLogsRepo{}
	tm := &mocks.MockTransactionManager{}
	svc := NewAuditLogService(repo, tm)

	tx := &mocks.MockTx{}
	dto := newAuditTestDTO()
	repo.On("Create", mock.Anything, tx, dto).Return(errAuditRepo)

	err := svc.Create(context.Background(), tx, dto)

	require.Error(t, err)
	assert.ErrorIs(t, err, errAuditRepo)
	assert.Contains(t, err.Error(), "failed to create activity log")
	assert.Equal(t, 0, tm.CallCount())
	repo.AssertExpectations(t)
}

func TestAuditLogService_Create_NoTx_Success(t *testing.T) {
	repo := &mocks.MockAuditLogsRepo{}
	managerTx := &mocks.MockTx{}
	tm := &mocks.MockTransactionManager{Tx: managerTx}
	svc := NewAuditLogService(repo, tm)

	dto := newAuditTestDTO()
	repo.On("Create", mock.Anything, managerTx, dto).Return(nil)

	err := svc.Create(context.Background(), nil, dto)

	assert.NoError(t, err)
	assert.Equal(t, 1, tm.CallCount())
	repo.AssertExpectations(t)
}

func TestAuditLogService_Create_NoTx_RepoError(t *testing.T) {
	repo := &mocks.MockAuditLogsRepo{}
	tm := &mocks.MockTransactionManager{}
	svc := NewAuditLogService(repo, tm)

	dto := newAuditTestDTO()
	repo.On("Create", mock.Anything, mock.Anything, dto).Return(errAuditRepo)

	err := svc.Create(context.Background(), nil, dto)

	require.Error(t, err)
	assert.ErrorIs(t, err, errAuditRepo)
	assert.Contains(t, err.Error(), "failed to create activity log")
	assert.Equal(t, 1, tm.CallCount())
	repo.AssertExpectations(t)
}

func TestAuditLogService_Create_NoTx_BeginError_RepoNotCalled(t *testing.T) {
	repo := &mocks.MockAuditLogsRepo{}
	tm := &mocks.MockTransactionManager{BeginErr: errTxBegin}
	svc := NewAuditLogService(repo, tm)

	err := svc.Create(context.Background(), nil, newAuditTestDTO())

	require.Error(t, err)
	assert.ErrorIs(t, err, errTxBegin)
	assert.Equal(t, 1, tm.CallCount())
	repo.AssertNotCalled(t, "Create", mock.Anything, mock.Anything, mock.Anything)
}

func TestAuditLogService_Create_NoTx_CommitError_ReturnsError_RollbackNotModelled(t *testing.T) {
	// Имя фиксирует контракт: менеджер после успешного fn возвращает ошибку
	// завершения — аудит обязан вернуть именно её. Реальный Rollback здесь
	// не моделируется: он живёт внутри txmanager.Service, а audit.Create
	// Commit/Rollback сам не вызывает.
	repo := &mocks.MockAuditLogsRepo{}
	tm := &mocks.MockTransactionManager{CommitErr: errTxCommit}
	svc := NewAuditLogService(repo, tm)

	dto := newAuditTestDTO()
	repo.On("Create", mock.Anything, mock.Anything, dto).Return(nil)

	err := svc.Create(context.Background(), nil, dto)

	require.Error(t, err)
	assert.ErrorIs(t, err, errTxCommit)
	assert.Equal(t, 1, tm.CallCount())
	repo.AssertExpectations(t)
}

func TestAuditLogService_ExecuteCreate_Success(t *testing.T) {
	repo := &mocks.MockAuditLogsRepo{}
	svc := NewAuditLogService(repo, &mocks.MockTransactionManager{})

	tx := &mocks.MockTx{}
	dto := newAuditTestDTO()
	repo.On("Create", mock.Anything, tx, dto).Return(nil)

	err := svc.executeCreate(context.Background(), tx, dto)

	assert.NoError(t, err)
	repo.AssertExpectations(t)
}

func TestAuditLogService_ExecuteCreate_RepoError(t *testing.T) {
	repo := &mocks.MockAuditLogsRepo{}
	svc := NewAuditLogService(repo, &mocks.MockTransactionManager{})

	tx := &mocks.MockTx{}
	dto := newAuditTestDTO()
	repo.On("Create", mock.Anything, tx, dto).Return(errAuditRepo)

	err := svc.executeCreate(context.Background(), tx, dto)

	require.Error(t, err)
	assert.ErrorIs(t, err, errAuditRepo)
	assert.Contains(t, err.Error(), "failed to create activity log")
	repo.AssertExpectations(t)
}

func TestAuditLogService_Get_Success(t *testing.T) {
	repo := &mocks.MockAuditLogsRepo{}
	svc := NewAuditLogService(repo, &mocks.MockTransactionManager{})

	req := &models.GetAuditLogsDTO{RealmID: auditTestRealm}
	want := []*models.AuditLog{{ID: uuid.New()}, {ID: uuid.New()}}
	repo.On("Get", mock.Anything, req).Return(want, nil)

	got, err := svc.Get(context.Background(), req)

	assert.NoError(t, err)
	assert.Equal(t, want, got)
	repo.AssertExpectations(t)
}

func TestAuditLogService_Get_RepoError(t *testing.T) {
	repo := &mocks.MockAuditLogsRepo{}
	svc := NewAuditLogService(repo, &mocks.MockTransactionManager{})

	req := &models.GetAuditLogsDTO{RealmID: auditTestRealm}
	repo.On("Get", mock.Anything, req).Return(nil, errAuditRepo)

	got, err := svc.Get(context.Background(), req)

	require.Error(t, err)
	assert.ErrorIs(t, err, errAuditRepo)
	assert.Contains(t, err.Error(), "failed to get audit logs")
	assert.Nil(t, got)
	repo.AssertExpectations(t)
}

func TestAuditLogService_GetByRealm_Success(t *testing.T) {
	repo := &mocks.MockAuditLogsRepo{}
	svc := NewAuditLogService(repo, &mocks.MockTransactionManager{})

	req := &models.GetAuditLogsByRealmDTO{RealmID: auditTestRealm}
	want := []*models.AuditLog{{ID: uuid.New()}}
	repo.On("GetByRealm", mock.Anything, req).Return(want, nil)

	got, err := svc.GetByRealm(context.Background(), req)

	assert.NoError(t, err)
	assert.Equal(t, want, got)
	repo.AssertExpectations(t)
}

func TestAuditLogService_GetByRealm_RepoError(t *testing.T) {
	repo := &mocks.MockAuditLogsRepo{}
	svc := NewAuditLogService(repo, &mocks.MockTransactionManager{})

	req := &models.GetAuditLogsByRealmDTO{RealmID: auditTestRealm}
	repo.On("GetByRealm", mock.Anything, req).Return(nil, errAuditRepo)

	got, err := svc.GetByRealm(context.Background(), req)

	require.Error(t, err)
	assert.ErrorIs(t, err, errAuditRepo)
	assert.Contains(t, err.Error(), "failed to get audit logs")
	assert.Nil(t, got)
	repo.AssertExpectations(t)
}

func newAuditTestEvent() events.PolicyEvent {
	entity := "Заявка №1"
	entityID := auditTestEnt
	realmID := auditTestRealm
	return events.PolicyEvent{
		ChangedBy:     auditTestUser,
		ChangedByName: "Иванов Иван",
		Action:        "update",
		EntityType:    "ticket",
		Entity:        &entity,
		EntityID:      &entityID,
		RealmID:       &realmID,
		RealmName:     "Первый реалм",
		OldValues:     []byte(`{"status":"open"}`),
		NewValues:     []byte(`{"status":"closed"}`),
	}
}

func assertAuditDTOFromEvent(t *testing.T, dto *models.AuditLogDTO, event events.PolicyEvent) {
	t.Helper()
	require.NotNil(t, dto)
	assert.Equal(t, event.ChangedBy, dto.ChangedBy)
	assert.Equal(t, event.ChangedByName, dto.ChangedByName)
	assert.Equal(t, event.Action, dto.Action)
	assert.Equal(t, event.EntityType, dto.EntityType)
	require.NotNil(t, dto.Entity)
	assert.Equal(t, *event.Entity, *dto.Entity)
	require.NotNil(t, dto.EntityID)
	assert.Equal(t, *event.EntityID, *dto.EntityID)
	require.NotNil(t, dto.RealmID)
	assert.Equal(t, *event.RealmID, *dto.RealmID)
	assert.Equal(t, event.RealmName, dto.RealmName)
	assert.Equal(t, string(event.OldValues), string(dto.OldValues))
	assert.Equal(t, string(event.NewValues), string(dto.NewValues))
}

func TestAuditLogService_StartListening_EventWritesAuditLog(t *testing.T) {
	repo := &mocks.MockAuditLogsRepo{}
	tm := &mocks.MockTransactionManager{}
	svc := NewAuditLogService(repo, tm)
	bus := &events.PolicyEventManager{}

	created := make(chan repoCreateCall, 1)
	captureRepoCreate(repo, nil, created)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	baseline := runtime.NumGoroutine()
	svc.StartListening(ctx, bus)

	event := newAuditTestEvent()
	bus.Notify(event)

	call := receiveCreate(t, created)
	assertAuditDTOFromEvent(t, call.dto, event)
	assert.Nil(t, call.tx, "StartListening зовёт Create(ctx, nil, ..) — менеджер подставил nil-tx мока")
	assert.Equal(t, 1, tm.CallCount())

	cancel()
	waitGoroutinesAtMost(t, baseline)
	repo.AssertExpectations(t)
}

func TestAuditLogService_StartListening_RepoErrorContinues(t *testing.T) {
	// error_bot.Send при пустом ERR_URL возвращается до Post — сети нет;
	// Setenv страхует от ERR_URL в окружении.
	t.Setenv("ERR_URL", "")

	repo := &mocks.MockAuditLogsRepo{}
	tm := &mocks.MockTransactionManager{}
	svc := NewAuditLogService(repo, tm)
	bus := &events.PolicyEventManager{}

	created := make(chan repoCreateCall, 2)
	captureRepoCreate(repo, errAuditRepo, created).Once()
	captureRepoCreate(repo, nil, created)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	baseline := runtime.NumGoroutine()
	svc.StartListening(ctx, bus)

	first := newAuditTestEvent()
	bus.Notify(first)
	call := receiveCreate(t, created)
	assertAuditDTOFromEvent(t, call.dto, first)

	second := newAuditTestEvent()
	second.Action = "create"
	bus.Notify(second)
	call = receiveCreate(t, created)
	assertAuditDTOFromEvent(t, call.dto, second)
	assert.Equal(t, 2, tm.CallCount(), "ошибка записи не должна останавливать цикл слушателя")

	cancel()
	waitGoroutinesAtMost(t, baseline)
	repo.AssertExpectations(t)
}

func TestAuditLogService_StartListening_CtxCancelStops(t *testing.T) {
	repo := &mocks.MockAuditLogsRepo{}
	svc := NewAuditLogService(repo, &mocks.MockTransactionManager{})
	bus := &events.PolicyEventManager{}

	ctx, cancel := context.WithCancel(context.Background())
	baseline := runtime.NumGoroutine()
	svc.StartListening(ctx, bus)

	cancel()
	// Выход именно горутины (Unsubscribe в defer), а не только отсутствие
	// новых записей:
	waitGoroutinesAtMost(t, baseline)

	bus.Notify(newAuditTestEvent())
	assert.Never(t, func() bool {
		return len(repo.Calls) > 0
	}, 100*time.Millisecond, 10*time.Millisecond)
	repo.AssertNotCalled(t, "Create", mock.Anything, mock.Anything, mock.Anything)
}

func TestAuditLogService_StartListening_BusClosedStops(t *testing.T) {
	repo := &mocks.MockAuditLogsRepo{}
	svc := NewAuditLogService(repo, &mocks.MockTransactionManager{})
	bus := &events.PolicyEventManager{}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	baseline := runtime.NumGoroutine()
	svc.StartListening(ctx, bus)

	bus.Close()
	// Канал подписки закрыт -> горутина выходит по ok == false; её defer
	// Unsubscribe после Close — no-op без двойного close (см. проверку кода).
	waitGoroutinesAtMost(t, baseline)

	bus.Notify(newAuditTestEvent())
	assert.Never(t, func() bool {
		return len(repo.Calls) > 0
	}, 100*time.Millisecond, 10*time.Millisecond)
	repo.AssertNotCalled(t, "Create", mock.Anything, mock.Anything, mock.Anything)
}
