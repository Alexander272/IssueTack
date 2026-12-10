package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// Регресс: `$1 + make_interval(...)` без явного приведения типа параметра Postgres
// разрешает как `interval + interval` (неизвестный параметр в операторе с interval),
// и выражение целиком получается interval. Тогда сравнение `scheduled_at <= interval`
// падает ещё на разборе запроса: `operator does not exist: timestamp with time zone
// <= interval` (42883). Поэтому параметр приводится к timestamptz. Данные БД здесь не
// важны — запрос падал до выборки, поэтому достаточно самого факта выполнения.
func TestEquipmentRepo_GetPendingPeriodicTasks_QueryTypes(t *testing.T) {
	pool := itPool(t)
	repo := NewEquipmentRepo(pool, NewTransactionRepo(pool))

	_, err := repo.GetPendingPeriodicTasks(context.Background(), time.Now(), 10)
	require.NoError(t, err)
}
