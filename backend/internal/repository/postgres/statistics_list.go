package postgres

import (
	"context"
	"fmt"
	"strings"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
)

// GetStatisticsTrend возвращает динамику «создано vs решено» по бакетам
// гранулярности (day|week|month) за период [from, to).
func (r *StatisticsRepo) GetStatisticsTrend(ctx context.Context, q models.StatisticsQuery) ([]*models.TrendPoint, error) {
	from, to := q.Filter.From, q.Filter.To

	gran := "day"
	switch q.Granularity {
	case "week", "month":
		gran = q.Granularity
	}

	w := &whereBuilder{}
	w.statisticsWhere(q)
	w.add(w.statisticsDuplicateExcluded(to))
	fromPh, toPh := w.rangeArgs(from, to)
	where := strings.Join(w.clauses, " AND ")

	query := fmt.Sprintf(`SELECT bucket, created, resolved, cancelled
		FROM (
			SELECT to_char(bucket, 'YYYY-MM-DD') AS bucket,
				COUNT(*) FILTER (WHERE kind = 'created') AS created,
				COUNT(*) FILTER (WHERE kind = 'resolved') AS resolved,
				COUNT(*) FILTER (WHERE kind = 'cancelled') AS cancelled
			FROM (
				SELECT date_trunc('%s', t.created_at) AS bucket, 'created' AS kind
				FROM %s t
				WHERE %s AND t.created_at >= %s AND t.created_at < %s
				UNION ALL
				SELECT date_trunc('%s', t.resolved_at) AS bucket, 'resolved' AS kind
				FROM %s t
				WHERE %s AND t.resolved_at >= %s AND t.resolved_at < %s
				UNION ALL
				SELECT date_trunc('%s', t.closed_at) AS bucket, 'cancelled' AS kind
				FROM %s t
				WHERE %s AND t.status = 'cancelled' AND t.resolved_at IS NULL
					AND t.closed_at >= %s AND t.closed_at < %s
			) series
			GROUP BY bucket
		) points
		ORDER BY bucket`,
		gran, Tables.Tickets, where, fromPh, toPh,
		gran, Tables.Tickets, where, fromPh, toPh,
		gran, Tables.Tickets, where, fromPh, toPh,
	)

	rows, err := r.db.Query(ctx, query, w.args...)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	defer rows.Close()

	data := []*models.TrendPoint{}
	for rows.Next() {
		point := &models.TrendPoint{}
		if err := rows.Scan(&point.Date, &point.Created, &point.Resolved, &point.Cancelled); err != nil {
			return nil, MapError(fmt.Errorf("scan row error: %w", err))
		}
		data = append(data, point)
	}
	if err := rows.Err(); err != nil {
		return nil, MapError(fmt.Errorf("rows iteration error: %w", err))
	}
	return data, nil
}

// statisticsDrilldownActive/Closed — статусные наборы колец диаграммы. «Активные»
// здесь, в отличие от activeStatuses, НЕ включают resolved: в статистике он
// считается неактивным (см. GetStatisticsWorkload/ByOwner), поэтому список
// drill-down обязан повторять именно это деление.
var (
	statisticsDrilldownActive = []models.TicketStatus{
		models.StatusOpen, models.StatusInProgress, models.StatusPending, models.StatusOnHold,
	}
	statisticsDrilldownClosed = []models.TicketStatus{
		models.StatusResolved, models.StatusClosed, models.StatusCancelled,
	}
)

