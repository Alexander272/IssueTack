package postgres

import (
	"fmt"
	"strings"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
)

// statisticsScope добавляет в построитель условие видимости заявок для актора:
// реалм плюс (если актор не начальник области) дизъюнкция измерений среза.
// Ровно одно измерение заполнено вызывающим сервисом (см. models.StatisticsScope),
// но дизъюнкция устойчива и к нескольким: менеджер видит управляемые группы И свои
// назначенные заявки.
func (w *whereBuilder) statisticsScope(scope models.StatisticsScope) {
	w.idx++
	w.add(fmt.Sprintf("t.realm_id = $%d", w.idx))
	w.args = append(w.args, scope.RealmID)

	if scope.AllRealm {
		return
	}

	disj := make([]string, 0, 3)
	if scope.AssigneeID != nil {
		w.idx++
		disj = append(disj, fmt.Sprintf("t.assignee_id = $%d", w.idx))
		w.args = append(w.args, *scope.AssigneeID)
	}
	if scope.RequesterID != nil {
		w.idx++
		creator := w.idx
		w.idx++
		owner := w.idx
		disj = append(disj, fmt.Sprintf("(t.creator_id = $%d OR t.owner_id = $%d)", creator, owner))
		w.args = append(w.args, *scope.RequesterID, *scope.RequesterID)
	}
	if len(scope.GroupIDs) > 0 {
		w.args = append(w.args, toAny(scope.GroupIDs)...)
		disj = append(disj, "t.group_id IN ("+w.place(len(scope.GroupIDs))+")")
	}

	if len(disj) == 0 {
		// Защита от «среза без измерений»: пустой срез не должен раскрывать весь реалм.
		w.add("FALSE")
		return
	}
	w.add("(" + strings.Join(disj, " OR ") + ")")
}

// statisticsRefinements добавляет пользовательские уточнения выборки (исполнитель,
// категория, группа, площадка) как обычные AND. Они всегда идут поверх
// statisticsScope, поэтому не могут расширить срез доступа.
func (w *whereBuilder) statisticsRefinements(filter *models.StatisticsFilter) {
	if filter == nil {
		return
	}
	inList(w, "t.assignee_id", filter.AssigneeIDs)
	inList(w, "t.category_id", filter.CategoryIDs)
	inList(w, "t.group_id", filter.GroupIDs)
	inList(w, "t.site_id", filter.SiteIDs)
}

// statisticsWhere применяет срез доступа и уточнения фильтра одной точкой входа,
// чтобы ни один статистический запрос не остался без ограничения доступа.
func (w *whereBuilder) statisticsWhere(query models.StatisticsQuery) {
	w.statisticsScope(query.Scope)
	w.statisticsRefinements(query.Filter)
}

// statisticsDuplicateExcluded — условие «дубля ещё не было на конец периода».
// Дубль — не отдельная работа, но он исключается только с момента связи: заявка,
// закрытая в прошлом и помеченная дублем сегодня, остаётся в историческом
// отчёте. duplicate_of_set_at IS NULL у старых связей без даты — исключаем
// всегда, чтобы они не «просочились» в отчёты после бэкфилла.
func (w *whereBuilder) statisticsDuplicateExcluded(to time.Time) string {
	w.idx++
	toPh := fmt.Sprintf("$%d", w.idx)
	w.args = append(w.args, to)
	return fmt.Sprintf("(t.duplicate_of IS NULL OR (t.duplicate_of_set_at IS NOT NULL AND t.duplicate_of_set_at >= %s))", toPh)
}

// rangeArgs добавляет аргументы периода [from, to) и возвращает их плейсхолдеры.
func (w *whereBuilder) rangeArgs(from, to time.Time) (string, string) {
	w.idx++
	fromPh := fmt.Sprintf("$%d", w.idx)
	w.idx++
	toPh := fmt.Sprintf("$%d", w.idx)
	w.args = append(w.args, from, to)
	return fromPh, toPh
}
