package postgres

import (
	"context"
	"fmt"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
)

// CountNotClosedByGroup возвращает количество незакрытых заявок в группе.
func (r *TicketRepo) CountNotClosedByGroup(ctx context.Context, groupID uuid.UUID) (int, error) {
	query := fmt.Sprintf(`SELECT COUNT(*) FROM %s
		WHERE group_id = $1 AND status NOT IN ('closed', 'cancelled')`, Tables.Tickets)

	var count int
	if err := r.db.QueryRow(ctx, query, groupID).Scan(&count); err != nil {
		return 0, MapError(fmt.Errorf("failed to count not closed tickets by group: %w", err))
	}
	return count, nil
}

// CountNotClosedByCategory возвращает количество незакрытых заявок в категории.
func (r *TicketRepo) CountNotClosedByCategory(ctx context.Context, categoryID uuid.UUID) (int, error) {
	query := fmt.Sprintf(`SELECT COUNT(*) FROM %s
		WHERE category_id = $1 AND status NOT IN ('closed', 'cancelled')`, Tables.Tickets)

	var count int
	if err := r.db.QueryRow(ctx, query, categoryID).Scan(&count); err != nil {
		return 0, MapError(fmt.Errorf("failed to count not closed tickets by category: %w", err))
	}
	return count, nil
}

// GetNotifiers возвращает только явный список «Уведомлять» заявки. Наблюдатели
// дублей лежат в отдельной таблице и сюда не попадают: этот список редактируется
// формой и полностью перезаписывается SyncNotifiers.
func (r *TicketRepo) GetNotifiers(ctx context.Context, ticketID uuid.UUID) ([]models.UserShort, error) {
	query := fmt.Sprintf(`SELECT u.id, u.username, u.first_name, u.last_name, u.internal_number
		FROM %s tn
		JOIN %s u ON u.id = tn.user_id
		WHERE tn.ticket_id = $1
		ORDER BY tn.created_at ASC, u.last_name ASC, u.first_name ASC`,
		Tables.TicketNotifiers, Tables.Users,
	)
	return r.queryNotifiers(ctx, query, ticketID)
}

// GetDuplicateNotifiers возвращает неявных наблюдателей: авторов и заказчиков
// дублей этой заявки. Один пользователь может быть наблюдателем нескольких
// дублей — в выдаче он остаётся одной строкой.
func (r *TicketRepo) GetDuplicateNotifiers(ctx context.Context, ticketID uuid.UUID) ([]models.UserShort, error) {
	query := fmt.Sprintf(`SELECT u.id, u.username, u.first_name, u.last_name, u.internal_number
		FROM (
			SELECT user_id, MIN(created_at) AS created_at FROM %s
			WHERE primary_ticket_id = $1 GROUP BY user_id
		) dtn
		JOIN %s u ON u.id = dtn.user_id
		ORDER BY dtn.created_at ASC, u.last_name ASC, u.first_name ASC`,
		Tables.TicketDuplicateNotifiers, Tables.Users,
	)
	return r.queryNotifiers(ctx, query, ticketID)
}

func (r *TicketRepo) queryNotifiers(ctx context.Context, query string, args ...any) ([]models.UserShort, error) {
	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to get ticket notifiers: %w", err))
	}
	defer rows.Close()

	notifiers := []models.UserShort{}
	for rows.Next() {
		var u models.UserShort
		if err := rows.Scan(&u.ID, &u.Username, &u.FirstName, &u.LastName, &u.InternalNumber); err != nil {
			return nil, MapError(fmt.Errorf("failed to scan ticket notifier: %w", err))
		}
		notifiers = append(notifiers, u)
	}
	if err := rows.Err(); err != nil {
		return nil, MapError(fmt.Errorf("ticket notifiers rows error: %w", err))
	}
	return notifiers, nil
}

// SyncNotifiers полностью заменяет список «Уведомлять» заявки переданным набором
// пользователей. Пустой список очищает наблюдателей. Дубликаты игнорируются.
func (r *TicketRepo) SyncNotifiers(ctx context.Context, tx Tx, ticketID uuid.UUID, actorID uuid.UUID, userIDs []uuid.UUID) error {
	exec := r.getExec(tx)

	delQuery := fmt.Sprintf(`DELETE FROM %s WHERE ticket_id = $1`, Tables.TicketNotifiers)
	if _, err := exec.Exec(ctx, delQuery, ticketID); err != nil {
		return MapError(fmt.Errorf("failed to clear ticket notifiers: %w", err))
	}
	if len(userIDs) == 0 {
		return nil
	}

	// Дедупликация и отсев nil-uuid на стороне приложения, чтобы не плодить
	// лишние конфликты/ошибки в БД.
	seen := make(map[uuid.UUID]struct{}, len(userIDs))
	uniq := make([]uuid.UUID, 0, len(userIDs))
	for _, id := range userIDs {
		if id == uuid.Nil {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		uniq = append(uniq, id)
	}
	if len(uniq) == 0 {
		return nil
	}

	query := fmt.Sprintf(`INSERT INTO %s (ticket_id, user_id, added_by)
		SELECT $1, uid, $2 FROM UNNEST($3::uuid[]) AS uid
		ON CONFLICT (ticket_id, user_id) DO NOTHING`, Tables.TicketNotifiers)

	if _, err := exec.Exec(ctx, query, ticketID, actorID, uniq); err != nil {
		return MapError(fmt.Errorf("failed to insert ticket notifiers: %w", err))
	}
	return nil
}

// IsNotifier сообщает, состоит ли пользователь в списке «Уведомлять» заявки
// (включая наблюдателей дублей этой заявки).
func (r *TicketRepo) IsNotifier(ctx context.Context, ticketID, userID uuid.UUID) (bool, error) {
	query := fmt.Sprintf(`SELECT EXISTS(
			SELECT 1 FROM %s WHERE ticket_id = $1 AND user_id = $2
			UNION ALL
			SELECT 1 FROM %s WHERE primary_ticket_id = $1 AND user_id = $2)`,
		Tables.TicketNotifiers, Tables.TicketDuplicateNotifiers)

	var exists bool
	if err := r.db.QueryRow(ctx, query, ticketID, userID).Scan(&exists); err != nil {
		return false, MapError(fmt.Errorf("failed to check ticket notifier: %w", err))
	}
	return exists, nil
}
