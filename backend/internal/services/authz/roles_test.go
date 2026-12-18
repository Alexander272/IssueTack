package authz

import (
	"context"
	"testing"

	"github.com/Alexander272/IssueTrack/backend/internal/events"
	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/services/mocks"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

func roleServiceFixtures() (*mocks.MockRolesRepo, *mocks.MockRealmsRepo, *mocks.MockRoleHierarchyService, *mocks.MockPermissionsRepo, *RoleService) {
	mockRepo := new(mocks.MockRolesRepo)
	mockRealms := new(mocks.MockRealmsRepo)
	mockHierarchy := new(mocks.MockRoleHierarchyService)
	mockPerms := new(mocks.MockPermissionsRepo)

	svc := &RoleService{
		repo:      mockRepo,
		realms:    mockRealms,
		hierarchy: mockHierarchy,
		perms:     mockPerms,
		eventBus:  &events.PolicyEventManager{},
		tm:        &mocks.MockTransactionManager{},
	}
	return mockRepo, mockRealms, mockHierarchy, mockPerms, svc
}

func TestRoleService_GetOne(t *testing.T) {
	mockRepo, _, _, _, svc := roleServiceFixtures()

	req := &models.GetRoleDTO{ID: uuid.New()}
	expected := &models.Role{ID: req.ID, Name: "admin", Slug: "admin"}
	mockRepo.On("GetOne", mock.Anything, req).Return(expected, nil)

	got, err := svc.GetOne(context.Background(), req)
	assert.NoError(t, err)
	assert.Equal(t, expected, got)
}

func TestRoleService_GetOne_NotFound(t *testing.T) {
	mockRepo, _, _, _, svc := roleServiceFixtures()

	req := &models.GetRoleDTO{ID: uuid.New()}
	mockRepo.On("GetOne", mock.Anything, req).Return(nil, models.ErrNotFound)

	got, err := svc.GetOne(context.Background(), req)
	assert.Error(t, err)
	assert.Nil(t, got)
	assert.ErrorIs(t, err, models.ErrNotFound)
}

func TestRoleService_GetAll(t *testing.T) {
	mockRepo, _, _, _, svc := roleServiceFixtures()

	expected := []*models.Role{
		{ID: uuid.New(), Name: "admin"},
		{ID: uuid.New(), Name: "user"},
	}
	realmID := uuid.New()
	mockRepo.On("GetAll", mock.Anything, &realmID).Return(expected, nil)

	got, err := svc.GetAll(context.Background(), &realmID)
	assert.NoError(t, err)
	assert.Len(t, got, 2)
}

func TestRoleService_IsExists(t *testing.T) {
	mockRepo, _, _, _, svc := roleServiceFixtures()

	realmID := uuid.New()
	mockRepo.On("IsExists", mock.Anything, realmID, "admin").Return(true, nil)

	exists, err := svc.IsExists(context.Background(), realmID, "admin")
	assert.NoError(t, err)
	assert.True(t, exists)
}

func TestRoleService_Create_Success(t *testing.T) {
	mockRepo, mockRealms, mockHierarchy, _, svc := roleServiceFixtures()

	realmID := uuid.New()
	permID := uuid.New().String()
	dto := &models.RoleDTO{
		ID:          uuid.New(),
		RealmID:     realmID,
		Name:        "moderator",
		Slug:        "moderator",
		Permissions: []string{permID},
		Inherits:    []string{"admin"},
		Actor:       &models.Actor{ID: uuid.New(), Name: "test"},
	}

	mockRepo.On("Create", mock.Anything, nil, dto).Return(nil)
	mockRepo.On("GetIDsBySlugs", mock.Anything, realmID, []string{"admin"}).Return(map[string]uuid.UUID{"admin": uuid.New()}, nil)
	mockRepo.On("AssignPermissions", mock.Anything, nil, dto.ID, mock.Anything).Return(nil)
	mockHierarchy.On("AddInheritances", mock.Anything, nil, realmID, dto.ID, mock.Anything).Return(nil)
	mockRealms.On("GetByID", mock.Anything, &models.GetRealmByIdDTO{ID: realmID}).Return(&models.Realm{Name: "test-realm"}, nil)

	err := svc.Create(context.Background(), dto)
	assert.NoError(t, err)
	mockRepo.AssertExpectations(t)
	mockHierarchy.AssertExpectations(t)
}

func TestRoleService_Create_InheritsWithoutPermissions(t *testing.T) {
	mockRepo, mockRealms, mockHierarchy, _, svc := roleServiceFixtures()

	realmID := uuid.New()
	dto := &models.RoleDTO{
		ID:          uuid.New(),
		RealmID:     realmID,
		Name:        "moderator",
		Slug:        "moderator",
		Permissions: []string{},
		Inherits:    []string{"admin"},
		Actor:       &models.Actor{ID: uuid.New(), Name: "test"},
	}

	mockRepo.On("Create", mock.Anything, nil, dto).Return(nil)
	mockRepo.On("GetIDsBySlugs", mock.Anything, realmID, []string{"admin"}).Return(map[string]uuid.UUID{"admin": uuid.New()}, nil)
	mockRepo.On("AssignPermissions", mock.Anything, nil, dto.ID, mock.Anything).Return(nil)
	mockHierarchy.On("AddInheritances", mock.Anything, nil, realmID, dto.ID, mock.Anything).Return(nil)
	mockRealms.On("GetByID", mock.Anything, &models.GetRealmByIdDTO{ID: realmID}).Return(&models.Realm{Name: "test-realm"}, nil)

	err := svc.Create(context.Background(), dto)
	assert.NoError(t, err)
	mockRepo.AssertExpectations(t)
	mockHierarchy.AssertExpectations(t)
}

func TestRoleService_Create_WithoutPermissionsOrInheritances(t *testing.T) {
	_, _, _, _, svc := roleServiceFixtures()

	dto := &models.RoleDTO{
		ID:          uuid.New(),
		RealmID:     uuid.New(),
		Permissions: []string{},
		Actor:       &models.Actor{ID: uuid.New(), Name: "test"},
	}

	err := svc.Create(context.Background(), dto)
	assert.Error(t, err)
	assert.ErrorIs(t, err, models.ErrRoleRequiresPermissionOrInheritance)
}

func TestRoleService_Create_ParentNotFound(t *testing.T) {
	mockRepo, _, _, _, svc := roleServiceFixtures()

	realmID := uuid.New()
	permID := uuid.New().String()
	dto := &models.RoleDTO{
		ID:          uuid.New(),
		RealmID:     realmID,
		Name:        "moderator",
		Permissions: []string{permID},
		Inherits:    []string{"nonexistent"},
		Actor:       &models.Actor{ID: uuid.New(), Name: "test"},
	}

	mockRepo.On("Create", mock.Anything, nil, dto).Return(nil)
	mockRepo.On("GetIDsBySlugs", mock.Anything, realmID, []string{"nonexistent"}).Return(map[string]uuid.UUID{}, nil)

	err := svc.Create(context.Background(), dto)
	assert.Error(t, err)
	assert.ErrorContains(t, err, "inherited role not found")
}

func TestRoleService_Update_Success(t *testing.T) {
	mockRepo, mockRealms, mockHierarchy, mockPerms, svc := roleServiceFixtures()

	roleID := uuid.New()
	realmID := uuid.New()
	dto := &models.RoleDTO{
		ID:          roleID,
		RealmID:     realmID,
		Name:        "moderator-updated",
		Slug:        "moderator",
		Level:       2,
		Description: "updated desc",
		Permissions: []string{},
		Actor:       &models.Actor{ID: uuid.New(), Name: "test"},
	}

	oldRole := &models.Role{
		ID:         roleID,
		Name:       "moderator",
		Slug:       "moderator",
		Level:      1,
		Realm:      realmID.String(),
		IsEditable: true,
	}

	mockRepo.On("GetOne", mock.Anything, &models.GetRoleDTO{ID: roleID, RealmID: &realmID}).Return(oldRole, nil)
	mockRepo.On("Update", mock.Anything, nil, dto).Return(nil)
	mockRepo.On("GetIDsBySlugs", mock.Anything, realmID, mock.Anything).Return(map[string]uuid.UUID{}, nil)
	mockHierarchy.On("GetDirectChildren", mock.Anything, &models.GetRolesInheritance{Roles: []string{"moderator"}}).Return(map[string][]string{"moderator": {}}, nil)
	mockPerms.On("GetRolePermissions", mock.Anything, nil, roleID).Return(map[uuid.UUID]bool{}, nil)
	mockPerms.On("ReplacePermissions", mock.Anything, nil, roleID, []uuid.UUID{}).Return(nil)
	mockRealms.On("GetByID", mock.Anything, &models.GetRealmByIdDTO{ID: realmID}).Return(&models.Realm{Name: "test-realm"}, nil)

	err := svc.Update(context.Background(), dto)
	assert.NoError(t, err)
}

func TestRoleService_Update_ClearInherits(t *testing.T) {
	mockRepo, mockRealms, mockHierarchy, mockPerms, svc := roleServiceFixtures()

	roleID := uuid.New()
	adminID := uuid.New()
	chiefID := uuid.New()
	realmID := uuid.New()
	dto := &models.RoleDTO{
		ID:          roleID,
		RealmID:     realmID,
		Name:        "moderator",
		Slug:        "moderator",
		Level:       2,
		Description: "updated desc",
		Permissions: []string{},
		Inherits:    []string{},
		Actor:       &models.Actor{ID: uuid.New(), Name: "test"},
	}

	oldRole := &models.Role{
		ID: roleID, Name: "moderator", Slug: "moderator", Level: 1,
		Realm: realmID.String(), IsEditable: true,
	}

	mockRepo.On("GetOne", mock.Anything, &models.GetRoleDTO{ID: roleID, RealmID: &realmID}).Return(oldRole, nil)
	mockRepo.On("Update", mock.Anything, nil, dto).Return(nil)
	mockHierarchy.On("GetDirectChildren", mock.Anything, &models.GetRolesInheritance{Roles: []string{"moderator"}}).
		Return(map[string][]string{"moderator": {"admin", "chief"}}, nil)
	mockRepo.On("GetIDsBySlugs", mock.Anything, realmID, []string{"admin", "chief"}).
		Return(map[string]uuid.UUID{"admin": adminID, "chief": chiefID}, nil)
	mockHierarchy.On("RemoveInheritances", mock.Anything, nil, roleID, []uuid.UUID{adminID, chiefID}).Return(nil)
	mockPerms.On("GetRolePermissions", mock.Anything, nil, roleID).Return(map[uuid.UUID]bool{}, nil)
	mockPerms.On("ReplacePermissions", mock.Anything, nil, roleID, []uuid.UUID{}).Return(nil)
	mockRealms.On("GetByID", mock.Anything, &models.GetRealmByIdDTO{ID: realmID}).Return(&models.Realm{Name: "test-realm"}, nil)

	err := svc.Update(context.Background(), dto)
	assert.NoError(t, err)
	mockRepo.AssertExpectations(t)
	mockHierarchy.AssertExpectations(t)
	mockPerms.AssertExpectations(t)
}

func TestRoleService_Update_RoleNotEditable(t *testing.T) {
	mockRepo, _, _, _, svc := roleServiceFixtures()

	roleID := uuid.New()
	realmID := uuid.New()
	dto := &models.RoleDTO{ID: roleID, RealmID: realmID, Actor: &models.Actor{ID: uuid.New(), Name: "test"}}

	mockRepo.On("GetOne", mock.Anything, &models.GetRoleDTO{ID: roleID, RealmID: &realmID}).Return(&models.Role{
		ID: roleID, IsEditable: false,
	}, nil)

	err := svc.Update(context.Background(), dto)
	assert.Error(t, err)
	assert.ErrorIs(t, err, models.ErrRoleNotEditable)
}

func TestRoleService_Delete_Success(t *testing.T) {
	mockRepo, mockRealms, _, _, svc := roleServiceFixtures()

	roleID := uuid.New()
	realmID := uuid.New()
	dto := &models.DeleteRoleDTO{ID: roleID, RealmID: &realmID, Actor: &models.Actor{ID: uuid.New(), Name: "test"}}

	role := &models.Role{
		ID: roleID, Name: "custom-role", Slug: "custom-role",
		IsSystem: false, IsEditable: true, Realm: realmID.String(),
	}

	mockRepo.On("GetOne", mock.Anything, &models.GetRoleDTO{ID: roleID, RealmID: &realmID}).Return(role, nil)
	mockRepo.On("Delete", mock.Anything, nil, dto).Return(nil)
	mockRealms.On("GetByID", mock.Anything, &models.GetRealmByIdDTO{ID: realmID}).Return(&models.Realm{Name: "test-realm"}, nil)

	err := svc.Delete(context.Background(), dto)
	assert.NoError(t, err)
}

func TestRoleService_Delete_Reserved(t *testing.T) {
	mockRepo, _, _, _, svc := roleServiceFixtures()

	roleID := uuid.New()
	realmID := uuid.New()
	dto := &models.DeleteRoleDTO{ID: roleID, RealmID: &realmID, Actor: &models.Actor{ID: uuid.New(), Name: "test"}}

	mockRepo.On("GetOne", mock.Anything, &models.GetRoleDTO{ID: roleID, RealmID: &realmID}).Return(&models.Role{
		ID: roleID, IsSystem: true, IsEditable: false,
	}, nil)

	err := svc.Delete(context.Background(), dto)
	assert.Error(t, err)
	assert.ErrorIs(t, err, models.ErrReservedRole)
}

func TestRoleService_GetOneWithPermissions(t *testing.T) {
	mockRepo, _, mockHierarchy, mockPerms, svc := roleServiceFixtures()

	roleID := uuid.New()
	req := &models.GetRoleDTO{ID: roleID}
	role := &models.Role{ID: roleID, Name: "admin", Slug: "admin"}

	mockRepo.On("GetOne", mock.Anything, req).Return(role, nil)
	mockHierarchy.On("GetDirectChildren", mock.Anything, &models.GetRolesInheritance{Roles: []string{"admin"}}).Return(map[string][]string{"admin": {"user"}}, nil)
	mockPerms.On("GetAll", mock.Anything).Return([]*models.Permission{}, nil)
	mockPerms.On("GetRolePermissions", mock.Anything, nil, roleID).Return(map[uuid.UUID]bool{}, nil)
	mockPerms.On("GetInherited", mock.Anything, roleID).Return(map[uuid.UUID]bool{}, nil)

	result, err := svc.GetOneWithPermissions(context.Background(), req)
	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, "admin", result.Role.Slug)
	assert.Equal(t, []string{"user"}, result.Inherits)
}