// GetStatisticsTickets возвращает заявки, стоящие за сектором двухкольцевой
// диаграммы («Нагрузка исполнителей» / «Задачи от заказчиков»). Срез/уточнения и
// период берутся те же, что у агрегатов (statisticsWhere + created_at), плюс
// человек (исполнитель или заказчик) и статусная группа кольца — поэтому список
// совпадает с числом в секции.
func (r *StatisticsRepo) GetStatisticsTickets(ctx context.Context, q models.StatisticsTicketsQuery) ([]*models.Ticket, int, error) {
	if q.Filter == nil {
		return nil, 0, MapError(fmt.Errorf("statistics tickets: nil filter"))
	}

	w := &whereBuilder{}
	w.statisticsWhere(models.StatisticsQuery{Scope: q.Scope, Filter: q.Filter})

	// Drill-down корзины возраста: снимок активных на сейчас, период не
	// применяется (как в самом срезе AgeBuckets), дубли исключены по текущему
	// duplicate_of, а не по моменту связи на конец периода.
	if q.Dimension == "age" {
		w.add("t.duplicate_of IS NULL")
		w.statuses(nil, statisticsDrilldownActive)
		switch q.AgeBucket {
		case models.StatisticsAgeBucket03:
			w.add("t.created_at >= now() - interval '3 days'")
		case models.StatisticsAgeBucket47:
			w.add("t.created_at < now() - interval '3 days' AND t.created_at >= now() - interval '7 days'")
		case models.StatisticsAgeBucket814:
			w.add("t.created_at < now() - interval '7 days' AND t.created_at >= now() - interval '14 days'")
		case models.StatisticsAgeBucket14P:
			w.add("t.created_at < now() - interval '14 days'")
		default:
			return nil, 0, MapError(fmt.Errorf("%w: unknown age bucket %q", models.ErrInvalidInput, q.AgeBucket))
		}
	} else {
		w.add(w.statisticsDuplicateExcluded(q.Filter.To))

		fromPh, toPh := w.rangeArgs(q.Filter.From, q.Filter.To)
		w.add(fmt.Sprintf("t.created_at >= %s AND t.created_at < %s", fromPh, toPh))
	}

	// Добавляем WHERE условие в зависимости от измерения
	switch q.Dimension {
	case "category":
		if q.BucketID != nil {
			w.idx++
			w.add(fmt.Sprintf("c.id = $%d", w.idx))
			w.args = append(w.args, *q.BucketID)
		}
	case "site":
		if q.BucketID != nil {
			w.idx++
			w.add(fmt.Sprintf("s.id = $%d", w.idx))
			w.args = append(w.args, *q.BucketID)
		}
	case "group":
		if q.BucketID != nil {
			w.idx++
			w.add(fmt.Sprintf("g.id = $%d", w.idx))
			w.args = append(w.args, *q.BucketID)
		}
	case "owner":
		if q.OwnerNone {
			w.add("t.owner_id IS NULL")
		} else {
			eq(w, "t.owner_id", q.PersonID)
		}
	case "status":
		if q.StatusID != "" {
			w.idx++
			w.add(fmt.Sprintf("t.status = $%d", w.idx))
			w.args = append(w.args, q.StatusID)
		}
	case "age":
		// Условие корзины и активных статусов добавлено выше.
	default: // assignee
		eq(w, "t.assignee_id", q.PersonID)
	}

	switch q.StatusGroup {
	case "active":
		w.statuses(nil, statisticsDrilldownActive)
	case "closed":
		w.statuses(nil, statisticsDrilldownClosed)
	}

	limit := q.Limit
	if limit <= 0 {
		limit = 20
	}
	offset := q.Offset
	if offset < 0 {
		offset = 0
	}

	w.idx++
	limitPh := fmt.Sprintf("$%d", w.idx)
	w.args = append(w.args, limit)

	w.idx++
	offsetPh := fmt.Sprintf("$%d", w.idx)
	w.args = append(w.args, offset)

	// Убрали лишний %s в начале шаблона (было `%s %s WHERE ...`)
	query := fmt.Sprintf(
		`%s WHERE %s ORDER BY t.created_at DESC LIMIT %s OFFSET %s`,
		ticketSelectBase(),
		strings.Join(w.clauses, " AND "),
		limitPh,
		offsetPh,
	)

	rows, err := r.db.Query(ctx, query, w.args...)
	if err != nil {
		return nil, 0, MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	defer rows.Close()

	data := []*models.Ticket{}
	total := 0
	for rows.Next() {
		ticket, rowTotal, err := scanTicketRow(rows)
		if err != nil {
			return nil, 0, MapError(fmt.Errorf("scan row error: %w", err))
		}
		total = rowTotal
		data = append(data, ticket)
	}

	if err := rows.Err(); err != nil {
		return nil, 0, MapError(fmt.Errorf("rows iteration error: %w", err))
	}

	return data, total, nil
}

// GetKpiTickets возвращает заявки для KPI-карточки. CardKey задаёт тип выборки:
// total — созданные за период (created_at), active — активные на текущий момент,
// overdue — просроченные (due_date < NOW()), resolved — решённые за период (resolved_at).
func (r *StatisticsRepo) GetKpiTickets(ctx context.Context, q models.StatisticsKpiQuery) ([]*models.Ticket, int, error) {
	if q.Filter == nil {
		return nil, 0, MapError(fmt.Errorf("kpi tickets: nil filter"))
	}

	w := &whereBuilder{}
	w.statisticsWhere(models.StatisticsQuery{Scope: q.Scope, Filter: q.Filter})
	w.add(w.statisticsDuplicateExcluded(q.Filter.To))

	switch q.CardKey {
	case models.KpiTotal:
		fromPh, toPh := w.rangeArgs(q.Filter.From, q.Filter.To)
		w.add(fmt.Sprintf("t.created_at >= %s AND t.created_at < %s", fromPh, toPh))
	case models.KpiActive:
		w.statuses(nil, []models.TicketStatus{
			models.StatusOpen, models.StatusInProgress, models.StatusPending, models.StatusOnHold,
		})
	case models.KpiOverdue:
		w.add("t.due_date IS NOT NULL AND t.due_date < NOW()")
		w.statuses(nil, []models.TicketStatus{
			models.StatusOpen, models.StatusInProgress, models.StatusPending, models.StatusOnHold,
		})
	case models.KpiResolved:
		fromPh, toPh := w.rangeArgs(q.Filter.From, q.Filter.To)
		w.add(fmt.Sprintf("t.resolved_at >= %s AND t.resolved_at < %s", fromPh, toPh))
	default:
		return nil, 0, MapError(fmt.Errorf("unknown kpi card key: %q", q.CardKey))
	}

	limit := q.Limit
	if limit <= 0 {
		limit = 20
	}
	offset := q.Offset
	if offset < 0 {
		offset = 0
	}

	w.idx++
	limitPh := fmt.Sprintf("$%d", w.idx)
	w.args = append(w.args, limit)
	w.idx++
	offsetPh := fmt.Sprintf("$%d", w.idx)
	w.args = append(w.args, offset)

	query := fmt.Sprintf(`%s WHERE %s ORDER BY t.created_at DESC LIMIT %s OFFSET %s`,
		ticketSelectBase(), strings.Join(w.clauses, " AND "), limitPh, offsetPh,
	)

	rows, err := r.db.Query(ctx, query, w.args...)
	if err != nil {
		return nil, 0, MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	defer rows.Close()

	data := []*models.Ticket{}
	total := 0
	for rows.Next() {
		ticket, rowTotal, err := scanTicketRow(rows)
		if err != nil {
			return nil, 0, MapError(fmt.Errorf("scan row error: %w", err))
		}
		total = rowTotal
		data = append(data, ticket)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, MapError(fmt.Errorf("rows iteration error: %w", err))
	}
	return data, total, nil
}
