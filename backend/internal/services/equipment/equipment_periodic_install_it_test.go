package equipment

import (
	"context"
	"testing"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/config"
	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/Alexander272/IssueTrack/backend/internal/services/txmanager"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Интеграционная цепочка install-автостарта периодических задач на настоящей
// PostgreSQL: фейки не покрывают SQL предиката, частичный уникальный индекс,
// ON CONFLICT и симметричный reconcile. Гейт — TEST_DATABASE_URL; без него
// тест пропускается (как остальные *_it_test.go). Миграции прикладывает
// openStockItPool (migrate.Migrate) — поэтому миграция install-автостарта
// здесь применяется по-настоящему.

type periodicInstallFixture struct {
	realmID    uuid.UUID
	userID     uuid.UUID
	deviceType uuid.UUID
	partType   uuid.UUID
	siteID     uuid.UUID
	categoryID uuid.UUID
	templateID uuid.UUID
}

func newPeriodicInstallFixture(t *testing.T, pool *pgxpool.Pool) *periodicInstallFixture {
	t.Helper()
	ctx := context.Background()
	f := &periodicInstallFixture{
		realmID: uuid.New(), userID: uuid.New(), deviceType: uuid.New(), partType: uuid.New(),
		siteID: uuid.New(), categoryID: uuid.New(),
	}
	_, err := pool.Exec(ctx, `INSERT INTO realms (id, code, name) VALUES ($1, $2, $3)`,
		f.realmID, "periodic-"+f.realmID.String()[:8], "Periodic Install Realm")
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO users (id, username, first_name, last_name) VALUES ($1, $2, $3, $4)`,
		f.userID, "periodictestuser", "Тест", "Тестов")
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO equipment_types (id, realm_id, name, kind, sort_order, icon, quantity_tracked, unit)
		VALUES ($1, $2, 'Ноутбук', 'device', 0, '', false, 'piece')`, f.deviceType, f.realmID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO equipment_types (id, realm_id, name, kind, sort_order, icon, quantity_tracked, unit)
		VALUES ($1, $2, 'SSD', 'component', 1, '', false, 'piece')`, f.partType, f.realmID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO sites (id, name) VALUES ($1, $2)`, f.siteID, "Склад")
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO categories (id, realm_id, name) VALUES ($1, $2, $3)`,
		f.categoryID, f.realmID, "Обслуживание")
	require.NoError(t, err)

	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM realms WHERE id = $1`, f.realmID)
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, f.userID)
		_, _ = pool.Exec(ctx, `DELETE FROM sites WHERE id = $1`, f.siteID)
	})
	return f
}

func (f *periodicInstallFixture) services(pool *pgxpool.Pool) (*EquipmentService, *EquipmentPeriodicTaskService, repository.Equipment) {
	repos := repository.NewRepository(pool, nil, config.AuthConfig{})
	txm := txmanager.New(repos.Transaction)
	periodicSvc := NewEquipmentPeriodicTaskService(&EquipmentPeriodicTaskDeps{
		Repo: repos.Equipment, TxManager: txm,
	})
	svc := NewEquipmentService(&EquipmentDeps{
		Repo: repos.Equipment, TxManager: txm, PeriodicStarter: periodicSvc, Locations: repos.SiteLocations,
	})
	return svc, periodicSvc, repos.Equipment
}

type instanceRow struct {
	status       string
	startSource  string
	cancelReason string
	scheduledAt  time.Time
}

func (f *periodicInstallFixture) instances(t *testing.T, pool *pgxpool.Pool, equipmentID uuid.UUID) []instanceRow {
	t.Helper()
	rows, err := pool.Query(context.Background(), `
		SELECT status, start_source, COALESCE(cancel_reason, ''), scheduled_at
		FROM equipment_periodic_task_instances
		WHERE template_id = $1 AND equipment_id = $2
		ORDER BY scheduled_at`, f.templateID, equipmentID)
	require.NoError(t, err)
	defer rows.Close()
	var out []instanceRow
	for rows.Next() {
		var r instanceRow
		require.NoError(t, rows.Scan(&r.status, &r.startSource, &r.cancelReason, &r.scheduledAt))
		out = append(out, r)
	}
	require.NoError(t, rows.Err())
	return out
}

func (f *periodicInstallFixture) createUnit(t *testing.T, svc *EquipmentService, typeID uuid.UUID, name string) *models.Equipment {
	t.Helper()
	created, err := svc.Create(context.Background(), &models.CreateEquipmentDTO{EquipmentDTO: models.EquipmentDTO{
		RealmID: f.realmID, TypeID: &typeID, Name: name, Status: models.EquipmentStatusInStock, SiteID: &f.siteID,
	}})
	require.NoError(t, err)
	return created
}

