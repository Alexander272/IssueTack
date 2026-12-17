package postgres

import (
	"fmt"
	"strings"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
)

var (
	activeStatuses  = []models.TicketStatus{"open", "in_progress", "pending", "on_hold", "resolved"}
	archiveStatuses = []models.TicketStatus{"closed", "cancelled"}
)

// whereBuilder аккумулирует WHERE-предложения с автонумерацией позиционных
// аргументов, избавляя от ручного ведения argIdx/args в построителе запроса.
type whereBuilder struct {
	clauses []string
	args    []any
	idx     int
}

func (w *whereBuilder) add(expr string) {
	w.clauses = append(w.clauses, expr)
}

// place нумерует n плейсхолдеров (продвигая idx) и возвращает их через запятую.
func (w *whereBuilder) place(n int) string {
	parts := make([]string, n)
	for i := range parts {
		w.idx++
		parts[i] = fmt.Sprintf("$%d", w.idx)
	}
	return strings.Join(parts, ",")
}

func (w *whereBuilder) sites(ids []string) {
	inList(w, "t.site_id", ids)
}

// duplicates сужает список до дублей или, наоборот, исключает их. Дубли в
// архиве лежат рядом с обычными закрытыми заявками, поэтому без явного фильтра
// их не отделить.
func (w *whereBuilder) duplicates(v *bool) {
	if v == nil {
		return
	}
	if *v {
		w.add("t.duplicate_of IS NOT NULL")
		return
	}
	w.add("t.duplicate_of IS NULL")
}

// notifierReadSQL — читаемый через наблюдателей доступ к заявке: либо пользователь
// занесён в список «Уведомлять», либо является владельцем одного из её дублей.
func notifierReadSQL(user string) string {
	return fmt.Sprintf(`(EXISTS (SELECT 1 FROM %s tn WHERE tn.ticket_id = t.id AND tn.user_id = %s)
		OR EXISTS (SELECT 1 FROM %s dtn WHERE dtn.primary_ticket_id = t.id AND dtn.user_id = %s))`,
		Tables.TicketNotifiers, user, Tables.TicketDuplicateNotifiers, user)
}

func (w *whereBuilder) statuses(st *models.TicketStatus, many []models.TicketStatus) {
	if st != nil {
		w.idx++
		w.add(fmt.Sprintf("t.status = $%d", w.idx))
		w.args = append(w.args, *st)
	} else if len(many) > 0 {
		w.args = append(w.args, toAny(many)...)
		w.add("t.status IN (" + w.place(len(many)) + ")")
	}
}

// statusMode ограничивает список статусов вкладкой: «Активные» — activeStatuses,
// «Архив» — archiveStatuses. withResolved (страница «Мои задачи», mode=assigned)
// переносит resolved в архив: активная вкладка его не показывает, архивная — включает.
// allStatuses (история конкретной единицы оборудования — «все заявки по оборудованию»)
// намеренно минуя вкладку отдаёт заявки всех статусов: закрытые/отменённые — часть
// истории единицы, а объединения «активных + архивных» статусной вкладкой не строит.
// Наборы собираются в новый слайс — append к пакетным мутировал бы их.
func (w *whereBuilder) statusMode(archived *bool, withResolved bool, allStatuses bool) {
	if allStatuses {
		return
	}
	isArchive := archived != nil && *archived
	list := make([]models.TicketStatus, 0, len(activeStatuses)+1)
	if isArchive {
		if withResolved {
			list = append(list, models.StatusResolved)
		}
		list = append(list, archiveStatuses...)
	} else {
		for _, st := range activeStatuses {
			if withResolved && st == models.StatusResolved {
				continue
			}
			list = append(list, st)
		}
	}
	w.args = append(w.args, toAny(list)...)
	w.add("t.status IN (" + w.place(len(list)) + ")")
}

// eq добавляет "column = $n" если val не nil (типизированный nil-указатель корректно отсекается).
func eq[T any](w *whereBuilder, column string, val *T) {
	if val == nil {
		return
	}
	w.idx++
	w.add(fmt.Sprintf("%s = $%d", column, w.idx))
	w.args = append(w.args, *val)
}

func (w *whereBuilder) groups(ids []uuid.UUID, ungrouped *uuid.UUID) {
	if len(ids) == 0 && ungrouped == nil {
		return
	}
	var clauses []string
	if len(ids) > 0 {
		w.args = append(w.args, toAny(ids)...)
		clauses = append(clauses, "t.group_id IN ("+w.place(len(ids))+")")
	}
	if ungrouped != nil {
		w.idx++
		clauses = append(clauses, fmt.Sprintf("(t.group_id IS NULL AND t.assignee_id = $%d)", w.idx))
		w.args = append(w.args, *ungrouped)
	}
	w.add("(" + strings.Join(clauses, " OR ") + ")")
}

// search добавляет подстрочный поиск по реквизитам заявки: название,
// номер и имена связанных сущностей (исполнитель, автор, группа).
// Одна формула на все запросы с поиском (Get тикетов); пустая строка —
// условие не добавляется.
func (w *whereBuilder) search(s *string) {
	if s == nil || *s == "" {
		return
	}
	pattern := "%" + strings.ToLower(*s) + "%"
	terms := []string{
		"t.title ILIKE $%d",
		"t.ticket_number::text ILIKE $%d",
		fullNameSQL("u_creator") + " ILIKE $%d",
		"u_creator.last_name ILIKE $%d",
		"u_creator.first_name ILIKE $%d",
		"u_creator.username ILIKE $%d",
		fullNameSQL("u_assignee") + " ILIKE $%d",
		"u_assignee.last_name ILIKE $%d",
		"u_assignee.first_name ILIKE $%d",
		"u_assignee.username ILIKE $%d",
		"g.name ILIKE $%d",
	}
	parts := make([]string, len(terms))
	for i, term := range terms {
		w.idx++
		parts[i] = fmt.Sprintf(term, w.idx)
		w.args = append(w.args, pattern)
	}
	w.add("(" + strings.Join(parts, " OR ") + ")")
}

