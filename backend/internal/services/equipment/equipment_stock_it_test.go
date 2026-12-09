package equipment

import (
	"context"
	"fmt"
	"github.com/Alexander272/IssueTrack/backend/internal/services/txmanager"
	"os"
	"sync"
	"testing"

	"github.com/Alexander272/IssueTrack/backend/internal/config"
	"github.com/Alexander272/IssueTrack/backend/internal/migrate"
	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Интеграционные тесты количественного учёта на реальной PostgreSQL. Фейковый
// репозиторий проверяет логику сервиса, но не настоящие блокировки и ON CONFLICT: гонка
// параллельных вставок и прихода/списания воспроизводится только на БД. Гейт —
// TEST_DATABASE_URL; без него тесты пропускаются.
func openStockItPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set; skipping integration test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	require.NoError(t, migrate.Migrate(pool))
	return pool
}

type stockItFixture struct {
	realmID uuid.UUID
	typeID  uuid.UUID
	siteID  uuid.UUID
}

func newStockItFixture(t *testing.T, pool *pgxpool.Pool) *stockItFixture {
	t.Helper()
	ctx := context.Background()
	f := &stockItFixture{realmID: uuid.New(), typeID: uuid.New(), siteID: uuid.New()}

	_, err := pool.Exec(ctx, `INSERT INTO realms (id, code, name) VALUES ($1, $2, $3)`,
		f.realmID, "stock-"+f.realmID.String()[:8], "Stock Test Realm")
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO equipment_types (id, realm_id, name, kind, quantity_tracked, unit)
		VALUES ($1, $2, 'Расходник', 'consumable', true, 'piece')`, f.typeID, f.realmID)
	require.NoError(t, err)
	// CHECK equipment_place_check требует площадку/держателя даже у позиции
	// количественного учёта; без локации — resolveLocation не нужен.
	_, err = pool.Exec(ctx, `INSERT INTO sites (id, name) VALUES ($1, $2)`, f.siteID, "Склад")
	require.NoError(t, err)

	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM realms WHERE id = $1`, f.realmID)
		_, _ = pool.Exec(ctx, `DELETE FROM sites WHERE id = $1`, f.siteID)
	})
	return f
}

func (f *stockItFixture) service(pool *pgxpool.Pool) *EquipmentService {
	repos := repository.NewRepository(pool, nil, config.AuthConfig{})
	return NewEquipmentService(&EquipmentDeps{Repo: repos.Equipment, TxManager: txmanager.New(repos.Transaction)})
}

func (f *stockItFixture) stock(t *testing.T, pool *pgxpool.Pool) (count int, milli int64) {
	t.Helper()
	err := pool.QueryRow(context.Background(), `
		SELECT COUNT(*), COALESCE(SUM(quantity_milli), 0)
		FROM equipment WHERE realm_id = $1 AND quantity_tracked`, f.realmID).Scan(&count, &milli)
	require.NoError(t, err)
	return count, milli
}

func (f *stockItFixture) movementCount(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	var count int
	err := pool.QueryRow(context.Background(), `
		SELECT COUNT(*) FROM equipment_stock_movements WHERE realm_id = $1`, f.realmID).Scan(&count)
	require.NoError(t, err)
	return count
}

// TestEquipmentStockIT_ParallelCreateQuantity проверяет автослитие на настоящем
// partial unique index: параллельные POST одной позиции должны создать одну
// карточку и сложить все количества. advisory-лок нужен ещё и для первого
// создания, когда строки ещё нет и ON CONFLICT нечего блокировать.
func TestEquipmentStockIT_ParallelCreateQuantity(t *testing.T) {
	pool := openStockItPool(t)
	f := newStockItFixture(t, pool)
	svc := f.service(pool)

	const workers = 8
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := svc.CreateQuantity(context.Background(), &models.CreateQuantityEquipmentDTO{
				RealmID: f.realmID, TypeID: &f.typeID, Name: "Бумага А4", SiteID: &f.siteID,
				Quantity: "1.250",
			})
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}

	count, milli := f.stock(t, pool)
	assert.Equal(t, 1, count, "все параллельные запросы слились в одну позицию")
	assert.Equal(t, int64(workers*1250), milli)
	assert.Equal(t, workers, f.movementCount(t, pool), "каждый приход записан в журнал")
}

// TestEquipmentStockIT_AddWriteOffRace проверяет, что приход и списание под
// SELECT FOR UPDATE не теряют обновления: после одновременных операций остаток
// равен исходному плюс разность успешных приходов и списаний.
func TestEquipmentStockIT_AddWriteOffRace(t *testing.T) {
	pool := openStockItPool(t)
	f := newStockItFixture(t, pool)
	svc := f.service(pool)

	created, err := svc.CreateQuantity(context.Background(), &models.CreateQuantityEquipmentDTO{
		RealmID: f.realmID, TypeID: &f.typeID, Name: "Кабель USB", SiteID: &f.siteID, Quantity: "20.000",
	})
	require.NoError(t, err)

	const rounds = 10
	var wg sync.WaitGroup
	errs := make(chan error, rounds*2)
	for i := 0; i < rounds; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			_, err := svc.AddQuantity(context.Background(), &models.AddQuantityDTO{
				RealmID: f.realmID, ID: created.Equipment.ID, Quantity: "1.000", Reason: "Поставка",
			})
			errs <- err
		}()
		go func(i int) {
			defer wg.Done()
			_, err := svc.WriteOffQuantity(context.Background(), &models.WriteOffQuantityDTO{
				RealmID: f.realmID, ID: created.Equipment.ID, Quantity: "1.000",
				Reason: fmt.Sprintf("Расход %d", i),
			})
			errs <- err
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}

	count, milli := f.stock(t, pool)
	assert.Equal(t, 1, count)
	assert.Equal(t, int64(20_000), milli, "10 приходов и 10 списаний по 1.000 взаимно компенсировались")
	assert.Equal(t, 1+rounds*2, f.movementCount(t, pool))
}
