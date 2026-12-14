package postgres

import (
	"context"
	"fmt"
	"strings"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
)

// GetStatisticsAgeBuckets — возраст активных заявок корзинами (снимок на
// сейчас): период фильтра сознательно не применяется (иначе старшая корзина
// обрезалась бы длиной окна), срез доступа и уточнения фильтра — как везде.
// Дубли исключены: дубль — не отдельная работа.
func (r *StatisticsRepo) GetStatisticsAgeBuckets(ctx context.Context, q models.StatisticsQuery) ([]*models.StatisticsAgeBucket, error) {
	w := &whereBuilder{}
	w.statisticsWhere(q)

	query := fmt.Sprintf(`SELECT
			COUNT(*) FILTER (WHERE t.created_at >= now() - interval '3 days'),
			COUNT(*) FILTER (WHERE t.created_at < now() - interval '3 days' AND t.created_at >= now() - interval '7 days'),
			COUNT(*) FILTER (WHERE t.created_at < now() - interval '7 days' AND t.created_at >= now() - interval '14 days'),
			COUNT(*) FILTER (WHERE t.created_at < now() - interval '14 days')
		FROM %s t
		WHERE %s AND t.status NOT IN ('resolved', 'closed', 'cancelled') AND t.duplicate_of IS NULL`,
		Tables.Tickets, strings.Join(w.clauses, " AND "),
	)

	var age03, age47, age814, age14Plus int
	if err := r.db.QueryRow(ctx, query, w.args...).Scan(&age03, &age47, &age814, &age14Plus); err != nil {
		return nil, MapError(fmt.Errorf("failed to execute query: %w", err))
	}

	return []*models.StatisticsAgeBucket{
		{Key: models.StatisticsAgeBucket03, Label: "0–3 дня", Count: age03},
		{Key: models.StatisticsAgeBucket47, Label: "4–7 дней", Count: age47},
		{Key: models.StatisticsAgeBucket814, Label: "8–14 дней", Count: age814},
		{Key: models.StatisticsAgeBucket14P, Label: ">14 дней", Count: age14Plus},
	}, nil
}

// GetStatisticsFirstResponse — среднее/медиана времени первой реакции по
// заявкам периода: от created_at до первого перехода из «Новой» в работу
// (in_progress/pending/on_hold/resolved) в журнале активности. Переход в
// cancelled реакцией не считается (отмена владельцем — не работа исполнителя).
func (r *StatisticsRepo) GetStatisticsFirstResponse(ctx context.Context, q models.StatisticsQuery) (*models.StatisticsFirstResponse, error) {
	from, to := q.Filter.From, q.Filter.To
	w := &whereBuilder{}
	w.statisticsWhere(q)
	w.add(w.statisticsDuplicateExcluded(to))
	fromPh, toPh := w.rangeArgs(from, to)

	query := fmt.Sprintf(`WITH first_response AS (
			SELECT al.entity_id AS ticket_id, MIN(al.created_at) AS responded_at
			FROM %s al
			WHERE al.entity_type = 'ticket' AND al.action = 'updated'
				AND al.old_value->>'status_changed' = 'open'
				AND al.new_value->>'status_changed' IN ('in_progress', 'pending', 'on_hold', 'resolved')
			GROUP BY al.entity_id
		)
		SELECT
			COALESCE(AVG(EXTRACT(EPOCH FROM (fr.responded_at - t.created_at)) / 3600), 0),
			COALESCE(percentile_cont(0.5) WITHIN GROUP (ORDER BY EXTRACT(EPOCH FROM (fr.responded_at - t.created_at)) / 3600), 0),
			COUNT(fr.ticket_id),
			COUNT(*) FILTER (WHERE fr.ticket_id IS NULL AND t.status NOT IN ('resolved', 'closed', 'cancelled'))
		FROM %s t
		LEFT JOIN first_response fr ON fr.ticket_id = t.id
		WHERE %s AND t.created_at >= %s AND t.created_at < %s`,
		Tables.ActivityLog, Tables.Tickets, strings.Join(w.clauses, " AND "), fromPh, toPh,
	)

	resp := &models.StatisticsFirstResponse{}
	if err := r.db.QueryRow(ctx, query, w.args...).Scan(&resp.AvgHours, &resp.MedianHours, &resp.Responded, &resp.UnrespondedActive); err != nil {
		return nil, MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	return resp, nil
}
