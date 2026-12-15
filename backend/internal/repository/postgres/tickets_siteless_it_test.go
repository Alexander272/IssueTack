package postgres

import (
	"context"
	"testing"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Билет без площадки (site_id NULL — легально по схеме FK и нужно задачам на
// продление лицензий без площадки) обязан читаться и GetByID, и списком:
// внутренний JOIN sites вычёркивал такие строки целиком (ErrNotFound после
// успешного создания). Гейт — TEST_DATABASE_URL.
func TestTicketRepo_SitelessTicketReadable_IT(t *testing.T) {
	pool := itPool(t)
	ctx := context.Background()
	f := newItFixture()
	t.Cleanup(func() { f.cleanup(t, pool) })

	realmID := f.realm(ctx, pool)
	groupID := f.group(ctx, pool, realmID, "Группа без площадки "+realmID.String()[:8])
	userID := f.user(ctx, pool, "siteless-"+realmID.String()[:8])
	categoryID := f.category(ctx, pool, realmID, "Категория "+realmID.String()[:8], &groupID)

	// f.ticket не ставит ни площадку, ни категорию; категорию добавляем
	// (её JOIN в чтениях внутренний), площадку намеренно оставляем NULL.
	ticketID := f.ticket(ctx, pool, realmID, groupID, userID, userID)
	_, err := pool.Exec(ctx, `UPDATE tickets SET category_id = $1 WHERE id = $2`, categoryID, ticketID)
	require.NoError(t, err)

	repo := NewTicketRepo(pool, NewTransactionRepo(pool))

	got, err := repo.GetByID(ctx, &models.GetTicketByIdDTO{ID: ticketID})
	require.NoError(t, err)
	assert.Equal(t, ticketID, got.ID)
	if got.Site != nil {
		assert.Equal(t, uuid.Nil, got.Site.ID)
		assert.Empty(t, got.Site.Name)
	}

	list, _, err := repo.Get(ctx, &models.TicketFilter{RealmID: &realmID})
	require.NoError(t, err)
	found := false
	for _, item := range list {
		if item.ID == ticketID {
			found = true
		}
	}
	assert.True(t, found, "заявка без площадки должна попадать в список")
}