func (w *whereBuilder) dueDate(from, to *time.Time) {
	if from != nil {
		w.idx++
		w.add(fmt.Sprintf("t.due_date >= $%d", w.idx))
		w.args = append(w.args, *from)
	}
	if to != nil {
		w.idx++
		w.add(fmt.Sprintf("t.due_date <= $%d", w.idx))
		w.args = append(w.args, *to)
	}
}

func (w *whereBuilder) closedAt(from, to *time.Time) {
	if from != nil {
		w.idx++
		w.add(fmt.Sprintf("t.closed_at >= $%d", w.idx))
		w.args = append(w.args, *from)
	}
	// ClosedAtTo — эксклюзивная граница (начало следующего дня), поэтому <.
	if to != nil {
		w.idx++
		w.add(fmt.Sprintf("t.closed_at < $%d", w.idx))
		w.args = append(w.args, *to)
	}
}

func (w *whereBuilder) priorities(ps []models.Priority) {
	inList(w, "t.priority", ps)
}

func (w *whereBuilder) favorites(userID *uuid.UUID, typ *models.FavoriteType) {
	if userID == nil || typ == nil {
		return
	}
	w.idx++
	w.add(fmt.Sprintf("EXISTS (SELECT 1 FROM %s fav WHERE fav.ticket_id = t.id AND fav.user_id = $%d AND fav.type = $%d)",
		Tables.TicketFavorites, w.idx, w.idx+1))
	w.args = append(w.args, *userID, *typ)
	w.idx++
}

// creatorOrOwner добавляет "(t.creator_id = $n OR (t.owner_id = $n AND NOT t.owner_muted) OR EXISTS(notifier))":
// тикеты, где пользователь является автором, заказчиком (если заявка не скрыта от заказчика)
// или наблюдателем («Уведомлять»).
func (w *whereBuilder) creatorOrOwner(userID *uuid.UUID) {
	if userID == nil {
		return
	}
	w.idx++
	user := fmt.Sprintf("$%d", w.idx)
	w.add(fmt.Sprintf("(t.creator_id = %s OR (t.owner_id = %s AND NOT t.owner_muted) OR %s)",
		user, user, notifierReadSQL(user)))
	w.args = append(w.args, *userID)
}

// readableBy добавляет "(t.creator_id = $n OR (t.owner_id = $n AND NOT t.owner_muted) OR t.assignee_id = $n
// OR EXISTS(notifier) OR t.group_id IN (...))": заявки, доступные пользователю на чтение
// по атрибутам. Используется для поиска заявки по номеру, где обычный списочный scope
// отсекал бы создателя/наблюдателя, не состоящего в группе тикета. Внегрупповые заявки,
// назначенные пользователю, покрываются сравнением по assignee_id.
func (w *whereBuilder) readableBy(f *models.MyWorkFilter) {
	if f == nil {
		return
	}
	w.idx++
	user := fmt.Sprintf("$%d", w.idx)
	w.args = append(w.args, f.UserID)
	disj := []string{
		"t.creator_id = " + user,
		"(t.owner_id = " + user + " AND NOT t.owner_muted)",
		"t.assignee_id = " + user,
		notifierReadSQL(user),
	}
	if len(f.GroupIDs) > 0 {
		disj = append(disj, "t.group_id IN ("+w.place(len(f.GroupIDs))+")")
		w.args = append(w.args, toAny(f.GroupIDs)...)
	}
	w.add("(" + strings.Join(disj, " OR ") + ")")
}

// myWork добавляет "(t.assignee_id = $n OR t.group_id IN (...))" для страницы
// «Мои задачи»: личные назначения пользователя ИЛИ задачи его групп.
func (w *whereBuilder) myWork(f *models.MyWorkFilter) {
	if f == nil {
		return
	}
	disj := make([]string, 0, 2)
	w.idx++
	disj = append(disj, fmt.Sprintf("t.assignee_id = $%d", w.idx))
	w.args = append(w.args, f.UserID)
	if len(f.GroupIDs) > 0 {
		disj = append(disj, "t.group_id IN ("+w.place(len(f.GroupIDs))+")")
		w.args = append(w.args, toAny(f.GroupIDs)...)
	}
	w.add("(" + strings.Join(disj, " OR ") + ")")
}

// inList генерит "column IN ($1,$2,..)" и добавляет значения в аргументы.
func inList[T any](w *whereBuilder, column string, values []T) {
	if len(values) == 0 {
		return
	}
	w.args = append(w.args, toAny(values)...)
	w.add(column + " IN (" + w.place(len(values)) + ")")
}

// inListOrEq отдаёт приоритет мультизначению: старое одиночное поле остаётся
// рабочим для прежних вызывающих сторон, но как только приехал массив, именно
// он задаёт фильтр (иначе два условия сузили бы выборку до пустого множества).
func inListOrEq[T any](w *whereBuilder, column string, values []T, single *T) {
	if len(values) > 0 {
		inList(w, column, values)
		return
	}
	eq(w, column, single)
}

// toAny конвертирует типизированный срез в срез пустых интерфейсов.
func toAny[T any](vals []T) []any {
	out := make([]any, len(vals))
	for i := range vals {
		out[i] = vals[i]
	}
	return out
}
