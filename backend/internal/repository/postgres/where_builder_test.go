package postgres

import (
	"testing"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestDuplicatesFilter фиксирует фильтр «только дубли» / «только не-дубли»:
// дубли лежат в архиве рядом с обычными закрытыми заявками и без явного
// conditions не отделяются.
func TestInListOrEq(t *testing.T) {
	first, second := uuid.New(), uuid.New()

	t.Run("values win over single", func(t *testing.T) {
		w := &whereBuilder{}
		inListOrEq(w, "e.type_id", []uuid.UUID{first, second}, &first)
		assert.Equal(t, []string{"e.type_id IN ($1,$2)"}, w.clauses)
		assert.Equal(t, []any{first, second}, w.args)
	})

	t.Run("single fallback", func(t *testing.T) {
		w := &whereBuilder{}
		inListOrEq(w, "e.type_id", nil, &first)
		assert.Equal(t, []string{"e.type_id = $1"}, w.clauses)
		assert.Equal(t, []any{first}, w.args)
	})
}

// TestAddEquipmentPlaces фиксирует OR-семантику мультиселекта места: площадка
// целиком и локация внутри площадки — разные ветки, а не два независимых
// условия (иначе выбор локации сузился бы до всей площадки наоборот).
func TestAddEquipmentPlaces(t *testing.T) {
	site, location := uuid.New(), uuid.New()

	w := &whereBuilder{}
	addEquipmentPlaces(w, []models.EquipmentPlaceFilter{
		{SiteID: site},
		{SiteID: site, LocationID: &location},
	})

	require.Len(t, w.clauses, 1)
	assert.Equal(t, "(e.site_id = $1 OR (e.site_id = $2 AND e.location_id = $3))", w.clauses[0])
	assert.Equal(t, []any{site, site, location}, w.args)
}

func TestDuplicatesFilter(t *testing.T) {
	only, notOnly := true, false

	t.Run("only", func(t *testing.T) {
		w := &whereBuilder{}
		w.duplicates(&only)
		assert.Equal(t, []string{"t.duplicate_of IS NOT NULL"}, w.clauses)
		assert.Empty(t, w.args)
	})

	t.Run("exclude", func(t *testing.T) {
		w := &whereBuilder{}
		w.duplicates(&notOnly)
		assert.Equal(t, []string{"t.duplicate_of IS NULL"}, w.clauses)
		assert.Empty(t, w.args)
	})

	t.Run("nil", func(t *testing.T) {
		w := &whereBuilder{}
		w.duplicates(nil)
		assert.Empty(t, w.clauses)
	})
}

// notifierClause — один общий плейсхолдер $1 для обеих таблиц наблюдателей:
// «Уведомлять» и владельцы заявок-дублей.
const notifierClause = "(EXISTS (SELECT 1 FROM ticket_notifiers tn WHERE tn.ticket_id = t.id AND tn.user_id = $1)\n\t\tOR EXISTS (SELECT 1 FROM ticket_duplicate_notifiers dtn WHERE dtn.primary_ticket_id = t.id AND dtn.user_id = $1))"

// TestReadableBy фиксирует scope поиска заявки по номеру: заявка доступна, если
// пользователь её автор, заказчик (если заявка не скрыта от заказчика), исполнитель,
// наблюдатель («Уведомлять») ИЛИ она в его группе. Именно отсутствие ветки creator_id
// и ломало «№N текст» у заявителя вне группы тикета.
func TestReadableBy(t *testing.T) {
	userID, groupA, groupB := uuid.New(), uuid.New(), uuid.New()

	t.Run("with groups", func(t *testing.T) {
		w := &whereBuilder{}
		w.readableBy(&models.MyWorkFilter{UserID: userID, GroupIDs: []uuid.UUID{groupA, groupB}})

		assert.Len(t, w.clauses, 1)
		assert.Equal(t, "(t.creator_id = $1 OR (t.owner_id = $1 AND NOT t.owner_muted) OR t.assignee_id = $1 OR "+notifierClause+" OR t.group_id IN ($2,$3))", w.clauses[0])
		assert.Equal(t, []any{userID, groupA, groupB}, w.args)
	})

	t.Run("without groups", func(t *testing.T) {
		w := &whereBuilder{}
		w.readableBy(&models.MyWorkFilter{UserID: userID})

		assert.Len(t, w.clauses, 1)
		assert.Equal(t, "(t.creator_id = $1 OR (t.owner_id = $1 AND NOT t.owner_muted) OR t.assignee_id = $1 OR "+notifierClause+")", w.clauses[0])
		assert.Equal(t, []any{userID}, w.args)
	})

	t.Run("nil filter adds nothing", func(t *testing.T) {
		w := &whereBuilder{}
		w.readableBy(nil)
		assert.Empty(t, w.clauses)
		assert.Empty(t, w.args)
	})
}

// TestCreatorOrOwner фиксирует scope «автор ИЛИ заказчик ИЛИ наблюдатель»: заявка
// видна создателю, владельцу (owner, если заявка не скрыта от заказчика) и
// пользователю из списка «Уведомлять» и владельцу заявки, ставшей дублем.
func TestCreatorOrOwner(t *testing.T) {
	userID := uuid.New()

	t.Run("includes notifier", func(t *testing.T) {
		w := &whereBuilder{}
		w.creatorOrOwner(&userID)

		assert.Len(t, w.clauses, 1)
		assert.Equal(t, "(t.creator_id = $1 OR (t.owner_id = $1 AND NOT t.owner_muted) OR "+notifierClause+")", w.clauses[0])
		assert.Equal(t, []any{userID}, w.args)
	})

	t.Run("nil filter adds nothing", func(t *testing.T) {
		w := &whereBuilder{}
		w.creatorOrOwner(nil)
		assert.Empty(t, w.clauses)
		assert.Empty(t, w.args)
	})
}

// TestStatusMode фиксирует раскладку статусов по вкладкам. withResolved (страница
// «Мои задачи», mode=assigned) переносит resolved в архив: на активной вкладке
// его нет, на архивной появляется. Пакетные срезы при этом не мутируются.
// allStatuses (история оборудования — все заявки единицы) намеренно минуя вкладку
// отдаёт заявки всех статусов: closed/cancelled — часть истории, а объединения
// «активных + архивных» статусной вкладкой не строит.
func TestStatusMode(t *testing.T) {
	boolPtr := func(v bool) *bool { return &v }

	cases := []struct {
		name         string
		archived     *bool
		withResolved bool
		allStatuses  bool
		wantClause   string
		wantArgs     []models.TicketStatus
	}{
		{
			name:       "active without resolved flag",
			wantArgs:   []models.TicketStatus{"open", "in_progress", "pending", "on_hold", "resolved"},
			wantClause: "t.status IN ($1,$2,$3,$4,$5)",
		},
		{
			name:       "archive without resolved flag",
			archived:   boolPtr(true),
			wantArgs:   []models.TicketStatus{"closed", "cancelled"},
			wantClause: "t.status IN ($1,$2)",
		},
		{
			name:         "active resolved in archive",
			withResolved: true,
			wantArgs:     []models.TicketStatus{"open", "in_progress", "pending", "on_hold"},
			wantClause:   "t.status IN ($1,$2,$3,$4)",
		},
		{
			name:         "archive resolved in archive",
			archived:     boolPtr(true),
			withResolved: true,
			wantArgs:     []models.TicketStatus{"resolved", "closed", "cancelled"},
			wantClause:   "t.status IN ($1,$2,$3)",
		},
		{
			name:       "nil archive means active",
			archived:   nil,
			wantArgs:   []models.TicketStatus{"open", "in_progress", "pending", "on_hold", "resolved"},
			wantClause: "t.status IN ($1,$2,$3,$4,$5)",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := &whereBuilder{}
			w.statusMode(tc.archived, tc.withResolved, tc.allStatuses)

			if tc.allStatuses {
				assert.Empty(t, w.clauses)
				assert.Empty(t, w.args)
				return
			}
			assert.Len(t, w.clauses, 1)
			assert.Equal(t, tc.wantClause, w.clauses[0])
			assert.Equal(t, toAny(tc.wantArgs), w.args)
		})
	}

	t.Run("all statuses skips tab filter", func(t *testing.T) {
		w := &whereBuilder{}
		w.statusMode(nil, false, true)

		assert.Empty(t, w.clauses)
		assert.Empty(t, w.args)
	})

	// Глобальные наборы не должны меняться вызовами выше.
	assert.Equal(t, []models.TicketStatus{"open", "in_progress", "pending", "on_hold", "resolved"}, activeStatuses)
	assert.Equal(t, []models.TicketStatus{"closed", "cancelled"}, archiveStatuses)
}

// TestStatisticsDrilldownStatusSets фиксирует статусные наборы drill-down: клик по
// сектору обязан показать ровно то, что посчитал агрегат. «Активные» здесь, в
// отличие от activeStatuses, без resolved (в статистике он неактивен), «закрытые»
// — resolved/closed/cancelled.
func TestStatisticsDrilldownStatusSets(t *testing.T) {
	assert.Equal(t,
		[]models.TicketStatus{"open", "in_progress", "pending", "on_hold"},
		statisticsDrilldownActive,
	)
	assert.Equal(t,
		[]models.TicketStatus{"resolved", "closed", "cancelled"},
		statisticsDrilldownClosed,
	)

	w := &whereBuilder{}
	w.statuses(nil, statisticsDrilldownActive)
	assert.Equal(t, "t.status IN ($1,$2,$3,$4)", w.clauses[0])
	assert.Equal(t, toAny(statisticsDrilldownActive), w.args)
}
