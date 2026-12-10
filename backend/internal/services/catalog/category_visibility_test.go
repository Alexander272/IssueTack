package catalog

import (
	"context"
	"testing"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/services/mocks"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

func TestCategoryVisibility_CanSeeHidden_Supervisor(t *testing.T) {
	access := new(mocks.MockTicketAccessChecker)
	groups := new(mocks.MockGroupsRepo)
	view := NewCategoryVisibility(access, groups)

	userID := uuid.New()
	realmID := uuid.New()
	access.On("IsRealmSupervisor", mock.Anything, userID, realmID.String()).Return(true, nil)

	assert.True(t, view.CanSeeHidden(context.Background(), userID, realmID))
	// Начальник области видит скрытое без обращения к группам.
	groups.AssertNotCalled(t, "GetManagedGroups")
	groups.AssertNotCalled(t, "GetMemberGroups")
}

func TestCategoryVisibility_CanSeeHidden_ManagedGroup(t *testing.T) {
	access := new(mocks.MockTicketAccessChecker)
	groups := new(mocks.MockGroupsRepo)
	view := NewCategoryVisibility(access, groups)

	userID := uuid.New()
	realmID := uuid.New()
	access.On("IsRealmSupervisor", mock.Anything, userID, realmID.String()).Return(false, nil)
	groups.On("GetManagedGroups", mock.Anything, userID, &realmID).Return([]uuid.UUID{uuid.New()}, nil)

	assert.True(t, view.CanSeeHidden(context.Background(), userID, realmID))
	groups.AssertNotCalled(t, "GetMemberGroups")
}

func TestCategoryVisibility_CanSeeHidden_MemberGroup(t *testing.T) {
	access := new(mocks.MockTicketAccessChecker)
	groups := new(mocks.MockGroupsRepo)
	view := NewCategoryVisibility(access, groups)

	userID := uuid.New()
	realmID := uuid.New()
	access.On("IsRealmSupervisor", mock.Anything, userID, realmID.String()).Return(false, nil)
	groups.On("GetManagedGroups", mock.Anything, userID, &realmID).Return([]uuid.UUID{}, nil)
	groups.On("GetMemberGroups", mock.Anything, userID, &realmID).Return([]uuid.UUID{uuid.New()}, nil)

	assert.True(t, view.CanSeeHidden(context.Background(), userID, realmID))
}

func TestCategoryVisibility_CanSeeHidden_GrouplessCustomer(t *testing.T) {
	access := new(mocks.MockTicketAccessChecker)
	groups := new(mocks.MockGroupsRepo)
	view := NewCategoryVisibility(access, groups)

	userID := uuid.New()
	realmID := uuid.New()
	access.On("IsRealmSupervisor", mock.Anything, userID, realmID.String()).Return(false, nil)
	groups.On("GetManagedGroups", mock.Anything, userID, &realmID).Return([]uuid.UUID{}, nil)
	groups.On("GetMemberGroups", mock.Anything, userID, &realmID).Return([]uuid.UUID{}, nil)

	assert.False(t, view.CanSeeHidden(context.Background(), userID, realmID))
}

func TestCategoryVisibility_CanSeeHidden_Anonymous(t *testing.T) {
	access := new(mocks.MockTicketAccessChecker)
	groups := new(mocks.MockGroupsRepo)
	view := NewCategoryVisibility(access, groups)

	assert.False(t, view.CanSeeHidden(context.Background(), uuid.Nil, uuid.New()))
	access.AssertNotCalled(t, "IsRealmSupervisor")
}

// Ошибки зависимостей трактуются как «скрытое остаётся скрытым» (fail-closed).
func TestCategoryVisibility_CanSeeHidden_FailClosed(t *testing.T) {
	userID := uuid.New()
	realmID := uuid.New()

	t.Run("supervisor error", func(t *testing.T) {
		access := new(mocks.MockTicketAccessChecker)
		groups := new(mocks.MockGroupsRepo)
		access.On("IsRealmSupervisor", mock.Anything, userID, realmID.String()).Return(false, assert.AnError)

		assert.False(t, NewCategoryVisibility(access, groups).CanSeeHidden(context.Background(), userID, realmID))
	})

	t.Run("managed groups error", func(t *testing.T) {
		access := new(mocks.MockTicketAccessChecker)
		groups := new(mocks.MockGroupsRepo)
		access.On("IsRealmSupervisor", mock.Anything, userID, realmID.String()).Return(false, nil)
		groups.On("GetManagedGroups", mock.Anything, userID, &realmID).Return([]uuid.UUID(nil), assert.AnError)

		assert.False(t, NewCategoryVisibility(access, groups).CanSeeHidden(context.Background(), userID, realmID))
	})

	t.Run("member groups error", func(t *testing.T) {
		access := new(mocks.MockTicketAccessChecker)
		groups := new(mocks.MockGroupsRepo)
		access.On("IsRealmSupervisor", mock.Anything, userID, realmID.String()).Return(false, nil)
		groups.On("GetManagedGroups", mock.Anything, userID, &realmID).Return([]uuid.UUID{}, nil)
		groups.On("GetMemberGroups", mock.Anything, userID, &realmID).Return([]uuid.UUID(nil), assert.AnError)

		assert.False(t, NewCategoryVisibility(access, groups).CanSeeHidden(context.Background(), userID, realmID))
	})
}

func TestFilterVisibleCategories(t *testing.T) {
	hiddenGroup := &models.CategoryGroupShort{ID: uuid.New(), Name: "Скрытый раздел", IsHidden: true}
	visibleGroup := &models.CategoryGroupShort{ID: uuid.New(), Name: "Обычный раздел"}
	noGroup := (*models.CategoryGroupShort)(nil)

	categories := []*models.Category{
		{ID: uuid.New(), Name: "обычная"},
		{ID: uuid.New(), Name: "скрытая", IsHidden: true},
		{ID: uuid.New(), Name: "в скрытом разделе", CategoryGroup: hiddenGroup},
		{ID: uuid.New(), Name: "в обычном разделе", CategoryGroup: visibleGroup},
		{ID: uuid.New(), Name: "без раздела", CategoryGroup: noGroup},
		nil,
	}

	visible := FilterVisibleCategories(categories)
	assert.Len(t, visible, 3)
	names := make([]string, 0, len(visible))
	for _, c := range visible {
		names = append(names, c.Name)
	}
	assert.Equal(t, []string{"обычная", "в обычном разделе", "без раздела"}, names)
}

// canSeeHiddenSvc — минимальный интерфейс делегата, общий для обоих сервисов
// каталога: тесты проксирования не завязаны на конкретный тип сервиса.
type canSeeHiddenSvc interface {
	CanSeeHidden(ctx context.Context, userID, realmID uuid.UUID) bool
}

// assertCanSeeHiddenProxy фиксирует проксирование: делегаты CategoryService и
// CategoryGroupService не содержат своей логики, а напрямую зовут единое
// правило CategoryVisibility. Делегаты оставлены намеренно (см. TODO.md):
// это проксирование, а не дубль логики.
func assertCanSeeHiddenProxy(t *testing.T, makeSvc func(view *CategoryVisibility) canSeeHiddenSvc) {
	t.Helper()

	userID := uuid.New()
	realmID := uuid.New()

	t.Run("supervisor", func(t *testing.T) {
		access := new(mocks.MockTicketAccessChecker)
		groups := new(mocks.MockGroupsRepo)
		access.On("IsRealmSupervisor", mock.Anything, userID, realmID.String()).Return(true, nil)

		svc := makeSvc(NewCategoryVisibility(access, groups))
		assert.True(t, svc.CanSeeHidden(context.Background(), userID, realmID))
		groups.AssertNotCalled(t, "GetManagedGroups")
		groups.AssertNotCalled(t, "GetMemberGroups")
	})

	t.Run("groupless", func(t *testing.T) {
		access := new(mocks.MockTicketAccessChecker)
		groups := new(mocks.MockGroupsRepo)
		access.On("IsRealmSupervisor", mock.Anything, userID, realmID.String()).Return(false, nil)
		groups.On("GetManagedGroups", mock.Anything, userID, &realmID).Return([]uuid.UUID{}, nil)
		groups.On("GetMemberGroups", mock.Anything, userID, &realmID).Return([]uuid.UUID{}, nil)

		svc := makeSvc(NewCategoryVisibility(access, groups))
		assert.False(t, svc.CanSeeHidden(context.Background(), userID, realmID))
	})

	t.Run("dependency error", func(t *testing.T) {
		access := new(mocks.MockTicketAccessChecker)
		groups := new(mocks.MockGroupsRepo)
		access.On("IsRealmSupervisor", mock.Anything, userID, realmID.String()).Return(false, assert.AnError)

		svc := makeSvc(NewCategoryVisibility(access, groups))
		assert.False(t, svc.CanSeeHidden(context.Background(), userID, realmID))
	})

	t.Run("nil user", func(t *testing.T) {
		access := new(mocks.MockTicketAccessChecker)
		groups := new(mocks.MockGroupsRepo)

		svc := makeSvc(NewCategoryVisibility(access, groups))
		assert.False(t, svc.CanSeeHidden(context.Background(), uuid.Nil, realmID))
		access.AssertNotCalled(t, "IsRealmSupervisor")
	})
}

func TestCategoryService_CanSeeHidden_Proxy(t *testing.T) {
	assertCanSeeHiddenProxy(t, func(view *CategoryVisibility) canSeeHiddenSvc {
		return NewCategoryService(nil, nil, nil, view)
	})
}

func TestCategoryGroupService_CanSeeHidden_Proxy(t *testing.T) {
	assertCanSeeHiddenProxy(t, func(view *CategoryVisibility) canSeeHiddenSvc {
		return NewCategoryGroupService(nil, view)
	})
}
