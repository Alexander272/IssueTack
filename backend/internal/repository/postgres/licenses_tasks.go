package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// ===== Настройки авто-задачи на продление (на реалм) =====

func (r *LicenseRepo) GetTaskSettings(ctx context.Context, realmID uuid.UUID) (*models.LicenseTaskSettings, error) {
	query := fmt.Sprintf(`SELECT s.realm_id, s.enabled, s.days_before, s.category_id,
			COALESCE(c.name, '') AS category_name, s.priority, s.title, s.description, s.skip_auto_renew,
			s.created_by, s.updated_at
		FROM %s s
		LEFT JOIN %s c ON c.id = s.category_id
		WHERE s.realm_id = $1`, Tables.LicenseTaskSettings, Tables.Categories)

	s := &models.LicenseTaskSettings{}
	err := r.db.QueryRow(ctx, query, realmID).Scan(
		&s.RealmID, &s.Enabled, &s.DaysBefore, &s.CategoryID,
		&s.CategoryName, &s.Priority, &s.Title, &s.Description, &s.SkipAutoRenew,
		&s.CreatedBy, &s.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	s.Configured = true
	return s, nil
}

func (r *LicenseRepo) UpsertTaskSettings(ctx context.Context, tx Tx, settings *models.LicenseTaskSettings) error {
	query := fmt.Sprintf(`INSERT INTO %s (realm_id, enabled, days_before, category_id, priority, title, description, skip_auto_renew, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (realm_id) DO UPDATE SET enabled = EXCLUDED.enabled, days_before = EXCLUDED.days_before,
			category_id = EXCLUDED.category_id, priority = EXCLUDED.priority, title = EXCLUDED.title,
			description = EXCLUDED.description, skip_auto_renew = EXCLUDED.skip_auto_renew, updated_at = NOW()`,
		Tables.LicenseTaskSettings)
	_, err := r.getExec(tx).Exec(ctx, query,
		settings.RealmID, settings.Enabled, settings.DaysBefore, settings.CategoryID,
		settings.Priority, settings.Title, settings.Description, settings.SkipAutoRenew, settings.CreatedBy)
	if err != nil {
		return MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	return nil
}

// ===== Кандидаты авто-задачи и дедуп =====

// GetExpiringLicenses возвращает лицензии, попавшие в окно своих настроек:
// expires_at не позже today + days_before и не раньше today - days_before
// (грейс для уже истёкших: задача «лицензия истекла» ещё нужна), авто-цикл на
// эту дату не потреблён и открытой задачи продления по лицензии нет.
// Настройки подтягиваются JOIN'ом и кладутся в LicenseExpiring.Settings.
func (r *LicenseRepo) GetExpiringLicenses(ctx context.Context) ([]*models.LicenseExpiring, error) {
	query := fmt.Sprintf(`SELECT l.id, l.realm_id, l.name, l.vendor, l.expires_at, l.site_id,
			COALESCE(s.name, '') AS site_name, l.total_seats,
			COALESCE((SELECT SUM(a.seats) FROM %s a WHERE a.license_id = l.id AND a.returned_at IS NULL), 0) AS used_seats,
			st.realm_id, st.enabled, st.days_before, st.category_id, COALESCE(c.name, '') AS category_name,
			st.priority, st.title, st.description, st.skip_auto_renew, st.created_by, st.updated_at
		FROM %s l
		JOIN %s st ON st.realm_id = l.realm_id AND st.enabled AND st.category_id IS NOT NULL
		LEFT JOIN %s c ON c.id = st.category_id
		LEFT JOIN %s s ON s.id = l.site_id
		WHERE l.expires_at IS NOT NULL
			AND NOT l.is_defective
			AND l.renewal_task_enabled
			AND NOT (st.skip_auto_renew AND l.auto_renew)
			AND l.expires_at <= CURRENT_DATE + st.days_before
			AND l.expires_at >= CURRENT_DATE - st.days_before
			AND NOT EXISTS (
				SELECT 1 FROM %s rt
				WHERE rt.license_id = l.id AND rt.source = 'auto' AND rt.expires_at = l.expires_at)
			AND NOT EXISTS (
				SELECT 1 FROM %s ort
				JOIN %s t ON t.id = ort.ticket_id
				WHERE ort.license_id = l.id AND t.status NOT IN ('closed', 'cancelled'))
		ORDER BY l.expires_at ASC`,
		Tables.LicenseAssignments, Tables.Licenses, Tables.LicenseTaskSettings, Tables.Categories,
		Tables.Sites, Tables.LicenseRenewalTasks, Tables.LicenseRenewalTasks, Tables.Tickets)

	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	defer rows.Close()

	data := []*models.LicenseExpiring{}
	for rows.Next() {
		item := &models.LicenseExpiring{Settings: &models.LicenseTaskSettings{}}
		var categoryID *uuid.UUID
		if err := rows.Scan(
			&item.LicenseID, &item.RealmID, &item.Name, &item.Vendor, &item.ExpiresAt, &item.SiteID,
			&item.SiteName, &item.TotalSeats, &item.UsedSeats,
			&item.Settings.RealmID, &item.Settings.Enabled, &item.Settings.DaysBefore, &categoryID,
			&item.Settings.CategoryName, &item.Settings.Priority, &item.Settings.Title, &item.Settings.Description,
			&item.Settings.SkipAutoRenew, &item.Settings.CreatedBy, &item.Settings.UpdatedAt,
		); err != nil {
			return nil, MapError(fmt.Errorf("scan row error: %w", err))
		}
		item.Settings.CategoryID = categoryID
		item.Settings.Configured = true
		data = append(data, item)
	}
	if err := rows.Err(); err != nil {
		return nil, MapError(fmt.Errorf("rows iteration error: %w", err))
	}
	return data, nil
}

func (r *LicenseRepo) HasAutoRenewalTask(ctx context.Context, licenseID uuid.UUID, expiresAt string) (bool, error) {
	var ok bool
	err := r.db.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS(
		SELECT 1 FROM %s WHERE license_id = $1 AND source = 'auto' AND expires_at = $2::date)`,
		Tables.LicenseRenewalTasks), licenseID, expiresAt).Scan(&ok)
	if err != nil {
		return false, MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	return ok, nil
}

// HasOpenRenewalTask: открытая задача — заявка не в closed/cancelled
// (resolved блокирует ручной повтор: работа принята, заявка ещё живёт).
func (r *LicenseRepo) HasOpenRenewalTask(ctx context.Context, licenseID uuid.UUID) (bool, error) {
	var ok bool
	err := r.db.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS(
		SELECT 1 FROM %s rt JOIN %s t ON t.id = rt.ticket_id
		WHERE rt.license_id = $1 AND t.status NOT IN ('closed', 'cancelled'))`,
		Tables.LicenseRenewalTasks, Tables.Tickets), licenseID).Scan(&ok)
	if err != nil {
		return false, MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	return ok, nil
}

// ===== Журнал задач на продление =====

func (r *LicenseRepo) CreateRenewalTask(ctx context.Context, tx Tx, task *models.LicenseRenewalTask) (bool, error) {
	if task.ID == uuid.Nil {
		task.ID = uuid.New()
	}
	var query string
	if task.Source == models.LicenseRenewalAuto {
		// Частичный уникальный индекс uq_license_renewal_auto_cycle: гонка
		// двух прогонов разрешается в пользу одного.
		query = fmt.Sprintf(`INSERT INTO %s (id, realm_id, license_id, expires_at, ticket_id, source, created_by)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			ON CONFLICT (license_id, expires_at) WHERE source = 'auto' DO NOTHING`,
			Tables.LicenseRenewalTasks)
	} else {
		query = fmt.Sprintf(`INSERT INTO %s (id, realm_id, license_id, expires_at, ticket_id, source, created_by)
			VALUES ($1, $2, $3, $4, $5, $6, $7)`, Tables.LicenseRenewalTasks)
	}
	res, err := r.getExec(tx).Exec(ctx, query,
		task.ID, task.RealmID, task.LicenseID, task.ExpiresAt, task.TicketID, task.Source, task.CreatedBy)
	if err != nil {
		return false, MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	return res.RowsAffected() > 0, nil
}

func (r *LicenseRepo) SetRenewalTaskTicket(ctx context.Context, tx Tx, id, ticketID uuid.UUID) error {
	_, err := r.getExec(tx).Exec(ctx, fmt.Sprintf(`UPDATE %s SET ticket_id = $2 WHERE id = $1`, Tables.LicenseRenewalTasks), id, ticketID)
	if err != nil {
		return MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	return nil
}

func (r *LicenseRepo) DeleteRenewalTask(ctx context.Context, tx Tx, id uuid.UUID) error {
	_, err := r.getExec(tx).Exec(ctx, fmt.Sprintf(`DELETE FROM %s WHERE id = $1`, Tables.LicenseRenewalTasks), id)
	if err != nil {
		return MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	return nil
}

func (r *LicenseRepo) GetRenewalTasks(ctx context.Context, realmID, licenseID uuid.UUID) ([]*models.LicenseRenewalTask, error) {
	query := fmt.Sprintf(`SELECT rt.id, rt.realm_id, rt.license_id, rt.expires_at::text,
			rt.ticket_id, t.ticket_number, COALESCE(t.title, '') AS ticket_title, COALESCE(t.status::text, '') AS ticket_status,
			rt.source, rt.created_by, rt.created_at,
			%s AS ticket_assignee_name, COALESCE(g.name, '') AS ticket_group_name, t.due_date AS ticket_due_date
		FROM %s rt
		LEFT JOIN %s t ON t.id = rt.ticket_id
		LEFT JOIN %s ua ON ua.id = t.assignee_id
		LEFT JOIN %s g ON g.id = t.group_id
		WHERE rt.license_id = $1 AND rt.realm_id = $2
		ORDER BY rt.created_at DESC`, fullNameSQL("ua"), Tables.LicenseRenewalTasks, Tables.Tickets, Tables.Users, Tables.Groups)

	rows, err := r.db.Query(ctx, query, licenseID, realmID)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	defer rows.Close()

	data := []*models.LicenseRenewalTask{}
	for rows.Next() {
		task := &models.LicenseRenewalTask{}
		var assigneeName, groupName *string
		var dueDate *time.Time
		if err := rows.Scan(&task.ID, &task.RealmID, &task.LicenseID, &task.ExpiresAt,
			&task.TicketID, &task.TicketNumber, &task.TicketTitle, &task.TicketStatus,
			&task.Source, &task.CreatedBy, &task.CreatedAt,
			&assigneeName, &groupName, &dueDate); err != nil {
			return nil, MapError(fmt.Errorf("scan row error: %w", err))
		}
		if assigneeName != nil {
			task.TicketAssigneeName = *assigneeName
		}
		if groupName != nil {
			task.TicketGroupName = *groupName
		}
		task.TicketDueDate = dueDate
		data = append(data, task)
	}
	if err := rows.Err(); err != nil {
		return nil, MapError(fmt.Errorf("rows iteration error: %w", err))
	}
	return data, nil
}
