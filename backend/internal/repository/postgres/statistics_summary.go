package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/jackc/pgx/v5"
)

// GetStatisticsSummary возвращает агрегаты верхнего уровня по видимым заявкам.
// Периодные метрики (Total, Resolved) считаются за [from, to), а TotalPrev и
// ResolvedPrev — за предыдущее окно той же длины, чтобы клиент мог показать дельту.
func (r *StatisticsRepo) GetStatisticsSummary(ctx context.Context, q models.StatisticsQuery) (*models.StatisticsSummary, error) {
	from, to := q.Filter.From, q.Filter.To
	w := &whereBuilder{}
	w.statisticsWhere(q)
	fromPh, toPh := w.rangeArgs(from, to)

	span := to.Sub(from)
	prevFromPh, prevToPh := w.rangeArgs(from.Add(-span), from)

	// Метрики текущего окна смотрят на его конец, предыдущего — на его конец
	// (начало текущего). Один дубль по-разному учитывается в двух окнах.
	dupCurrent := w.statisticsDuplicateExcluded(to)
	dupPrev := w.statisticsDuplicateExcluded(from)

	// Один проход по видимым заявкам: LEFT JOIN LATERAL считает подзадачи только
	// для попавших в выборку тикетов (индекс subtasks(ticket_id)), а условные
	// агрегаты дают и число карточек, и цифры блока «подзадачи» для каждой из них.
	activeCond := "t.status IN ('open', 'in_progress', 'pending', 'on_hold') AND " + dupCurrent
	overdueCond := "t.due_date IS NOT NULL AND t.due_date < NOW() AND t.status NOT IN ('closed', 'cancelled', 'resolved') AND " + dupCurrent
	createdInPeriod := fmt.Sprintf("t.created_at >= %s AND t.created_at < %s AND %s", fromPh, toPh, dupCurrent)
	resolvedInPeriod := fmt.Sprintf("t.resolved_at >= %s AND t.resolved_at < %s AND %s", fromPh, toPh, dupCurrent)
	// Отмена — тоже отток из очереди, но только если заявка не проходила через
	// resolved: у отменённой после решения resolved_at заполнен, и она уже
	// посчитана в resolvedInPeriod (иначе вычиталась бы дважды).
	cancelledInPeriod := fmt.Sprintf(
		"t.status = 'cancelled' AND t.resolved_at IS NULL AND t.closed_at >= %s AND t.closed_at < %s AND %s",
		fromPh, toPh, dupCurrent,
	)
	createdInPrev := fmt.Sprintf("t.created_at >= %s AND t.created_at < %s AND %s", prevFromPh, prevToPh, dupPrev)
	resolvedInPrev := fmt.Sprintf("t.resolved_at >= %s AND t.resolved_at < %s AND %s", prevFromPh, prevToPh, dupPrev)

	query := fmt.Sprintf(`SELECT
			COUNT(*) FILTER (WHERE %[1]s),
			COUNT(*) FILTER (WHERE %[2]s),
			COUNT(*) FILTER (WHERE %[3]s),
			COUNT(*) FILTER (WHERE %[4]s),
			COUNT(*) FILTER (WHERE %[5]s),
			COUNT(*) FILTER (WHERE %[6]s),
			COUNT(*) FILTER (WHERE %[7]s),
			COUNT(*) FILTER (WHERE sc.cnt > 0 AND %[1]s),
			COALESCE(SUM(sc.cnt) FILTER (WHERE %[1]s), 0)::bigint,
			COUNT(*) FILTER (WHERE sc.cnt > 0 AND %[2]s),
			COALESCE(SUM(sc.cnt) FILTER (WHERE %[2]s), 0)::bigint,
			COUNT(*) FILTER (WHERE sc.cnt > 0 AND %[3]s),
			COALESCE(SUM(sc.cnt) FILTER (WHERE %[3]s), 0)::bigint,
			COUNT(*) FILTER (WHERE sc.cnt > 0 AND %[4]s),
			COALESCE(SUM(sc.cnt) FILTER (WHERE %[4]s), 0)::bigint
		FROM %[8]s t
		CROSS JOIN LATERAL (SELECT COUNT(*) AS cnt FROM %[9]s st WHERE st.ticket_id = t.id) sc
		WHERE %[10]s`,
		createdInPeriod, activeCond, overdueCond, resolvedInPeriod, cancelledInPeriod,
		createdInPrev, resolvedInPrev,
		Tables.Tickets, Tables.Subtasks,
		strings.Join(w.clauses, " AND "),
	)

	summary := &models.StatisticsSummary{}
	if err := r.db.QueryRow(ctx, query, w.args...).Scan(
		&summary.Total, &summary.Active, &summary.Overdue, &summary.Resolved,
		&summary.Cancelled, &summary.TotalPrev, &summary.ResolvedPrev,
		&summary.Subtasks.Total.WithSubtasks, &summary.Subtasks.Total.TotalSubtasks,
		&summary.Subtasks.Active.WithSubtasks, &summary.Subtasks.Active.TotalSubtasks,
		&summary.Subtasks.Overdue.WithSubtasks, &summary.Subtasks.Overdue.TotalSubtasks,
		&summary.Subtasks.Resolved.WithSubtasks, &summary.Subtasks.Resolved.TotalSubtasks,
	); err != nil {
		return nil, MapError(fmt.Errorf("failed to execute query: %w", err))
	}

	// Пики по дням за тот же период и тот же срез. Отдельный лёгкий запрос,
	// чтобы фронту не пришлось запрашивать весь /statistics ещё раз с granularity=day.
	maxCreated, maxCreatedDay, err := r.getStatisticsDayPeak(ctx, q, "created_at")
	if err != nil {
		return nil, err
	}
	maxResolved, maxResolvedDay, err := r.getStatisticsDayPeak(ctx, q, "resolved_at")
	if err != nil {
		return nil, err
	}
	summary.MaxCreatedPerDay = maxCreated
	summary.MaxCreatedDay = maxCreatedDay
	summary.MaxResolvedPerDay = maxResolved
	summary.MaxResolvedDay = maxResolvedDay

	return summary, nil
}

// getStatisticsDayPeak возвращает максимальное число заявок за календарный день
// в периоде [from,to) и дату этого дня (YYYY-MM-DD). column — created_at или
// resolved_at. Пустая дата означает отсутствие значений в периоде.
func (r *StatisticsRepo) getStatisticsDayPeak(ctx context.Context, q models.StatisticsQuery, column string) (int, string, error) {
	if column != "created_at" && column != "resolved_at" {
		return 0, "", fmt.Errorf("unsupported peak column: %s", column)
	}

	from, to := q.Filter.From, q.Filter.To
	w := &whereBuilder{}
	w.statisticsWhere(q)
	w.add(w.statisticsDuplicateExcluded(to))
	fromPh, toPh := w.rangeArgs(from, to)

	query := fmt.Sprintf(`SELECT to_char(bucket, 'YYYY-MM-DD') AS day, cnt
		FROM (
			SELECT date_trunc('day', t.%s) AS bucket, COUNT(*)::int AS cnt
			FROM %s t
			WHERE %s AND t.%s >= %s AND t.%s < %s
			GROUP BY bucket
		) s
		ORDER BY cnt DESC, bucket ASC
		LIMIT 1`,
		column, Tables.Tickets, strings.Join(w.clauses, " AND "), column, fromPh, column, toPh,
	)

	var (
		day string
		cnt int
	)
	err := r.db.QueryRow(ctx, query, w.args...).Scan(&day, &cnt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, "", nil
		}
		return 0, "", MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	return cnt, day, nil
}
