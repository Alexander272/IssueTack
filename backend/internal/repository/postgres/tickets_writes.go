package postgres

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
)

func (r *TicketRepo) Create(ctx context.Context, tx Tx, dto *models.TicketDTO) error {
	id := uuid.New()
	dto.ID = &id

	numberQuery := fmt.Sprintf(`INSERT INTO %s (realm_id, last_number) VALUES ($1, 1)
		ON CONFLICT (realm_id) DO UPDATE SET last_number = %s.last_number + 1
		RETURNING last_number`,
		Tables.TicketCounters, Tables.TicketCounters,
	)

	var ticketNumber int
	if err := r.getExec(tx).QueryRow(ctx, numberQuery, dto.RealmID).Scan(&ticketNumber); err != nil {
		return MapError(fmt.Errorf("failed to get next ticket number: %w", err))
	}
	dto.TicketNumber = ticketNumber

	query := fmt.Sprintf(`INSERT INTO %s (id, title, description, status, priority, site_id, category_id,
		category_modifier_id, creator_id, owner_id, group_id, assignee_id, manager_id, due_date, ticket_number, realm_id, owner_muted, equipment_id, license_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19)`,
		Tables.Tickets,
	)

	var siteID, categoryID any
	if dto.SiteID != uuid.Nil {
		siteID = dto.SiteID
	}
	if dto.CategoryID != uuid.Nil {
		categoryID = dto.CategoryID
	}

	_, err := r.getExec(tx).Exec(
		ctx, query, dto.ID, dto.Title, dto.Description, dto.Status, dto.Priority, siteID, categoryID,
		dto.CategoryModifierID, dto.CreatorID, dto.OwnerID, dto.GroupID, dto.AssigneeID, dto.ManagerID, dto.DueDate, ticketNumber, dto.RealmID, dto.OwnerMuted, dto.EquipmentID, dto.LicenseID,
	)
	if err != nil {
		return MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	return nil
}

func (r *TicketRepo) Update(ctx context.Context, tx Tx, dto *models.TicketDTO) error {
	sets := make([]string, 0, 12)
	args := []any{dto.ID}
	n := 1

	add := func(jsonKey, column string, value any) {
		if !dto.HasField(jsonKey) {
			return
		}
		n++
		sets = append(sets, fmt.Sprintf("%s=$%d", column, n))
		args = append(args, value)
	}

	add("title", "title", dto.Title)
	add("description", "description", dto.Description)
	add("status", "status", dto.Status)
	add("priority", "priority", dto.Priority)
	add("siteId", "site_id", dto.SiteID)
	add("categoryId", "category_id", dto.CategoryID)
	add("categoryModifierId", "category_modifier_id", dto.CategoryModifierID)
	add("groupId", "group_id", dto.GroupID)
	add("assigneeId", "assignee_id", dto.AssigneeID)
	add("managerId", "manager_id", dto.ManagerID)
	add("ownerId", "owner_id", dto.OwnerID)
	add("ownerMuted", "owner_muted", dto.OwnerMuted)
	add("dueDate", "due_date", dto.DueDate)
	add("closedAt", "closed_at", dto.ClosedAt)
	add("resolvedAt", "resolved_at", dto.ResolvedAt)
	add("equipmentId", "equipment_id", dto.EquipmentID)
	add("licenseId", "license_id", dto.LicenseID)

	if len(sets) == 0 {
		return nil
	}

	query := fmt.Sprintf(`UPDATE %s SET %s, updated_at=NOW() WHERE id=$1`,
		Tables.Tickets, strings.Join(sets, ", "),
	)

	_, err := r.getExec(tx).Exec(ctx, query, args...)
	if err != nil {
		return MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	return nil
}

func (r *TicketRepo) Delete(ctx context.Context, tx Tx, dto *models.DeleteTicketDTO) error {
	query := fmt.Sprintf(`DELETE FROM %s WHERE id = $1`, Tables.Tickets)

	_, err := r.getExec(tx).Exec(ctx, query, dto.ID)
	if err != nil {
		return MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	return nil
}

// CloseResolved закрывает «зависшие» resolved-заявки и возвращает их идентификаторы:
// по ним сервис в той же транзакции снимает temporary-пины. Список id нужен именно
// транзакции, а не вызывающему: без него очистку пришлось бы делать отдельным запросом.
func (r *TicketRepo) CloseResolved(ctx context.Context, tx Tx, cutoff time.Time) ([]uuid.UUID, error) {
	query := fmt.Sprintf(`UPDATE %s SET status='closed', closed_at=COALESCE(closed_at, NOW()), updated_at=NOW()
		WHERE status='resolved' AND resolved_at IS NOT NULL AND resolved_at <= $1
		RETURNING id`, Tables.Tickets)

	rows, err := r.getExec(tx).Query(ctx, query, cutoff)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to auto-close resolved tickets: %w", err))
	}
	defer rows.Close()

	ids := []uuid.UUID{}
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, MapError(fmt.Errorf("scan closed ticket id: %w", err))
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, MapError(fmt.Errorf("rows iteration error: %w", err))
	}
	return ids, nil
}
