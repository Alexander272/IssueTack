package authz

import (
	"context"
	"testing"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/casbin/casbin/v3"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func parseUUID(t *testing.T, s string) uuid.UUID {
	t.Helper()
	id, err := uuid.Parse(s)
	require.NoError(t, err)
	return id
}

// Стабы зависимостей адаптера: LoadPolicy зовёт только LoadPolicy каждой,
// остальные методы интерфейсов не нужны (встроенный nil-интерфейс паникует
// при случайном вызове — это и есть защита от лишних обращений).
type stubPermissions struct {
	Permissions
	items []*models.Permission
}

func (s stubPermissions) LoadPolicy(context.Context) ([]*models.Permission, error) {
	return s.items, nil
}

type stubRoleHierarchy struct {
	RoleHierarchy
	items []*models.SyncRoleInheritance
}

func (s stubRoleHierarchy) LoadPolicy(context.Context) ([]*models.SyncRoleInheritance, error) {
	return s.items, nil
}

type stubPolicyUsers struct {
	PolicyUsers
	items []*models.UserRole
}

func (s stubPolicyUsers) LoadPolicy(context.Context) ([]*models.UserRole, error) {
	return s.items, nil
}

// TestAdapterService_LoadPolicy_RootIsGlobal закрепляет семантику глобального
// root: привязка роли root в одном реалме даёт права во всех реалмах
// (wildcard-группировка g, user, root, *), а обычная роль остаётся
// реалм-специфичной. Проверяется на реальном enforcer с боевой моделью
// (configs/privacy.conf), а не на моках Enforce.
func TestAdapterService_LoadPolicy_RootIsGlobal(t *testing.T) {
	rootUserID := "11111111-1111-1111-1111-111111111111"
	plainUserID := "22222222-2222-2222-2222-222222222222"
	realmA := "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
	realmB := "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"

	adapter := NewAdapter(&AdapterDeps{
		Permissions: stubPermissions{items: []*models.Permission{
			{Role: "user", Realm: realmA, Object: "ticket", Action: "read"},
			{Role: "user", Realm: realmB, Object: "ticket", Action: "read"},
		}},
		RoleHierarchy: stubRoleHierarchy{},
		Users: stubPolicyUsers{items: []*models.UserRole{
			{UserID: parseUUID(t, rootUserID), RoleName: "root", Realm: realmA},
			// root ещё и во втором реалме — дедуп wildcard-группировки.
			{UserID: parseUUID(t, rootUserID), RoleName: "root", Realm: realmB},
			{UserID: parseUUID(t, plainUserID), RoleName: "user", Realm: realmA},
		}},
		Ctx: context.Background(),
	})

	// Боевой путь инициализации: enforcer сам грузит политики через адаптер.
	enforcer, err := casbin.NewEnforcer("../../../configs/privacy.conf", adapter)
	require.NoError(t, err)

	cases := []struct {
		name  string
		user  string
		realm string
		obj   string
		act   string
		want  bool
	}{
		{"root в своём реалме", rootUserID, realmA, "category", "write", true},
		{"root в чужом реалме — глобально", rootUserID, realmB, "category", "write", true},
		{"root в третьем реалме — глобально", rootUserID, "cccccccc-cccc-cccc-cccc-cccccccccccc", "ticket", "delete", true},
		{"root без реалма (домен пустой)", rootUserID, "", "category", "write", true},
		{"обычный пользователь в своём реалме по своей роли", plainUserID, realmA, "ticket", "read", true},
		{"обычный пользователь в чужом реалме — нет", plainUserID, realmB, "ticket", "read", false},
		{"обычный пользователь не начальник чужого реалма", plainUserID, realmB, "category", "write", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ok, err := enforcer.Enforce(tc.user, tc.realm, tc.obj, tc.act)
			require.NoError(t, err)
			assert.Equal(t, tc.want, ok)
		})
	}
}
