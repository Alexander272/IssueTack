package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
)

// GetPriorityReminders возвращает сохранённые настройки напоминаний по приоритету
// реалма. Дефолты конфига сюда не подмешиваются — это чистая выборка строк,
// слияние с дефолтами делает сервис.
func (r *notificationRepository) GetPriorityReminders(ctx context.Context, realmID uuid.UUID) ([]*models.PriorityReminder, error) {
	query := fmt.Sprintf(`
		SELECT realm_id, priority, enabled, interval_minutes, before_minutes, title, updated_at
		FROM %s
		WHERE realm_id = $1
		ORDER BY priority`, Tables.PriorityReminderSettings)

	rows, err := r.db.Query(ctx, query, realmID)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to get priority reminders: %w", err))
	}
	defer rows.Close()

	data := []*models.PriorityReminder{}
	for rows.Next() {
		item := &models.PriorityReminder{}
		if err := rows.Scan(&item.RealmID, &item.Priority, &item.Enabled, &item.IntervalMinutes, &item.BeforeMinutes, &item.Title, &item.UpdatedAt); err != nil {
			return nil, MapError(fmt.Errorf("scan row error: %w", err))
		}
		data = append(data, item)
	}
	if err := rows.Err(); err != nil {
		return nil, MapError(fmt.Errorf("rows iteration error: %w", err))
	}

	return data, nil
}

// UpsertPriorityReminder сохраняет настройку одного приоритета реалма.
// Пустой заголовок не затирает существующий: заголовок — обязательное поле
// интерфейса, а COALESCE страхует от случайной потери текста.
func (r *notificationRepository) UpsertPriorityReminder(ctx context.Context, tx Tx, reminder *models.PriorityReminder) error {
	query := fmt.Sprintf(`
		INSERT INTO %s (realm_id, priority, enabled, interval_minutes, before_minutes, title)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (realm_id, priority) DO UPDATE SET
			enabled = EXCLUDED.enabled,
			interval_minutes = EXCLUDED.interval_minutes,
			before_minutes = EXCLUDED.before_minutes,
			title = COALESCE(NULLIF(EXCLUDED.title, ''), %[1]s.title),
			updated_at = NOW()`, Tables.PriorityReminderSettings)

	_, err := r.getExec(tx).Exec(ctx, query, reminder.RealmID, reminder.Priority, reminder.Enabled,
		reminder.IntervalMinutes, reminder.BeforeMinutes, reminder.Title)
	if err != nil {
		return MapError(fmt.Errorf("failed to save priority reminder: %w", err))
	}
	return nil
}

// ListEffectivePriorityReminders возвращает эффективные правила напоминаний всех
// активных реалмов одной выборкой: сохранённая строка либо дефолты конфига.
// Дефолты приходят минутами — колонки настроек тоже минутные, конвертацию
// в длительности делает репозиторий при сканировании.
func (r *notificationRepository) ListEffectivePriorityReminders(ctx context.Context, defaults models.PriorityReminderDefaults) ([]*models.PriorityReminderRule, error) {
	query := fmt.Sprintf(`
		SELECT r.id, p.priority,
			COALESCE(pr.enabled, CASE p.priority WHEN 'high' THEN $1 > 0 ELSE $2 > 0 END),
			COALESCE(pr.interval_minutes, CASE p.priority WHEN 'high' THEN $1 ELSE $2 END),
			COALESCE(pr.before_minutes, $3),
			COALESCE(NULLIF(pr.title, ''), CASE p.priority WHEN 'high' THEN $4 ELSE $5 END)
		FROM %s r
		CROSS JOIN (VALUES ('high'), ('urgent')) AS p(priority)
		LEFT JOIN %s pr ON pr.realm_id = r.id AND pr.priority = p.priority
		WHERE r.is_active = true
		ORDER BY r.id, p.priority`,
		Tables.Realms, Tables.PriorityReminderSettings)

	rows, err := r.db.Query(ctx, query,
		int(defaults.HighInterval/time.Minute),
		int(defaults.UrgentInterval/time.Minute),
		int(defaults.Before/time.Minute),
		models.PriorityReminderTitle(models.PriorityHigh),
		models.PriorityReminderTitle(models.PriorityUrgent),
	)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to list effective priority reminders: %w", err))
	}
	defer rows.Close()

	data := []*models.PriorityReminderRule{}
	for rows.Next() {
		item := &models.PriorityReminderRule{}
		var intervalMinutes, beforeMinutes int
		if err := rows.Scan(&item.RealmID, &item.Priority, &item.Enabled, &intervalMinutes, &beforeMinutes, &item.Title); err != nil {
			return nil, MapError(fmt.Errorf("scan row error: %w", err))
		}
		item.Interval = time.Duration(intervalMinutes) * time.Minute
		item.Before = time.Duration(beforeMinutes) * time.Minute
		data = append(data, item)
	}
	if err := rows.Err(); err != nil {
		return nil, MapError(fmt.Errorf("rows iteration error: %w", err))
	}

	return data, nil
}
