package postgres

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Интеграционные тесты на уведомления с реальной PostgreSQL.
// Гейт — TEST_DATABASE_URL: без переменной окружения тесты пропускаются.
// Миграции накатываются автоматически (goose.Up).

func TestNotificationRepository_CanSendReminder_Concurrent_IT(t *testing.T) {
	pool := itPool(t)
	ctx := context.Background()
	f := newItFixture()
	t.Cleanup(func() { f.cleanup(t, pool) })

	realmID := f.realm(ctx, pool)
	groupID := f.group(ctx, pool, realmID, "Группа "+realmID.String())
	userID := f.user(ctx, pool, "testuser-"+realmID.String()[:8])
	f.joinRealm(ctx, pool, userID, realmID, f.role(ctx, pool, f.slug(realmID, "user"), realmID))
	ticketID := f.ticket(ctx, pool, realmID, groupID, userID, userID)

	repo := NewNotificationRepo(pool, NewTransactionRepo(pool))
	event := "reminder_high"
	minInterval := 3 * time.Hour

	// Сценарий: 10 горутин одновременно пытаются "занять" напоминание.
	// Ожидание: только одна вернёт true, остальные — false.
	const concurrency = 10
	results := make(chan bool, concurrency)
	var wg sync.WaitGroup

	for i := 0; i < concurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ok, err := repo.CanSendReminder(ctx, ticketID, event, minInterval)
			require.NoError(t, err)
			results <- ok
		}()
	}

	wg.Wait()
	close(results)

	trueCount := 0
	falseCount := 0
	for result := range results {
		if result {
			trueCount++
		} else {
			falseCount++
		}
	}

	assert.Equal(t, 1, trueCount, "только одна горутина должна получить true")
	assert.Equal(t, concurrency-1, falseCount, "остальные должны получить false")

	// Проверка: в БД должна быть ровно одна строка
	var count int64
	err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM reminder_last_sent WHERE ticket_id = $1 AND event = $2`, ticketID, event).Scan(&count)
	require.NoError(t, err)
	assert.Equal(t, int64(1), count, "в БД должна быть одна строка напоминания")
}

func TestNotificationRepository_CanSendReminder_Sequential_IT(t *testing.T) {
	pool := itPool(t)
	ctx := context.Background()
	f := newItFixture()
	t.Cleanup(func() { f.cleanup(t, pool) })

	realmID := f.realm(ctx, pool)
	groupID := f.group(ctx, pool, realmID, "Группа "+realmID.String())
	userID := f.user(ctx, pool, "testuser2-"+realmID.String()[:8])
	f.joinRealm(ctx, pool, userID, realmID, f.role(ctx, pool, f.slug(realmID, "user"), realmID))
	ticketID := f.ticket(ctx, pool, realmID, groupID, userID, userID)

	repo := NewNotificationRepo(pool, NewTransactionRepo(pool))
	event := "reminder_high"
	minInterval := 3 * time.Hour

	// Первый вызов — должен вернуть true (строки ещё нет)
	ok1, err := repo.CanSendReminder(ctx, ticketID, event, minInterval)
	require.NoError(t, err)
	assert.True(t, ok1, "первый вызов должен вернуть true")

	// Второй вызов сразу — должен вернуть false (строка только что создана)
	ok2, err := repo.CanSendReminder(ctx, ticketID, event, minInterval)
	require.NoError(t, err)
	assert.False(t, ok2, "второй вызов сразу должен вернуть false")

	// Третий вызов через 3 часа (симулируем старую строку)
	_, err = pool.Exec(ctx, `UPDATE reminder_last_sent SET sent_at = NOW() - INTERVAL '4 hours' WHERE ticket_id = $1 AND event = $2`, ticketID, event)
	require.NoError(t, err)

	ok3, err := repo.CanSendReminder(ctx, ticketID, event, minInterval)
	require.NoError(t, err)
	assert.True(t, ok3, "вызов после истечения интервала должен вернуть true")
}

// Настройки напоминаний по приоритету: upsert повторной строки обновляет её,
// пустой заголовок не затирает сохранённый; ListEffective подмешивает дефолты
// конфига для отсутствующих строк; выборка активных заявок ограничена реалмом.
func TestNotificationRepository_PriorityReminders_IT(t *testing.T) {
	pool := itPool(t)
	ctx := context.Background()
	f := newItFixture()
	t.Cleanup(func() { f.cleanup(t, pool) })

	realmID := f.realm(ctx, pool)
	groupID := f.group(ctx, pool, realmID, "Группа "+realmID.String())
	userID := f.user(ctx, pool, "testuser3-"+realmID.String()[:8])
	f.joinRealm(ctx, pool, userID, realmID, f.role(ctx, pool, f.slug(realmID, "user"), realmID))
	ticketID := f.ticket(ctx, pool, realmID, groupID, userID, userID)

	repo := NewNotificationRepo(pool, NewTransactionRepo(pool))

	rows, err := repo.GetPriorityReminders(ctx, realmID)
	require.NoError(t, err)
	assert.Empty(t, rows, "строк ещё нет — настройки не заданы")

	require.NoError(t, repo.UpsertPriorityReminder(ctx, nil, &models.PriorityReminder{
		RealmID: realmID, Priority: models.PriorityHigh, Enabled: true,
		IntervalMinutes: 45, BeforeMinutes: 1440, Title: "Свой заголовок",
	}))
	require.NoError(t, repo.UpsertPriorityReminder(ctx, nil, &models.PriorityReminder{
		RealmID: realmID, Priority: models.PriorityHigh, Enabled: true,
		IntervalMinutes: 60, BeforeMinutes: 1440, Title: "",
	}), "повторный upsert обновляет строку")

	rows, err = repo.GetPriorityReminders(ctx, realmID)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	assert.Equal(t, 60, rows[0].IntervalMinutes)
	assert.Equal(t, "Свой заголовок", rows[0].Title, "пустой заголовок не затирает сохранённый")

	rules, err := repo.ListEffectivePriorityReminders(ctx, models.PriorityReminderDefaults{
		HighInterval: 3 * time.Hour, UrgentInterval: 0, Before: 72 * time.Hour,
	})
	require.NoError(t, err)
	var realmRules []*models.PriorityReminderRule
	for _, rule := range rules {
		if rule.RealmID == realmID {
			realmRules = append(realmRules, rule)
		}
	}
	require.Len(t, realmRules, 2)
	assert.Equal(t, models.PriorityHigh, realmRules[0].Priority)
	assert.Equal(t, time.Hour, realmRules[0].Interval)
	assert.Equal(t, 24*time.Hour, realmRules[0].Before)
	assert.Equal(t, "Свой заголовок", realmRules[0].Title)
	assert.Equal(t, models.PriorityUrgent, realmRules[1].Priority)
	assert.False(t, realmRules[1].Enabled, "интервал 0 в конфиге без строки — выключено")
	assert.Equal(t, time.Duration(0), realmRules[1].Interval)
	assert.Equal(t, 72*time.Hour, realmRules[1].Before)
	assert.Equal(t, "Срочная задача!", realmRules[1].Title)

	ids, err := repo.GetActiveByPriority(ctx, realmID, models.PriorityHigh, 72*time.Hour)
	require.NoError(t, err)
	assert.Contains(t, ids, ticketID)

	ids, err = repo.GetActiveByPriority(ctx, uuid.New(), models.PriorityHigh, 0)
	require.NoError(t, err)
	assert.Empty(t, ids, "чужой реалм заявок не видит")

	ids, err = repo.GetActiveByPriority(ctx, realmID, models.PriorityUrgent, 0)
	require.NoError(t, err)
	assert.Empty(t, ids, "заявка с high-приоритетом не попадает в urgent-выборку")
}

// Настройки просрочки: upsert, эффективные дефолты лестницы по четырём приоритетам
// и выборка просроченных заявок по (реалм, приоритет).
func TestNotificationRepository_OverdueReminders_IT(t *testing.T) {
	pool := itPool(t)
	ctx := context.Background()
	f := newItFixture()
	t.Cleanup(func() { f.cleanup(t, pool) })

	realmID := f.realm(ctx, pool)
	groupID := f.group(ctx, pool, realmID, "Группа "+realmID.String())
	userID := f.user(ctx, pool, "testuser4-"+realmID.String()[:8])
	f.joinRealm(ctx, pool, userID, realmID, f.role(ctx, pool, f.slug(realmID, "user"), realmID))
	ticketID := f.ticket(ctx, pool, realmID, groupID, userID, userID)

	repo := NewNotificationRepo(pool, NewTransactionRepo(pool))

	rows, err := repo.GetOverdueReminders(ctx, realmID)
	require.NoError(t, err)
	assert.Empty(t, rows)

	require.NoError(t, repo.UpsertOverdueReminder(ctx, nil, &models.OverdueReminder{
		RealmID: realmID, Priority: models.PriorityLow, Enabled: true,
		IntervalMinutes: 120, Title: "Свой заголовок", EscalationAfterDays: 5, EscalationDays: 3,
	}))
	require.NoError(t, repo.UpsertOverdueReminder(ctx, nil, &models.OverdueReminder{
		RealmID: realmID, Priority: models.PriorityLow, Enabled: true,
		IntervalMinutes: 180, Title: "", EscalationAfterDays: 5, EscalationDays: 3,
	}))

	rows, err = repo.GetOverdueReminders(ctx, realmID)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	assert.Equal(t, 180, rows[0].IntervalMinutes)
	assert.Equal(t, "Свой заголовок", rows[0].Title, "пустой заголовок не затирает сохранённый")
	assert.Equal(t, 5, rows[0].EscalationAfterDays)
	assert.Equal(t, 3, rows[0].EscalationDays)

	rules, err := repo.ListEffectiveOverdueReminders(ctx, models.DefaultOverdueReminderDefaults())
	require.NoError(t, err)
	var realmRules []*models.OverdueReminderRule
	for _, rule := range rules {
		if rule.RealmID == realmID {
			realmRules = append(realmRules, rule)
		}
	}
	require.Len(t, realmRules, 4)
	// Порядок выборки — по приоритету (алфавитный): high, low, medium, urgent.
	byPriority := make(map[models.Priority]*models.OverdueReminderRule, len(realmRules))
	for _, rule := range realmRules {
		byPriority[rule.Priority] = rule
	}
	assert.Equal(t, 3*time.Hour, byPriority[models.PriorityLow].Interval, "low — сохранённая строка (180 мин = 3ч)")
	assert.Equal(t, "Свой заголовок", byPriority[models.PriorityLow].Title)
	assert.Equal(t, 6*time.Hour, byPriority[models.PriorityMedium].Interval)
	assert.Equal(t, 3*time.Hour, byPriority[models.PriorityHigh].Interval)
	assert.Equal(t, time.Hour, byPriority[models.PriorityUrgent].Interval)
	assert.Equal(t, models.OverdueReminderDefaultTitle, byPriority[models.PriorityUrgent].Title)
	assert.True(t, byPriority[models.PriorityMedium].Enabled)
	assert.Equal(t, 7, byPriority[models.PriorityUrgent].EscalationAfterDays, "дефолт лестницы для urgent")
	assert.Equal(t, 0, byPriority[models.PriorityUrgent].EscalationDays, "эскалация по умолчанию выключена")
	assert.Equal(t, 5, byPriority[models.PriorityLow].EscalationAfterDays, "low — сохранённая строка")

	// Выборка просроченных: фикстура создаёт заявку high без срока — двигаем срок в прошлое.
	due := time.Now().Add(-time.Hour)
	_, err = pool.Exec(ctx, `UPDATE tickets SET due_date = $2 WHERE id = $1`, ticketID, due)
	require.NoError(t, err)

	ids, err := repo.GetOverdueTicketIDsByPriority(ctx, realmID, models.PriorityHigh, time.Now())
	require.NoError(t, err)
	assert.Contains(t, ids, ticketID)

	ids, err = repo.GetOverdueTicketIDsByPriority(ctx, realmID, models.PriorityUrgent, time.Now())
	require.NoError(t, err)
	assert.Empty(t, ids)

	ids, err = repo.GetOverdueTicketIDsByPriority(ctx, uuid.New(), models.PriorityHigh, time.Now())
	require.NoError(t, err)
	assert.Empty(t, ids, "чужой реалм заявок не видит")

	// Фаза по журналу: уведомлений ещё нет, после вставки Latest — момент уведомления.
	latest, err := repo.LatestNotificationAt(ctx, ticketID, string(models.NotificationTicketOverdue))
	require.NoError(t, err)
	assert.Nil(t, latest)
	_, err = pool.Exec(ctx, `
		INSERT INTO notifications (id, user_id, type, title, body, data)
		VALUES ($1, $2, 'ticket.overdue', 'Задача просрочена', 'Тестовая заявка', $3::jsonb)`,
		uuid.New(), userID, fmt.Sprintf(`{"ticket_id":%q}`, ticketID.String()))
	require.NoError(t, err)
	latest, err = repo.LatestNotificationAt(ctx, ticketID, string(models.NotificationTicketOverdue))
	require.NoError(t, err)
	require.NotNil(t, latest)
	assert.False(t, latest.Before(due), "уведомление после текущего срока — текущий цикл")

	// Граница: уведомление ровно в момент due_date засчитывается текущему циклу
	// (сервис считает фазу повторной при latest >= due).
	_, err = pool.Exec(ctx, `UPDATE notifications SET created_at = $2 WHERE data->>'ticket_id' = $1`, ticketID.String(), due)
	require.NoError(t, err)
	latest, err = repo.LatestNotificationAt(ctx, ticketID, string(models.NotificationTicketOverdue))
	require.NoError(t, err)
	require.NotNil(t, latest)
	assert.True(t, latest.Equal(due.Truncate(time.Microsecond)), "created_at == due_date: %v != %v", *latest, due)

	// Прошлый цикл: журнал до срока; смена срока в будущее после уведомления
	// видна журналу активности и означает новый цикл.
	_, err = pool.Exec(ctx, `UPDATE notifications SET created_at = $2 WHERE data->>'ticket_id' = $1`, ticketID.String(), due.Add(-time.Hour))
	require.NoError(t, err)
	reset, err := repo.HasFutureDueDateChange(ctx, ticketID, due.Add(-time.Hour))
	require.NoError(t, err)
	assert.False(t, reset, "смен срока в будущем ещё не было")
	_, err = pool.Exec(ctx, `
		INSERT INTO activity_logs (id, action, changed_by, changed_by_name, entity_type, entity_id, entity, realm_id, new_value, created_at)
		VALUES ($1, 'due_date_changed', $2, 'test', 'ticket', $3, 'Тестовая заявка', $4, $5::jsonb, $6)`,
		uuid.New(), userID, ticketID, realmID,
		fmt.Sprintf(`{"due_date_changed":%q}`, due.Add(7*24*time.Hour).Format(time.RFC3339)), due.Add(-30*time.Minute))
	require.NoError(t, err)
	reset, err = repo.HasFutureDueDateChange(ctx, ticketID, due.Add(-time.Hour))
	require.NoError(t, err)
	assert.True(t, reset, "срок двигали в будущее после уведомления — новый цикл")
	reset, err = repo.HasFutureDueDateChange(ctx, ticketID, due)
	require.NoError(t, err)
	assert.False(t, reset, "смена срока была раньше границы after — не засчитывается")
}

// itTicket создаёт тестовую заявку для уведомлений.
func (f *itFixture) ticket(ctx context.Context, pool *pgxpool.Pool, realmID, groupID, creatorID, ownerID uuid.UUID) uuid.UUID {
	id := uuid.New()
	_, err := pool.Exec(ctx, `
		INSERT INTO tickets (id, realm_id, group_id, creator_id, owner_id, title, description, status, priority)
		VALUES ($1, $2, $3, $4, $5, 'Тестовая заявка', 'Описание', 'open', 'high')`,
		id, realmID, groupID, creatorID, ownerID)
	if err != nil {
		panic(err)
	}
	return id
}
