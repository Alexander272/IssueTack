package postgres

import (
	"context"
	"fmt"
	"strings"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
)

// GetStatisticsByStatus возвращает распределение видимых заявок по статусу за
// период по created_at (заявки, созданные в окне, по их текущему статусу).
func (r *StatisticsRepo) GetStatisticsByStatus(ctx context.Context, q models.StatisticsQuery) ([]*models.StatusBucket, error) {
	from, to := q.Filter.From, q.Filter.To
	w := &whereBuilder{}
	w.statisticsWhere(q)
	w.add(w.statisticsDuplicateExcluded(to))
	fromPh, toPh := w.rangeArgs(from, to)

	query := fmt.Sprintf(`SELECT t.status, COUNT(*) AS count
		FROM %s t
		WHERE %s AND t.created_at >= %s AND t.created_at < %s
		GROUP BY t.status
		ORDER BY t.status`,
		Tables.Tickets, strings.Join(w.clauses, " AND "), fromPh, toPh,
	)

	rows, err := r.db.Query(ctx, query, w.args...)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	defer rows.Close()

	data := []*models.StatusBucket{}
	for rows.Next() {
		bucket := &models.StatusBucket{}
		if err := rows.Scan(&bucket.Status, &bucket.Count); err != nil {
			return nil, MapError(fmt.Errorf("scan row error: %w", err))
		}
		data = append(data, bucket)
	}
	if err := rows.Err(); err != nil {
		return nil, MapError(fmt.Errorf("rows iteration error: %w", err))
	}
	return data, nil
}

// statisticsDimension описывает разрез агрегата: JOIN и колонки группировки.
type statisticsDimension struct {
	join  string
	id    string
	name  string
	group string
}

var statisticsDimensions = map[string]statisticsDimension{
	"category": {
		join:  fmt.Sprintf("LEFT JOIN %s c ON t.category_id = c.id", Tables.Categories),
		id:    "COALESCE(c.id::text, '')",
		name:  "COALESCE(c.name, 'Без категории')",
		group: "c.id, c.name",
	},
	"group": {
		join:  fmt.Sprintf("LEFT JOIN %s g ON t.group_id = g.id", Tables.Groups),
		id:    "COALESCE(g.id::text, '')",
		name:  "COALESCE(g.name, 'Без группы')",
		group: "g.id, g.name",
	},
	"site": {
		join:  fmt.Sprintf("LEFT JOIN %s s ON t.site_id = s.id", Tables.Sites),
		id:    "COALESCE(s.id::text, '')",
		name:  "COALESCE(s.name, 'Без площадки')",
		group: "s.id, s.name",
	},
}

// GetStatisticsByDimension возвращает разрез видимых заявок, созданных за период,
// по измерению (category|group|site), отсортированный по убыванию количества.
func (r *StatisticsRepo) GetStatisticsByDimension(ctx context.Context, q models.StatisticsQuery) ([]*models.StatisticsBucket, error) {
	d, ok := statisticsDimensions[q.Dim]
	if !ok {
		return nil, fmt.Errorf("unknown statistics dimension: %q", q.Dim)
	}

	from, to := q.Filter.From, q.Filter.To
	w := &whereBuilder{}
	w.statisticsWhere(q)
	w.add(w.statisticsDuplicateExcluded(to))
	fromPh, toPh := w.rangeArgs(from, to)

	limit := q.Limit
	if limit <= 0 {
		limit = 20
	}
	w.idx++
	limitPh := fmt.Sprintf("$%d", w.idx)
	w.args = append(w.args, limit)

	query := fmt.Sprintf(`SELECT %s AS id, %s AS name, COUNT(*) AS count
		FROM %s t
		%s
		WHERE %s AND t.created_at >= %s AND t.created_at < %s
		GROUP BY %s
		ORDER BY count DESC, name ASC
		LIMIT %s`,
		d.id, d.name, Tables.Tickets, d.join, strings.Join(w.clauses, " AND "), fromPh, toPh, d.group, limitPh,
	)

	rows, err := r.db.Query(ctx, query, w.args...)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	defer rows.Close()

	data := []*models.StatisticsBucket{}
	for rows.Next() {
		bucket := &models.StatisticsBucket{}
		var idStr string
		if err := rows.Scan(&idStr, &bucket.Name, &bucket.Count); err != nil {
			return nil, MapError(fmt.Errorf("scan row error: %w", err))
		}
		if id, err := uuid.Parse(idStr); err == nil {
			bucket.ID = id
		}
		data = append(data, bucket)
	}
	if err := rows.Err(); err != nil {
		return nil, MapError(fmt.Errorf("rows iteration error: %w", err))
	}
	return data, nil
}
