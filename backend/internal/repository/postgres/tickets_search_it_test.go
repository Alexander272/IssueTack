package postgres

import (
	"context"
	"testing"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Поиск тикета (списки и глобальный поиск) должен находить по названию,
// номеру и именам связанных сущностей: исполнитель (u_assignee),
// автор (u_creator) и группа (g).
func TestTicketRepo_SearchByAssigneeCreatorGroup_IT(t *testing.T) {
	pool := itPool(t)
	ctx := context.Background()
	repo := NewTicketRepo(pool, NewTransactionRepo(pool))

	realmID := uuid.New()
	_, err := pool.Exec(ctx, `INSERT INTO realms (id, code, name) VALUES ($1, $2, $3)`,
		realmID, "eqtsrch-"+realmID.String()[:8], "Ticket Search Test Realm")
	require.NoError(t, err)

	creatorID := uuid.New()
	_, err = pool.Exec(ctx, `INSERT INTO users (id, username, first_name, last_name, email, is_active) VALUES ($1, $2, $3, $4, $5, $6)`,
		creatorID, "creator-"+realmID.String()[:8], "Анна", "Смирнова", "creator@corp.local", true)
	require.NoError(t, err)

	assigneeID := uuid.New()
	_, err = pool.Exec(ctx, `INSERT INTO users (id, username, first_name, last_name, email, is_active) VALUES ($1, $2, $3, $4, $5, $6)`,
		assigneeID, "assignee-"+realmID.String()[:8], "Иван", "Иванов", "assignee@corp.local", true)
	require.NoError(t, err)

	groupID := uuid.New()
	_, err = pool.Exec(ctx, `INSERT INTO groups (id, realm_id, name, description) VALUES ($1, $2, $3, $4)`,
		groupID, realmID, "Группа тест", "")
	require.NoError(t, err)

	categoryID := uuid.New()
	_, err = pool.Exec(ctx, `INSERT INTO categories (id, realm_id, name, description, group_id) VALUES ($1, $2, $3, $4, $5)`,
		categoryID, realmID, "Категория", "", groupID)
	require.NoError(t, err)

	_, err = pool.Exec(ctx, `INSERT INTO tickets (id, realm_id, group_id, creator_id, owner_id, title, description, status, priority)
		VALUES ($1, $2, $3, $4, $5, $6, '', 'open', 'high')`,
		uuid.New(), realmID, groupID, creatorID, creatorID, "Тестовая заявка")
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `UPDATE tickets SET assignee_id = $1`, assigneeID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `UPDATE tickets SET category_id = $1`, categoryID)
	require.NoError(t, err)

	names := func(search string) []string {
		list, _, err := repo.Get(ctx, &models.TicketFilter{RealmID: &realmID, Search: &search})
		require.NoError(t, err)
		got := make([]string, len(list))
		for i, ticket := range list {
			got[i] = ticket.Title
		}
		return got
	}

	// Поиск по имени исполнителя (последнее имя).
	assert.ElementsMatch(t, []string{"Тестовая заявка"}, names("Иванов"))
	// Поиск по имени автора (первое имя).
	assert.ElementsMatch(t, []string{"Тестовая заявка"}, names("Анна"))
	// Поиск по названию группы.
	assert.ElementsMatch(t, []string{"Тестовая заявка"}, names("Группа"))
	// Поиск по названию заявки (старое поведение сохранено).
	assert.ElementsMatch(t, []string{"Тестовая заявка"}, names("Тестовая"))
	// Несуществующий запрос — пусто.
	assert.Empty(t, names("НетТакогоСлова"))
}