func TestRoleService_SetPermissions(t *testing.T) {
	mockPerms := new(mocks.MockPermissionsRepo)
	mockRepo, _, _, _, svc := roleServiceFixtures()
	svc.perms = mockPerms

	roleID := uuid.New()
	realmID := uuid.New()
	permID := uuid.New().String()
	mockRepo.On("GetOne", mock.Anything, &models.GetRoleDTO{ID: roleID, RealmID: &realmID}).
		Return(&models.Role{ID: roleID, IsEditable: true}, nil)
	mockPerms.On("ReplacePermissions", mock.Anything, nil, roleID, mock.Anything).Return(nil)

	err := svc.SetPermissions(context.Background(), &models.SetPermissionsDTO{
		RoleID: roleID, PermissionIDs: []string{permID}, RealmID: &realmID,
	})
	assert.NoError(t, err)
}

// Права нельзя выдать роли чужого реалма: поиск роли ограничен авторизованным
// realm'ом, поэтому запрос падает с ErrNotFound, ничего не записав.
func TestRoleService_SetPermissions_ForeignRealm(t *testing.T) {
	mockPerms := new(mocks.MockPermissionsRepo)
	mockRepo, _, _, _, svc := roleServiceFixtures()
	svc.perms = mockPerms

	roleID := uuid.New()
	realmID := uuid.New()
	mockRepo.On("GetOne", mock.Anything, &models.GetRoleDTO{ID: roleID, RealmID: &realmID}).
		Return(nil, models.ErrNotFound)

	err := svc.SetPermissions(context.Background(), &models.SetPermissionsDTO{
		RoleID: roleID, PermissionIDs: []string{}, RealmID: &realmID,
	})
	assert.ErrorIs(t, err, models.ErrNotFound)
	mockPerms.AssertNotCalled(t, "ReplacePermissions", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
}

// Права неприкасаемой роли (is_editable=false — в сиде это только root) менять
// нельзя: ErrRoleNotEditable, как и в Update.
func TestRoleService_SetPermissions_NotEditableRole(t *testing.T) {
	mockPerms := new(mocks.MockPermissionsRepo)
	mockRepo, _, _, _, svc := roleServiceFixtures()
	svc.perms = mockPerms

	roleID := uuid.New()
	realmID := uuid.New()
	mockRepo.On("GetOne", mock.Anything, &models.GetRoleDTO{ID: roleID, RealmID: &realmID}).
		Return(&models.Role{ID: roleID, IsSystem: true, IsEditable: false}, nil)

	err := svc.SetPermissions(context.Background(), &models.SetPermissionsDTO{
		RoleID: roleID, PermissionIDs: []string{}, RealmID: &realmID,
	})
	assert.ErrorIs(t, err, models.ErrRoleNotEditable)
	mockPerms.AssertNotCalled(t, "ReplacePermissions", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
}

// Системная роль (is_system=true) прав и создаётся как обычная: система нужна
// только чтобы её нельзя было удалить. Регресс на возврат IsSystem в гвард
// AssignPermission/DeletePermission несут тот же safeguard, что и
// SetPermissions (editableRoleInRealm): роль ищется в авторизованном реалме,
// неприкасаемую (is_editable=false) трогать нельзя, без реалма запрос
// отклоняется до репозитория. HTTP-роутов у этих методов нет, но в интерфейсе
// они есть — без safeguard первый же будущий роут открыл бы выдачу прав
// чужого реалма в обход SetPermissions.
func TestRoleService_AssignPermission_ForeignRealm(t *testing.T) {
	mockRepo, _, _, _, svc := roleServiceFixtures()

	roleID := uuid.New()
	realmID := uuid.New()
	mockRepo.On("GetOne", mock.Anything, &models.GetRoleDTO{ID: roleID, RealmID: &realmID}).
		Return(nil, models.ErrNotFound)

	err := svc.AssignPermission(context.Background(), &models.RolePermissionDTO{
		RoleID: roleID, PermissionID: uuid.New(), RealmID: &realmID,
	})
	assert.ErrorIs(t, err, models.ErrNotFound)
	mockRepo.AssertNotCalled(t, "AssignPermission", mock.Anything, mock.Anything, mock.Anything)
}

func TestRoleService_AssignPermission_NotEditableRole(t *testing.T) {
	mockRepo, _, _, _, svc := roleServiceFixtures()

	roleID := uuid.New()
	realmID := uuid.New()
	mockRepo.On("GetOne", mock.Anything, &models.GetRoleDTO{ID: roleID, RealmID: &realmID}).
		Return(&models.Role{ID: roleID, IsSystem: true, IsEditable: false}, nil)

	err := svc.AssignPermission(context.Background(), &models.RolePermissionDTO{
		RoleID: roleID, PermissionID: uuid.New(), RealmID: &realmID,
	})
	assert.ErrorIs(t, err, models.ErrRoleNotEditable)
	mockRepo.AssertNotCalled(t, "AssignPermission", mock.Anything, mock.Anything, mock.Anything)
}

func TestRoleService_AssignPermission_NoRealm(t *testing.T) {
	mockRepo, _, _, _, svc := roleServiceFixtures()

	err := svc.AssignPermission(context.Background(), &models.RolePermissionDTO{
		RoleID: uuid.New(), PermissionID: uuid.New(),
	})
	assert.ErrorIs(t, err, models.ErrPermissionDenied)
	mockRepo.AssertNotCalled(t, "GetOne", mock.Anything, mock.Anything)
}

func TestRoleService_DeletePermission_NotEditableRole(t *testing.T) {
	mockRepo, _, _, _, svc := roleServiceFixtures()

	roleID := uuid.New()
	realmID := uuid.New()
	mockRepo.On("GetOne", mock.Anything, &models.GetRoleDTO{ID: roleID, RealmID: &realmID}).
		Return(&models.Role{ID: roleID, IsSystem: true, IsEditable: false}, nil)

	err := svc.DeletePermission(context.Background(), &models.RolePermissionDTO{
		RoleID: roleID, PermissionID: uuid.New(), RealmID: &realmID,
	})
	assert.ErrorIs(t, err, models.ErrRoleNotEditable)
	mockRepo.AssertNotCalled(t, "DeletePermission", mock.Anything, mock.Anything, mock.Anything)
}

func TestRoleService_AssignPermission_Success(t *testing.T) {
	mockRepo, _, _, _, svc := roleServiceFixtures()

	roleID := uuid.New()
	realmID := uuid.New()
	dto := &models.RolePermissionDTO{RoleID: roleID, PermissionID: uuid.New(), RealmID: &realmID}
	mockRepo.On("GetOne", mock.Anything, &models.GetRoleDTO{ID: roleID, RealmID: &realmID}).
		Return(&models.Role{ID: roleID, IsEditable: true}, nil)
	mockRepo.On("AssignPermission", mock.Anything, nil, dto).Return(nil)

	err := svc.AssignPermission(context.Background(), dto)
	assert.NoError(t, err)
	mockRepo.AssertExpectations(t)
}

// SetPermissions — именно это ломало настройку прав chief/admin/user.
func TestRoleService_SetPermissions_SystemButEditableRole(t *testing.T) {
	mockPerms := new(mocks.MockPermissionsRepo)
	mockRepo, _, _, _, svc := roleServiceFixtures()
	svc.perms = mockPerms

	roleID := uuid.New()
	realmID := uuid.New()
	permID := uuid.New().String()
	mockRepo.On("GetOne", mock.Anything, &models.GetRoleDTO{ID: roleID, RealmID: &realmID}).
		Return(&models.Role{ID: roleID, Slug: "chief", IsSystem: true, IsEditable: true}, nil)
	mockPerms.On("ReplacePermissions", mock.Anything, nil, roleID, mock.Anything).Return(nil)

	err := svc.SetPermissions(context.Background(), &models.SetPermissionsDTO{
		RoleID: roleID, PermissionIDs: []string{permID}, RealmID: &realmID,
	})
	assert.NoError(t, err)
	mockPerms.AssertCalled(t, "ReplacePermissions", mock.Anything, mock.Anything, roleID, mock.Anything)
}

func TestRoleService_GetWithStats(t *testing.T) {
	mockRepo, _, mockHierarchy, mockPerms, svc := roleServiceFixtures()

	roleID := uuid.New()
	roles := []*models.Role{
		{ID: roleID, Name: "admin", Slug: "admin"},
	}

	realmID := uuid.New()
	mockRepo.On("GetAll", mock.Anything, &realmID).Return(roles, nil)
	mockHierarchy.On("GetDirectChildren", mock.Anything, &models.GetRolesInheritance{Roles: []string{"admin"}}).Return(map[string][]string{"admin": {}}, nil)
	mockHierarchy.On("GetRoleDescendants", mock.Anything, &models.GetRolesInheritance{Roles: []string{"admin"}}).Return(map[string][]string{}, nil)
	mockPerms.On("CountForAll", mock.Anything, mock.Anything).Return(map[string]models.PermsWithCount{}, nil)
	mockRepo.On("GetUserCount", mock.Anything, []uuid.UUID{roleID}).Return(map[uuid.UUID]int{roleID: 5}, nil)

	result, err := svc.GetWithStats(context.Background(), &realmID)
	assert.NoError(t, err)
	assert.Len(t, result, 1)
	assert.Equal(t, "admin", result[0].Role.Slug)
	assert.Equal(t, 5, result[0].UserCount)
}
