package equipment

import (
	"context"
	"testing"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/services/mocks"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Ввод в эксплуатацию на месте (commissionedAt + площадка без держателя) —
// установка: после коммита стартует install-цепочка от даты ввода.
// commissionedAt — date-only строка, момент размещения — полночь UTC
// (та же дата пишется в assigned_at строки размещения).

func commissioningSvc(t *testing.T, repo *fakeEquipmentRepo, starter *fakePeriodicStarter) *EquipmentService {
	t.Helper()
	return NewEquipmentService(&EquipmentDeps{
		Repo:            repo,
		TxManager:       &mocks.MockTransactionManager{},
		Conf:            testEquipmentConf(t),
		PeriodicStarter: starter,
	})
}

func strPtr(s string) *string { return &s }

// TestEquipmentService_CreateCommissioned_StartsPeriodicOnInstall: создание
// единицы сразу введённой на место стартует install-цепочку от даты ввода.
func TestEquipmentService_CreateCommissioned_StartsPeriodicOnInstall(t *testing.T) {
	ctx := context.Background()
	realmID := uuid.New()
	typeID := uuid.New()
	siteID := uuid.New()
	commissioned := "2026-10-01"

	repo := &fakeEquipmentRepo{
		eqType: &models.EquipmentType{ID: typeID, RealmID: realmID, Kind: models.EquipmentTypeDevice},
	}
	starter := &fakePeriodicStarter{}
	svc := commissioningSvc(t, repo, starter)

	created, err := svc.Create(ctx, &models.CreateEquipmentDTO{EquipmentDTO: models.EquipmentDTO{
		RealmID: realmID, TypeID: &typeID, Name: "Сервер", Status: models.EquipmentStatusInStock,
		SiteID: &siteID, CommissionedAt: strPtr(commissioned),
	}})
	require.NoError(t, err)
	require.Len(t, repo.assignments, 1, "размещение должно создаться")
	assert.Equal(t, []uuid.UUID{created.ID}, starter.installedIDs)
	require.Len(t, starter.installedAts, 1)
	want, _ := time.Parse("2006-01-02", commissioned)
	assert.True(t, starter.installedAts[0].Equal(want), "старт от даты ввода (полночь UTC), не от now")
	assert.True(t, repo.assignments[0].AssignedAt.Equal(want))
}

// TestEquipmentService_CreateCommissionedFuture_NoStart: будущая дата ввода
// размещение не создаёт (прежняя семантика) — и install-старт неfires.
func TestEquipmentService_CreateCommissionedFuture_NoStart(t *testing.T) {
	ctx := context.Background()
	realmID := uuid.New()
	typeID := uuid.New()
	siteID := uuid.New()
	future := time.Now().UTC().AddDate(10, 0, 0).Format("2006-01-02")

	repo := &fakeEquipmentRepo{
		eqType: &models.EquipmentType{ID: typeID, RealmID: realmID, Kind: models.EquipmentTypeDevice},
	}
	starter := &fakePeriodicStarter{}
	svc := commissioningSvc(t, repo, starter)

	_, err := svc.Create(ctx, &models.CreateEquipmentDTO{EquipmentDTO: models.EquipmentDTO{
		RealmID: realmID, TypeID: &typeID, Name: "Сервер", Status: models.EquipmentStatusInStock,
		SiteID: &siteID, CommissionedAt: strPtr(future),
	}})
	require.NoError(t, err, "создание проходит, размещения нет — как раньше")
	assert.Empty(t, repo.assignments)
	assert.Empty(t, starter.installedIDs)
}

// TestEquipmentService_UpdateAlreadyPlaced_NoRestart: обычная правка уже
// размещённой единицы (та же дата ввода) старт не перезапускает.
func TestEquipmentService_UpdateAlreadyPlaced_NoRestart(t *testing.T) {
	ctx := context.Background()
	realmID := uuid.New()
	typeID := uuid.New()
	siteID := uuid.New()
	unitID := uuid.New()
	commissioned := "2026-01-15"

	repo := &fakeEquipmentRepo{
		current: &models.Equipment{
			ID: unitID, RealmID: realmID, TypeID: &typeID, Name: "Сервер",
			Status: models.EquipmentStatusInUse, SiteID: &siteID,
			CommissionedAt: strPtr(commissioned), TypeKind: models.EquipmentTypeDevice,
		},
		openAssignment: &models.EquipmentAssignment{ID: uuid.New(), EquipmentID: unitID, SiteID: &siteID},
	}
	starter := &fakePeriodicStarter{}
	svc := commissioningSvc(t, repo, starter)

	_, err := svc.Update(ctx, &models.EquipmentDTO{
		ID: &unitID, RealmID: realmID, TypeID: &typeID, Name: "Сервер (переименован)",
		Status: models.EquipmentStatusInUse, SiteID: &siteID, CommissionedAt: strPtr(commissioned),
	})
	require.NoError(t, err)
	assert.Empty(t, repo.assignments, "повторного размещения быть не должно")
	assert.Empty(t, repo.closedIDs)
	assert.Empty(t, starter.installedIDs, "правка уже размещённой единицы старт не перезапускает")
}

// TestEquipmentService_UpdateSameDateAfterUnassign_NoReplace: снятие →
// «ввод» той же датой через правку неотличим от обычной правки.
// стирается (показывается в карточке, база срока службы), поэтому повторный
// ввод той же датой через правку неотличим от обычной правки — размещения и
// рестарта нет; явный повторный ввод делается сменой даты (следующий тест)
// или выдачей на место через Assign.
func TestEquipmentService_UpdateSameDateAfterUnassign_NoReplace(t *testing.T) {
	ctx := context.Background()
	realmID := uuid.New()
	typeID := uuid.New()
	siteID := uuid.New()
	unitID := uuid.New()
	storedRowID := uuid.New()
	date := "2026-01-15"

	repo := &fakeEquipmentRepo{
		current: &models.Equipment{
			ID: unitID, RealmID: realmID, TypeID: &typeID, Name: "Сервер",
			Status: models.EquipmentStatusInStock, SiteID: &siteID,
			CommissionedAt: strPtr(date), TypeKind: models.EquipmentTypeDevice,
		},
		openAssignment: &models.EquipmentAssignment{ID: storedRowID, EquipmentID: unitID, SiteID: &siteID},
	}
	starter := &fakePeriodicStarter{}
	svc := commissioningSvc(t, repo, starter)

	_, err := svc.Update(ctx, &models.EquipmentDTO{
		ID: &unitID, RealmID: realmID, TypeID: &typeID, Name: "Сервер",
		Status: models.EquipmentStatusInStock, SiteID: &siteID, CommissionedAt: strPtr(date),
	})
	require.NoError(t, err)
	assert.Empty(t, repo.closedIDs, "складская строка не закрывается")
	assert.Empty(t, repo.assignments, "размещение не пересоздаётся")
	assert.Empty(t, starter.installedIDs, "старт не перезапускается")
}

// TestEquipmentService_UpdatePlacedDateCorrection_UpdatesOpenRow: исправление
// даты ввода у уже размещённой единицы переписывает дату открытой строки
// размещения — иначе предикат «установлена» расходится с commissioned_at и
// симметричный reconcile молча отменит живую цепочку.
func TestEquipmentService_UpdatePlacedDateCorrection_UpdatesOpenRow(t *testing.T) {
	ctx := context.Background()
	realmID := uuid.New()
	typeID := uuid.New()
	siteID := uuid.New()
	unitID := uuid.New()
	oldDate := "2026-01-15"
	newDate := "2026-01-20"
	assignedAt, _ := time.Parse("2006-01-02", oldDate)

	repo := &fakeEquipmentRepo{
		current: &models.Equipment{
			ID: unitID, RealmID: realmID, TypeID: &typeID, Name: "Сервер",
			Status: models.EquipmentStatusInUse, SiteID: &siteID,
			CommissionedAt: strPtr(oldDate), TypeKind: models.EquipmentTypeDevice,
		},
		openAssignment: &models.EquipmentAssignment{
			ID: uuid.New(), EquipmentID: unitID, SiteID: &siteID, AssignedAt: assignedAt,
			Comment: "Ввод в эксплуатацию",
		},
		placementDateUpdated: true,
	}
	starter := &fakePeriodicStarter{}
	svc := commissioningSvc(t, repo, starter)

	_, err := svc.Update(ctx, &models.EquipmentDTO{
		ID: &unitID, RealmID: realmID, TypeID: &typeID, Name: "Сервер",
		Status: models.EquipmentStatusInUse, SiteID: &siteID, CommissionedAt: strPtr(newDate),
	})
	require.NoError(t, err)
	want, _ := time.Parse("2006-01-02", newDate)
	assert.True(t, repo.placementDate.Equal(want), "дата открытой строки переписана на исправленную")
	assert.Empty(t, repo.assignments, "нового размещения не создаётся")
	assert.Equal(t, []uuid.UUID{unitID}, starter.installedIDs, "стартер вызван (в БД упрётся в живой pending)")
}

// TestEquipmentService_UpdateRecommissionAfterUnassign_Restarts: сняли с
// площадки (открыта складская строка без держателя), ввели снова с новой
// датой ввода — это новая установка: прежняя строка закрывается, создаётся
// размещение, install-старт от новой даты.
func TestEquipmentService_UpdateRecommissionAfterUnassign_Restarts(t *testing.T) {
	ctx := context.Background()
	realmID := uuid.New()
	typeID := uuid.New()
	siteID := uuid.New()
	unitID := uuid.New()
	storedRowID := uuid.New()
	oldDate := "2026-01-15"
	newDate := "2026-11-20"

	repo := &fakeEquipmentRepo{
		current: &models.Equipment{
			ID: unitID, RealmID: realmID, TypeID: &typeID, Name: "Сервер",
			Status: models.EquipmentStatusInStock, SiteID: &siteID,
			CommissionedAt: strPtr(oldDate), TypeKind: models.EquipmentTypeDevice,
		},
		// Складская строка после возврата: без держателя, статус in_stock.
		openAssignment: &models.EquipmentAssignment{ID: storedRowID, EquipmentID: unitID, SiteID: &siteID},
	}
	starter := &fakePeriodicStarter{}
	svc := commissioningSvc(t, repo, starter)

	_, err := svc.Update(ctx, &models.EquipmentDTO{
		ID: &unitID, RealmID: realmID, TypeID: &typeID, Name: "Сервер",
		Status: models.EquipmentStatusInStock, SiteID: &siteID, CommissionedAt: strPtr(newDate),
	})
	require.NoError(t, err)
	assert.Equal(t, []uuid.UUID{storedRowID}, repo.closedIDs, "прежняя строка закрыта при переразмещении")
	require.Len(t, repo.assignments, 1)
	want, _ := time.Parse("2006-01-02", newDate)
	assert.True(t, repo.assignments[0].AssignedAt.Equal(want))
	assert.Equal(t, []uuid.UUID{unitID}, starter.installedIDs, "повторный ввод — новая установка, старт обязан сработать")
	require.Len(t, starter.installedAts, 1)
	assert.True(t, starter.installedAts[0].Equal(want))
}

// TestEquipmentService_UpdateAfterUnassign_NameEditNoReplace: после снятия
// Unassign стёр дату ввода и место — обычная правка названия (форма шлёт
// пустые commissionedAt/площадку) единицу молча не переразмещает и
// install-старт не перезапускает.
func TestEquipmentService_UpdateAfterUnassign_NameEditNoReplace(t *testing.T) {
	ctx := context.Background()
	realmID := uuid.New()
	typeID := uuid.New()
	unitID := uuid.New()

	repo := &fakeEquipmentRepo{
		current: &models.Equipment{
			ID: unitID, RealmID: realmID, TypeID: &typeID, Name: "Сервер",
			Status: models.EquipmentStatusInStock, TypeKind: models.EquipmentTypeDevice,
		},
		openAssignment: &models.EquipmentAssignment{ID: uuid.New(), EquipmentID: unitID},
	}
	starter := &fakePeriodicStarter{}
	svc := commissioningSvc(t, repo, starter)

	_, err := svc.Update(ctx, &models.EquipmentDTO{
		ID: &unitID, RealmID: realmID, TypeID: &typeID, Name: "Сервер (исправлено)",
		Status: models.EquipmentStatusInStock,
	})
	require.NoError(t, err)
	assert.Empty(t, repo.assignments, "размещение не создаётся")
	assert.Empty(t, repo.closedIDs)
	assert.Empty(t, starter.installedIDs, "старт не перезапускается")
}

// TestEquipmentService_UpdatePlacedInRepair_NoReplace: размещённая единица
// в ремонте остаётся установленной — правка её не переразмещает и цепочку
// не перезапускает (recommission только для in_stock).
func TestEquipmentService_UpdatePlacedInRepair_NoReplace(t *testing.T) {
	ctx := context.Background()
	realmID := uuid.New()
	typeID := uuid.New()
	siteID := uuid.New()
	unitID := uuid.New()
	commissioned := "2026-01-15"

	repo := &fakeEquipmentRepo{
		current: &models.Equipment{
			ID: unitID, RealmID: realmID, TypeID: &typeID, Name: "Сервер",
			Status: models.EquipmentStatusRepair, SiteID: &siteID,
			CommissionedAt: strPtr(commissioned), TypeKind: models.EquipmentTypeDevice,
		},
		openAssignment: &models.EquipmentAssignment{ID: uuid.New(), EquipmentID: unitID, SiteID: &siteID},
	}
	starter := &fakePeriodicStarter{}
	svc := commissioningSvc(t, repo, starter)

	_, err := svc.Update(ctx, &models.EquipmentDTO{
		ID: &unitID, RealmID: realmID, TypeID: &typeID, Name: "Сервер (диагностика)",
		Status: models.EquipmentStatusRepair, SiteID: &siteID, CommissionedAt: strPtr(commissioned),
	})
	require.NoError(t, err)
	assert.Empty(t, repo.assignments)
	assert.Empty(t, repo.closedIDs, "строка размещения в ремонте не пересоздаётся")
	assert.Empty(t, starter.installedIDs)
}