// TestEquipmentPeriodicInstallIT — сквозная цепочка на реальной БД.
func TestEquipmentPeriodicInstallIT(t *testing.T) {
	pool := openStockItPool(t)
	ctx := context.Background()
	f := newPeriodicInstallFixture(t, pool)
	svc, periodicSvc, repo := f.services(pool)

	host := f.createUnit(t, svc, f.deviceType, "Ноутбук")
	part := f.createUnit(t, svc, f.partType, "SSD 1 ТБ")

	// Шаблон с install-автостартом: несоустановленный компонент сидом не
	// получает pending.
	tmpl, err := periodicSvc.CreatePeriodicTaskTemplate(ctx, &models.EquipmentTypePeriodicTaskDTO{
		RealmID: f.realmID, EquipmentTypeID: f.partType, Title: "ТО SSD",
		CategoryID: f.categoryID, PeriodMonths: 1,
		AutoStartOnInstall: true, Enabled: true, CreatedBy: &f.userID,
	})
	require.NoError(t, err)
	f.templateID = tmpl.ID
	assert.Empty(t, f.instances(t, pool, part.ID), "неустановленный компонент сидом не стартует")

	// Установка с бэкдейтом: pending от даты установки + период, origin install.
	installedAt := time.Now().UTC().AddDate(0, 0, -10).Truncate(time.Microsecond)
	require.NoError(t, svc.AttachComponents(ctx, &models.PhysicalComponentOpDTO{
		ID: host.ID, RealmID: f.realmID,
		Components:  []models.ComponentOpItem{{ComponentID: part.ID}},
		InstalledAt: &installedAt,
	}))
	inst := f.instances(t, pool, part.ID)
	require.Len(t, inst, 1)
	assert.Equal(t, "pending", inst[0].status)
	assert.Equal(t, "install", inst[0].startSource)
	assert.True(t, inst[0].scheduledAt.Equal(installedAt.AddDate(0, 1, 0)), "scheduled_at = установка + период")

	// Reconcile на живой цепочке дубль не плодит.
	require.NoError(t, periodicSvc.ReconcileInstalledPeriodicStarts(ctx))
	assert.Len(t, f.instances(t, pool, part.ID), 1)

	// Снятие через сервис: хук отменяет pending с причиной removal.
	require.NoError(t, svc.DetachComponents(ctx, &models.PhysicalComponentOpDTO{
		ID: host.ID, RealmID: f.realmID,
		Components: []models.ComponentOpItem{{ComponentID: part.ID}},
	}))
	inst = f.instances(t, pool, part.ID)
	require.Len(t, inst, 1)
	assert.Equal(t, "cancelled", inst[0].status)
	assert.Equal(t, "removal", inst[0].cancelReason)

	// Повторная установка заводит новую цепочку; затем имитируем потерю хука
	// снятия прямым UPDATE parent_id — симметричный reconcile обязан отменить.
	reinstalledAt := time.Now().UTC().Truncate(time.Microsecond)
	require.NoError(t, svc.AttachComponents(ctx, &models.PhysicalComponentOpDTO{
		ID: host.ID, RealmID: f.realmID,
		Components:  []models.ComponentOpItem{{ComponentID: part.ID}},
		InstalledAt: &reinstalledAt,
	}))
	_, err = pool.Exec(ctx, `UPDATE equipment SET parent_id = NULL WHERE id = $1`, part.ID)
	require.NoError(t, err)
	require.NoError(t, periodicSvc.ReconcileInstalledPeriodicStarts(ctx))
	inst = f.instances(t, pool, part.ID)
	require.Len(t, inst, 2)
	assert.Equal(t, "cancelled", inst[1].status, "висящий pending снятой единицы отменён reconcile")
	assert.Equal(t, "removal", inst[1].cancelReason)

	// Ввод в эксплуатацию на месте: размещение + pending от даты ввода.
	commissionedDate := time.Now().UTC().AddDate(0, 0, -20).Format("2006-01-02")
	wantCommissioned, _ := time.Parse("2006-01-02", commissionedDate)
	unit2, err := svc.Create(ctx, &models.CreateEquipmentDTO{EquipmentDTO: models.EquipmentDTO{
		RealmID: f.realmID, TypeID: &f.partType, Name: "SSD второй",
		Status: models.EquipmentStatusInStock, SiteID: &f.siteID, CommissionedAt: &commissionedDate,
	}})
	require.NoError(t, err)
	// Шаблон у типа компонента — у unit2 тот же тип: pending от даты ввода.
	inst2 := f.instances(t, pool, unit2.ID)
	require.Len(t, inst2, 1, "ввод на месте стартует install-цепочку")
	assert.Equal(t, "install", inst2[0].startSource)
	assert.True(t, inst2[0].scheduledAt.Equal(wantCommissioned.AddDate(0, 1, 0)))

	// Исправление даты ввода у уже размещённой единицы: строка размещения
	// переписывает дату следом, цепочка жива и не отменяется reconcile.
	correctedDate := wantCommissioned.AddDate(0, 0, 5).Format("2006-01-02")
	_, err = svc.Update(ctx, &models.EquipmentDTO{
		ID: &unit2.ID, RealmID: f.realmID, TypeID: &f.partType, Name: "SSD второй",
		Status: models.EquipmentStatusInUse, SiteID: &f.siteID, CommissionedAt: &correctedDate,
	})
	require.NoError(t, err)
	installed, err := repo.IsInstalled(ctx, unit2.ID)
	require.NoError(t, err)
	assert.True(t, installed, "после исправления даты единица всё ещё установлена")
	require.NoError(t, periodicSvc.ReconcileInstalledPeriodicStarts(ctx))
	inst2 = f.instances(t, pool, unit2.ID)
	require.Len(t, inst2, 1)
	assert.Equal(t, "pending", inst2[0].status, "цепочка после исправления даты жива")

	// Размещённая единица в ремонте остаётся установленной: предикат true,
	// reconcile цепочку не отменяет.
	_, err = svc.ChangeStatus(ctx, &models.ChangeStatusDTO{ID: unit2.ID, RealmID: f.realmID, Status: models.EquipmentStatusRepair})
	require.NoError(t, err)
	installed, err = repo.IsInstalled(ctx, unit2.ID)
	require.NoError(t, err)
	assert.True(t, installed, "размещённая единица в ремонте — всё ещё установлена")
	require.NoError(t, periodicSvc.ReconcileInstalledPeriodicStarts(ctx))
	inst2 = f.instances(t, pool, unit2.ID)
	require.Len(t, inst2, 1)
	assert.Equal(t, "pending", inst2[0].status, "цепочка в ремонте жива")

	// Возврат из ремонта в эксплуатацию — вне этого теста (нет операции);
	// снимаем размещение возвратом: pending отменён, дата ввода сохранена.
	require.NoError(t, svc.Unassign(ctx, &models.UnassignEquipmentDTO{
		ID: unit2.ID, RealmID: f.realmID, SiteID: &f.siteID,
	}))
	var commissionedKept, siteKept bool
	require.NoError(t, pool.QueryRow(ctx,
		`SELECT commissioned_at IS NOT NULL, site_id IS NOT NULL FROM equipment WHERE id = $1`, unit2.ID,
	).Scan(&commissionedKept, &siteKept))
	assert.True(t, commissionedKept, "дата ввода при снятии сохраняется (карточка/срок службы)")
	assert.True(t, siteKept, "место на единице остаётся")
	inst2 = f.instances(t, pool, unit2.ID)
	require.Len(t, inst2, 1)
	assert.Equal(t, "cancelled", inst2[0].status)

	// Правка названия после снятия (форма целиком шлёт сохранённую дату и
	// площадку) молча не переразмещает и старт не перезапускает.
	current, err := repo.GetByID(ctx, &models.GetEquipmentByIdDTO{ID: unit2.ID, RealmID: f.realmID})
	require.NoError(t, err)
	require.NotNil(t, current.CommissionedAt)
	require.Equal(t, correctedDate, *current.CommissionedAt, "дата ввода сохранена при снятии")
	_, err = svc.Update(ctx, &models.EquipmentDTO{
		ID: &unit2.ID, RealmID: f.realmID, TypeID: &f.partType, Name: "SSD второй (исправлено)",
		Status: models.EquipmentStatusInStock, SiteID: &f.siteID, CommissionedAt: &correctedDate,
	})
	require.NoError(t, err)
	assert.Len(t, f.instances(t, pool, unit2.ID), 1, "правка названия рестарта не даёт")

	// Повторный ввод новой датой — новая установка: размещение и старт.
	recommissionDate := wantCommissioned.AddDate(0, 0, 12).Format("2006-01-02")
	wantRecommission, _ := time.Parse("2006-01-02", recommissionDate)
	_, err = svc.Update(ctx, &models.EquipmentDTO{
		ID: &unit2.ID, RealmID: f.realmID, TypeID: &f.partType, Name: "SSD второй (исправлено)",
		Status: models.EquipmentStatusInStock, SiteID: &f.siteID, CommissionedAt: &recommissionDate,
	})
	require.NoError(t, err)
	inst2 = f.instances(t, pool, unit2.ID)
	require.Len(t, inst2, 2, "повторный ввод новой датой заводит новую цепочку")
	assert.Equal(t, "pending", inst2[1].status)
	assert.Equal(t, "install", inst2[1].startSource)
	assert.True(t, inst2[1].scheduledAt.Equal(wantRecommission.AddDate(0, 1, 0)))
}
