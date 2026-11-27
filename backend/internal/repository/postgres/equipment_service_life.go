package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// GetExpiringServiceLife возвращает единицы, у которых срок эксплуатации истекает
// не позже before. Списанное оборудование исключается.
func (r *EquipmentRepo) GetExpiringServiceLife(ctx context.Context, before time.Time) ([]*models.EquipmentServiceLifeExpiry, error) {
	query := fmt.Sprintf(`
		SELECT e.id, e.realm_id, e.name,
			COALESCE(et.name, '') AS type_name,
			e.inventory_number, e.service_life_until,
			e.holder_user_id, e.holder_name, e.site_id,
			COALESCE(s.name, '') AS site_name,
			e.created_by
		FROM %s e
		LEFT JOIN %s et ON et.id = e.type_id
		LEFT JOIN %s s ON s.id = e.site_id
		WHERE e.service_life_until IS NOT NULL
			AND e.service_life_until <= $1
			AND e.status <> $2
		ORDER BY e.service_life_until`,
		Tables.Equipment, Tables.EquipmentTypes, Tables.Sites)

	rows, err := r.db.Query(ctx, query, before, models.EquipmentStatusWrittenOff)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to query expiring service life equipment: %w", err))
	}
	defer rows.Close()

	data := []*models.EquipmentServiceLifeExpiry{}
	for rows.Next() {
		item := &models.EquipmentServiceLifeExpiry{}
		if err := rows.Scan(
			&item.EquipmentID, &item.RealmID, &item.Name, &item.TypeName,
			&item.InventoryNumber, &item.ServiceLifeUntil,
			&item.HolderUserID, &item.HolderName, &item.SiteID,
			&item.SiteName, &item.CreatedBy,
		); err != nil {
			return nil, MapError(fmt.Errorf("failed to scan expiring service life equipment: %w", err))
		}
		data = append(data, item)
	}
	return data, rows.Err()
}

// CanSendEquipmentReminder атомарно проверяет и фиксирует факт периодического
// напоминания по оборудованию. Аналог CanSendReminder для заявок.
func (r *EquipmentRepo) CanSendEquipmentReminder(ctx context.Context, equipmentID uuid.UUID, event string, minInterval time.Duration) (bool, error) {
	cutoff := time.Now().Add(-minInterval)
	query := fmt.Sprintf(`
		INSERT INTO %s (equipment_id, event, sent_at)
		VALUES ($1, $2, NOW())
		ON CONFLICT (equipment_id, event) DO UPDATE
		SET sent_at = NOW()
		WHERE equipment_reminder_last_sent.sent_at < $3
		RETURNING TRUE`, Tables.EquipmentReminderLastSent)

	var ok bool
	err := r.db.QueryRow(ctx, query, equipmentID, event, cutoff).Scan(&ok)
	if err == pgx.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, MapError(fmt.Errorf("failed to upsert equipment reminder: %w", err))
	}
	return true, nil
}
