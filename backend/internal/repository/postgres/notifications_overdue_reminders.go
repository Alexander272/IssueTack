package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
)

// GetOverdueReminders возвращает сохранённые настройки напоминаний о просрочке
// реалма. Дефолты сюда не подмешиваются — слияние делает сервис.
func (r *notificationRepository) GetOverdueReminders(ctx context.Context, realmID uuid.UUID) ([]*models.OverdueReminder, error) {
	query := fmt.Sprintf(`
		SELECT realm_id, priority, enabled, interval_minutes, title, escalation_after_days, escalation_days, updated_at
		FROM %s
		WHERE realm_id = $1
		ORDER BY priority`, Tables.OverdueReminderSettings)

	rows, err := r.db.Query(ctx, query, realmID)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to get overdue reminders: %w", err))
	}
	defer rows.Close()

	data := []*models.OverdueReminder{}
	for rows.Next() {
		item := &models.OverdueReminder{}
		if err := rows.Scan(&item.RealmID, &item.Priority, &item.Enabled, &item.IntervalMinutes, &item.Title, &item.EscalationAfterDays, &item.EscalationDays, &item.UpdatedAt); err != nil {
			return nil, MapError(fmt.Errorf("scan row error: %w", err))
		}
		data = append(data, item)
	}
	if err := rows.Err(); err != nil {
		return nil, MapError(fmt.Errorf("rows iteration error: %w", err))
	}

	return data, nil
}

// UpsertOverdueReminder сохраняет настройку просрочки одного приоритета реалма.
// Пустой заголовок не затирает существующий (тот же приём, что у активных напоминаний).
func (r *notificationRepository) UpsertOverdueReminder(ctx context.Context, tx Tx, reminder *models.OverdueReminder) error {
	query := fmt.Sprintf(`
		INSERT INTO %s (realm_id, priority, enabled, interval_minutes, title, escalation_after_days, escalation_days)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (realm_id, priority) DO UPDATE SET
			enabled = EXCLUDED.enabled,
			interval_minutes = EXCLUDED.interval_minutes,
			title = COALESCE(NULLIF(EXCLUDED.title, ''), %[1]s.title),
			escalation_after_days = EXCLUDED.escalation_after_days,
			escalation_days = EXCLUDED.escalation_days,
			updated_at = NOW()`, Tables.OverdueReminderSettings)

	_, err := r.getExec(tx).Exec(ctx, query, reminder.RealmID, reminder.Priority, reminder.Enabled,
		reminder.IntervalMinutes, reminder.Title, reminder.EscalationAfterDays, reminder.EscalationDays)
	if err != nil {
		return MapError(fmt.Errorf("failed to save overdue reminder: %w", err))
	}
	return nil
}

// ListEffectiveOverdueReminders возвращает эффективные правила просрочки всех
// активных реалмов одной выборкой: сохранённые строки либо дефолты лестницы.
// Параметры: $1..$4 интервалы low/medium/high/urgent, $5 заголовок,
// $6..$9 пределы дней по той же раскладке, $10 эскалация, дни.
func (r *notificationRepository) ListEffectiveOverdueReminders(ctx context.Context, defaults models.OverdueReminderDefaults) ([]*models.OverdueReminderRule, error) {
	query := fmt.Sprintf(`
		SELECT r.id, p.priority,
			COALESCE(orow.enabled, TRUE),
			COALESCE(orow.interval_minutes, CASE p.priority
				WHEN 'low' THEN $1::int
				WHEN 'medium' THEN $2::int
				WHEN 'high' THEN $3::int
				ELSE $4::int END),
			COALESCE(NULLIF(orow.title, ''), $5),
			COALESCE(orow.escalation_after_days, CASE p.priority
				WHEN 'low' THEN $6::int
				WHEN 'medium' THEN $7::int
				WHEN 'high' THEN $8::int
				ELSE $9::int END),
			COALESCE(orow.escalation_days, $10::int)
		FROM %s r
		CROSS JOIN (VALUES ('low'), ('medium'), ('high'), ('urgent')) AS p(priority)
		LEFT JOIN %s orow ON orow.realm_id = r.id AND orow.priority = p.priority
		WHERE r.is_active = true
		ORDER BY r.id, p.priority`,
		Tables.Realms, Tables.OverdueReminderSettings)

	rows, err := r.db.Query(ctx, query,
		int(defaults.Low/time.Minute),
		int(defaults.Medium/time.Minute),
		int(defaults.High/time.Minute),
		int(defaults.Urgent/time.Minute),
		models.OverdueReminderDefaultTitle,
		defaults.EscalationAfterDays(models.PriorityLow),
		defaults.EscalationAfterDays(models.PriorityMedium),
		defaults.EscalationAfterDays(models.PriorityHigh),
		defaults.EscalationAfterDays(models.PriorityUrgent),
		defaults.EscalationDays,
	)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to list effective overdue reminders: %w", err))
	}
	defer rows.Close()

	data := []*models.OverdueReminderRule{}
	for rows.Next() {
		item := &models.OverdueReminderRule{}
		var intervalMinutes int
		if err := rows.Scan(&item.RealmID, &item.Priority, &item.Enabled, &intervalMinutes, &item.Title, &item.EscalationAfterDays, &item.EscalationDays); err != nil {
			return nil, MapError(fmt.Errorf("scan row error: %w", err))
		}
		item.Interval = time.Duration(intervalMinutes) * time.Minute
		data = append(data, item)
	}
	if err := rows.Err(); err != nil {
		return nil, MapError(fmt.Errorf("rows iteration error: %w", err))
	}

	return data, nil
}
