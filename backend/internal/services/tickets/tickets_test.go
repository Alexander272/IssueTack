package tickets

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/access"
	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/services/calendar"
	"github.com/Alexander272/IssueTrack/backend/internal/services/mocks"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func ticketServiceFixtures() (*mocks.MockTicketsRepo, *mocks.MockActivityLogService, *mocks.MockSubtaskService, *mocks.MockAttachmentService, *mocks.MockNotificationService, *mocks.MockGroupsRepo, *mocks.MockAccessPolicies, *TicketService) {
	repo, logs, subtasks, attachments, notifications, groups, policies, svc, _ := ticketServiceFixturesWithFavorites()
	return repo, logs, subtasks, attachments, notifications, groups, policies, svc
}

// ticketServiceFixturesWithFavorites — те же зависимости плюс записывающий двойник
// очистки избранного: тестам заморозки нужно проверить, что temporary-пины сняты.
func ticketServiceFixturesWithFavorites() (*mocks.MockTicketsRepo, *mocks.MockActivityLogService, *mocks.MockSubtaskService, *mocks.MockAttachmentService, *mocks.MockNotificationService, *mocks.MockGroupsRepo, *mocks.MockAccessPolicies, *TicketService, *fakeFavoriteCleaner) {
	mockRepo := new(mocks.MockTicketsRepo)
	mockLogs := new(mocks.MockActivityLogService)
	mockSubtasks := new(mocks.MockSubtaskService)
	mockAttachments := new(mocks.MockAttachmentService)
	mockNotifications := new(mocks.MockNotificationService)
	mockGroups := new(mocks.MockGroupsRepo)
	mockPolicies := new(mocks.MockAccessPolicies)
	mockUsers := new(mocks.MockUserService)
	favorites := &fakeFavoriteCleaner{}

	svc := NewTicketService(&TicketDeps{
		Repo:          mockRepo,
		TxManager:     &mocks.MockTransactionManager{},
		Logs:          mockLogs,
		Subtasks:      mockSubtasks,
		Attachments:   mockAttachments,
		Notifications: mockNotifications,
		Groups:        mockGroups,
		Categories:    new(mocks.MockCategoriesRepo),
		Access:        NewTicketAccessService(mockRepo, mockGroups, mockPolicies),
		Users:         mockUsers,
		Sites:         new(mocks.MockSitesRepo),
		Favorites:     favorites,
	})
	return mockRepo, mockLogs, mockSubtasks, mockAttachments, mockNotifications, mockGroups, mockPolicies, svc, favorites
}

// markUserAsEmployee помечает пользователя «рабочим»: у него есть хотя бы одна
// группа, поэтому IsCustomer=false и он сохраняет write/work-доступ к заявке.
// Нужно тестам, где автор/исполнитель — сотрудник, а не внешний заказчик
// (у заказчика групп нет, и он намеренно лишается write-доступа).
func markUserAsEmployee(m *mocks.MockGroupsRepo, userID uuid.UUID) {
	m.On("GetManagedGroups", mock.Anything, userID, (*uuid.UUID)(nil)).Return([]uuid.UUID{}, nil)
	m.On("GetMemberGroups", mock.Anything, userID, (*uuid.UUID)(nil)).Return([]uuid.UUID{uuid.New()}, nil)
}

func TestTicketService_Get_Elevated(t *testing.T) {
	mockRepo, _, mockSubtasks, _, _, _, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	req := &models.TicketFilter{
		Actor: &models.Actor{ID: actorID, Name: "test"},
		Limit: 20, Offset: 0,
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(true, nil)

	expected := []*models.Ticket{
		{ID: uuid.New(), Title: "Ticket 1"},
	}
	mockRepo.On("Get", mock.Anything, req).Return(expected, 0, nil)
	mockSubtasks.On("GetByTicketIDs", mock.Anything, mock.Anything).Return((map[uuid.UUID][]*models.Subtask)(nil), nil)

	got, total, err := svc.Get(context.Background(), req)
	assert.NoError(t, err)
	assert.Equal(t, expected, got)
	assert.Equal(t, 0, total)
	mockPolicies.AssertExpectations(t)
}

func TestTicketService_Get_GroupFilter(t *testing.T) {
	mockRepo, _, mockSubtasks, _, _, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	groupID := uuid.New()
	req := &models.TicketFilter{
		Actor: &models.Actor{ID: actorID, Name: "test"},
		Limit: 20, Offset: 0,
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{groupID}, nil)
	mockGroups.On("GetMemberGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{}, nil)

	expected := []*models.Ticket{
		{ID: uuid.New(), Title: "Ticket 1"},
	}
	expectedFilter := &models.TicketFilter{
		Actor:                      &models.Actor{ID: actorID, Name: "test"},
		Limit:                      20,
		Offset:                     0,
		GroupIDs:                   []uuid.UUID{groupID},
		IncludeUngroupedAssignedTo: &actorID,
	}
	mockRepo.On("Get", mock.Anything, expectedFilter).Return(expected, 0, nil)
	mockSubtasks.On("GetByTicketIDs", mock.Anything, mock.Anything).Return((map[uuid.UUID][]*models.Subtask)(nil), nil)

	got, total, err := svc.Get(context.Background(), req)
	assert.NoError(t, err)
	assert.Equal(t, expected, got)
	assert.Equal(t, 0, total)
	assert.Equal(t, []uuid.UUID{groupID}, req.GroupIDs)
}

func TestTicketService_Get_NoGroups_ReturnsEmpty(t *testing.T) {
	mockRepo, _, _, _, _, mockGroups, mockPolicies, svc := ticketServiceFixtures()
	svc.groups = mockGroups

	actorID := uuid.New()
	req := &models.TicketFilter{
		Actor: &models.Actor{ID: actorID, Name: "test"},
		Limit: 20, Offset: 0,
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{}, nil)
	mockGroups.On("GetMemberGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{}, nil)

	expectedFilter := &models.TicketFilter{
		Actor:                      &models.Actor{ID: actorID, Name: "test"},
		Limit:                      20,
		Offset:                     0,
		IncludeUngroupedAssignedTo: &actorID,
	}
	mockRepo.On("Get", mock.Anything, expectedFilter).Return([]*models.Ticket{}, 0, nil)

	got, total, err := svc.Get(context.Background(), req)
	assert.NoError(t, err)
	assert.Empty(t, got)
	assert.Equal(t, 0, total)
}

func TestTicketService_Get_Assigned_Regular(t *testing.T) {
	mockRepo, _, mockSubtasks, _, _, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	managedID := uuid.New()
	memberID := uuid.New()
	mode := "assigned"
	req := &models.TicketFilter{
		Actor: &models.Actor{ID: actorID, Name: "test"},
		Mode:  &mode,
		Limit: 20, Offset: 0,
		ArchiveWithResolved: true,
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockGroups.On("GetMemberGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{memberID}, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{managedID}, nil)

	expected := []*models.Ticket{{ID: uuid.New(), Title: "Ticket 1"}}
	expectedFilter := &models.TicketFilter{
		Actor: &models.Actor{ID: actorID, Name: "test"},
		Mode:  &mode,
		Limit: 20, Offset: 0,
		ArchiveWithResolved: true,
		MyWork:              &models.MyWorkFilter{UserID: actorID, GroupIDs: []uuid.UUID{managedID, memberID}},
	}
	mockRepo.On("Get", mock.Anything, expectedFilter).Return(expected, 0, nil)
	mockSubtasks.On("GetByTicketIDs", mock.Anything, mock.Anything).Return((map[uuid.UUID][]*models.Subtask)(nil), nil)

	got, total, err := svc.Get(context.Background(), req)
	assert.NoError(t, err)
	assert.Equal(t, expected, got)
	assert.Equal(t, 0, total)
	mockRepo.AssertExpectations(t)
}

func TestTicketService_Get_Assigned_Supervisor(t *testing.T) {
	mockRepo, _, mockSubtasks, _, _, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	memberID := uuid.New()
	mode := "assigned"
	req := &models.TicketFilter{
		Actor: &models.Actor{ID: actorID, Name: "test"},
		Mode:  &mode,
		Limit: 20, Offset: 0,
		ArchiveWithResolved: true,
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(true, nil)
	mockGroups.On("GetMemberGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{memberID}, nil)

	expected := []*models.Ticket{{ID: uuid.New(), Title: "Ticket 1"}}
	expectedFilter := &models.TicketFilter{
		Actor: &models.Actor{ID: actorID, Name: "test"},
		Mode:  &mode,
		Limit: 20, Offset: 0,
		ArchiveWithResolved: true,
		MyWork:              &models.MyWorkFilter{UserID: actorID, GroupIDs: []uuid.UUID{memberID}},
	}
	mockRepo.On("Get", mock.Anything, expectedFilter).Return(expected, 0, nil)
	mockSubtasks.On("GetByTicketIDs", mock.Anything, mock.Anything).Return((map[uuid.UUID][]*models.Subtask)(nil), nil)

	got, total, err := svc.Get(context.Background(), req)
	assert.NoError(t, err)
	assert.Equal(t, expected, got)
	assert.Equal(t, 0, total)
	mockGroups.AssertNotCalled(t, "GetManagedGroups", mock.Anything, actorID, (*uuid.UUID)(nil))
}

func TestTicketService_Get_Created_Regular(t *testing.T) {
	mockRepo, _, mockSubtasks, _, _, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	mode := "created"
	req := &models.TicketFilter{
		Actor: &models.Actor{ID: actorID, Name: "test"},
		Mode:  &mode,
		Limit: 20, Offset: 0,
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockGroups.On("GetMemberGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{}, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{}, nil)

	expected := []*models.Ticket{{ID: uuid.New(), Title: "Ticket 1"}}
	expectedFilter := &models.TicketFilter{
		Actor:     &models.Actor{ID: actorID, Name: "test"},
		Mode:      &mode,
		Limit:     20,
		Offset:    0,
		CreatorID: &actorID,
	}
	mockRepo.On("Get", mock.Anything, expectedFilter).Return(expected, 0, nil)
	mockSubtasks.On("GetByTicketIDs", mock.Anything, mock.Anything).Return((map[uuid.UUID][]*models.Subtask)(nil), nil)

	got, total, err := svc.Get(context.Background(), req)
	assert.NoError(t, err)
	assert.Equal(t, expected, got)
	assert.Equal(t, 0, total)
}

func TestTicketService_Get_CreatedOrOwned_Regular(t *testing.T) {
	mockRepo, _, mockSubtasks, _, _, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	mode := "created_or_owned"
	req := &models.TicketFilter{
		Actor: &models.Actor{ID: actorID, Name: "test"},
		Mode:  &mode,
		Limit: 20, Offset: 0,
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockGroups.On("GetMemberGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{}, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{}, nil)

	expected := []*models.Ticket{{ID: uuid.New(), Title: "Ticket 1"}}
	expectedFilter := &models.TicketFilter{
		Actor:            &models.Actor{ID: actorID, Name: "test"},
		Mode:             &mode,
		Limit:            20,
		Offset:           0,
		CreatedOrOwnedBy: &actorID,
	}
	mockRepo.On("Get", mock.Anything, expectedFilter).Return(expected, 0, nil)
	mockSubtasks.On("GetByTicketIDs", mock.Anything, mock.Anything).Return((map[uuid.UUID][]*models.Subtask)(nil), nil)

	got, total, err := svc.Get(context.Background(), req)
	assert.NoError(t, err)
	assert.Equal(t, expected, got)
	assert.Equal(t, 0, total)
}

// TestTicketService_Get_MyTickets_ExplicitScope_NoGroupFallback: «Мои заявки» плагина
// (PluginListMine) задаёт CreatedOrOwnedBy напрямую, без mode. Такой явный скоуп
// «автор ИЛИ заказчик (либо наблюдатель)» не должен дополняться групповым fallback'ом:
// WHERE (creator OR owner OR notifier) AND (group IN (...) OR ungrouped-assigned)
// отсекал бы заявки авторов, созданных в группах, где их самого нет (например,
// исполнитель, создавший заявку через категорию).
func TestTicketService_Get_MyTickets_ExplicitScope_NoGroupFallback(t *testing.T) {
	mockRepo, _, mockSubtasks, _, _, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	req := &models.TicketFilter{
		Actor:            &models.Actor{ID: actorID, Name: "test"},
		CreatedOrOwnedBy: &actorID,
		Limit:            20,
		Offset:           0,
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)

	expected := []*models.Ticket{{ID: uuid.New(), Title: "Ticket 1"}}
	expectedFilter := &models.TicketFilter{
		Actor:            &models.Actor{ID: actorID, Name: "test"},
		CreatedOrOwnedBy: &actorID,
		Limit:            20,
		Offset:           0,
	}
	mockRepo.On("Get", mock.Anything, expectedFilter).Return(expected, 0, nil)
	mockSubtasks.On("GetByTicketIDs", mock.Anything, mock.Anything).Return((map[uuid.UUID][]*models.Subtask)(nil), nil)

	got, total, err := svc.Get(context.Background(), req)
	assert.NoError(t, err)
	assert.Equal(t, expected, got)
	assert.Equal(t, 0, total)
	mockGroups.AssertNotCalled(t, "GetManagedGroups", mock.Anything, actorID, (*uuid.UUID)(nil))
	mockGroups.AssertNotCalled(t, "GetMemberGroups", mock.Anything, actorID, (*uuid.UUID)(nil))
}

// TestTicketService_Get_Readable_Regular: режим readable (поиск заявки по номеру
// в Mattermost-боте) даёт scope «автор ИЛИ заказчик ИЛИ исполнитель ИЛИ группа»,
// а не только группы актора — иначе создатель вне группы тикета получал «заявка
// не найдена» на собственную заявку.
func TestTicketService_Get_Readable_Regular(t *testing.T) {
	mockRepo, _, mockSubtasks, _, _, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	managedID := uuid.New()
	memberID := uuid.New()
	mode := "readable"
	req := &models.TicketFilter{
		Actor: &models.Actor{ID: actorID, Name: "test"},
		Mode:  &mode,
		Limit: 20, Offset: 0,
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockGroups.On("GetMemberGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{memberID}, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{managedID}, nil)

	expected := []*models.Ticket{{ID: uuid.New(), Title: "Ticket 1"}}
	expectedFilter := &models.TicketFilter{
		Actor: &models.Actor{ID: actorID, Name: "test"},
		Mode:  &mode,
		Limit: 20, Offset: 0,
		ReadableBy: &models.MyWorkFilter{
			UserID:   actorID,
			GroupIDs: []uuid.UUID{managedID, memberID},
		},
	}
	mockRepo.On("Get", mock.Anything, expectedFilter).Return(expected, 0, nil)
	mockSubtasks.On("GetByTicketIDs", mock.Anything, mock.Anything).Return((map[uuid.UUID][]*models.Subtask)(nil), nil)

	got, total, err := svc.Get(context.Background(), req)
	assert.NoError(t, err)
	assert.Equal(t, expected, got)
	assert.Equal(t, 0, total)
	mockRepo.AssertExpectations(t)
}

func TestTicketService_GetByID_Success(t *testing.T) {
	mockRepo, _, mockSubtasks, mockAttachments, _, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	ticketID := uuid.New()
	req := &models.GetTicketByIdDTO{ID: ticketID, Actor: &models.Actor{ID: actorID, Name: "test"}}

	// Создатель заявки читает собственную заявку: coarse-гейт Casbin даёт роль
	// user, а решение принимает атрибутная модель (создатель). Автор здесь —
	// сотрудник (есть группа), иначе он был бы заказчиком без write-доступа.
	ticket := &models.Ticket{ID: ticketID, Title: "Test Ticket", Creator: models.UserShort{ID: actorID, Username: "test"}}
	mockRepo.On("GetByID", mock.Anything, req).Return(ticket, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceTicket), string(access.Read)).Return(true, nil)
	mockSubtasks.On("GetByTicketID", mock.Anything, ticketID, actorID).Return([]*models.Subtask{}, nil)
	mockAttachments.On("GetByEntity", mock.Anything, mock.AnythingOfType("*models.EntityAccessDTO")).Return([]*models.Attachment{}, nil)
	markUserAsEmployee(mockGroups, actorID)

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceTicket), string(access.Write)).Return(true, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceTicket), string(access.Delete)).Return(false, nil)
	mockSubtasks.On("GetUnresolvedCount", mock.Anything, ticketID).Return(0, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)

	got, err := svc.GetByID(context.Background(), req)
	assert.NoError(t, err)
	assert.Equal(t, ticket, got)
	assert.NotNil(t, got.Access)
	assert.True(t, got.Access.CanRead)
	assert.True(t, got.Access.CanWrite)
	assert.False(t, got.Access.CanDelete)
	assert.True(t, got.Access.CanWork)
}

func TestTicketService_Create_Success(t *testing.T) {
	mockRepo, mockLogs, _, _, mockNotifications, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	realmID := uuid.New()
	groupID := uuid.New()
	assigneeID := uuid.New()
	managerID := uuid.New()
	id := uuid.New()
	dto := &models.TicketDTO{
		ID:        &id,
		RealmID:   &realmID,
		Actor:     &models.Actor{ID: actorID, Name: "test"},
		Title:     "New Ticket",
		GroupID:   &groupID,
		CreatorID: actorID,
	}

	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceTicket), string(access.Write)).Return(true, nil)
	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockGroups.On("GetByID", mock.Anything, &models.GetGroupDTO{ID: groupID, RealmID: &realmID}).Return(&models.Group{
		ID:                groupID,
		DefaultAssigneeID: &assigneeID,
		ManagerID:         &managerID,
	}, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{}, nil)
	mockGroups.On("GetMemberGroups", mock.Anything, actorID, &realmID).Return([]uuid.UUID{}, nil)
	mockRepo.On("Create", mock.Anything, nil, dto).Return(nil)
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: id}).Return(&models.Ticket{ID: id}, nil)
	mockNotifications.On("TicketCreated", mock.Anything, mock.AnythingOfType("*models.Ticket"), mock.AnythingOfType("uuid.UUID")).Return(nil)

	err := svc.Create(context.Background(), dto)
	assert.NoError(t, err)
	assert.Equal(t, &actorID, dto.OwnerID, "заказчик по умолчанию — создатель")
	assert.Equal(t, &assigneeID, dto.AssigneeID)
	assert.Equal(t, &managerID, dto.ManagerID)
}

// TestTicketService_Create_CategoryDefaultDueDays проверяет, что менеджеру (правомочному
// задавать срок) при создании заявки проставляется срок по умолчанию из категории, если
// срок не задан явно.
func TestTicketService_Create_CategoryDefaultDueDays(t *testing.T) {
	mockRepo, mockLogs, _, _, mockNotifications, mockGroups, mockPolicies, svc := ticketServiceFixtures()
	mockCategories := new(mocks.MockCategoriesRepo)
	svc.categories = mockCategories

	actorID := uuid.New()
	realmID := uuid.New()
	groupID := uuid.New()
	categoryID := uuid.New()
	assigneeID := uuid.New()
	id := uuid.New()
	days := 3
	dto := &models.TicketDTO{
		ID:         &id,
		Actor:      &models.Actor{ID: actorID, Name: "test"},
		Title:      "Ticket",
		RealmID:    &realmID,
		GroupID:    &groupID,
		CategoryID: categoryID,
		CreatorID:  actorID,
	}

	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceTicket), string(access.Write)).Return(true, nil)
	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockGroups.On("GetByID", mock.Anything, &models.GetGroupDTO{ID: groupID, RealmID: &realmID}).Return(&models.Group{ID: groupID, DefaultAssigneeID: &assigneeID}, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{groupID}, nil)
	mockCategories.On("GetByID", mock.Anything, &models.GetCategoryByIdDTO{ID: categoryID, RealmID: realmID}).Return(&models.Category{ID: categoryID, GroupID: groupID, DefaultDueDays: &days}, nil)
	mockRepo.On("Create", mock.Anything, nil, mock.Anything).Return(nil)
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: id}).Return(&models.Ticket{ID: id}, nil)
	mockNotifications.On("TicketCreated", mock.Anything, mock.AnythingOfType("*models.Ticket"), mock.AnythingOfType("uuid.UUID")).Return(nil)

	before := time.Now()
	err := svc.Create(context.Background(), dto)
	after := time.Now()
	require.NoError(t, err)
	require.NotNil(t, dto.DueDate)
	expectedA := calendar.AddWorkingDaysMonFri(before, days, time.Local)
	expectedB := calendar.AddWorkingDaysMonFri(after, days, time.Local)
	assert.True(t, dto.DueDate.Equal(expectedA) || dto.DueDate.Equal(expectedB),
		"due=%v expected %v or %v", *dto.DueDate, expectedA, expectedB)
}

// TestTicketService_Create_CategoryDefaultDueDays_NotManager проверяет, что
// автоматический срок из категории проставляется всем создателям (свойство
// категории, а не право пользователя). canSetDueDate гейтит только ручную установку.
func TestTicketService_Create_CategoryDefaultDueDays_NotManager(t *testing.T) {
	mockRepo, mockLogs, _, _, mockNotifications, mockGroups, mockPolicies, svc := ticketServiceFixtures()
	mockCategories := new(mocks.MockCategoriesRepo)
	svc.categories = mockCategories

	actorID := uuid.New()
	realmID := uuid.New()
	groupID := uuid.New()
	categoryID := uuid.New()
	assigneeID := uuid.New()
	id := uuid.New()
	days := 3
	dto := &models.TicketDTO{
		ID:         &id,
		Actor:      &models.Actor{ID: actorID, Name: "test"},
		Title:      "Ticket",
		RealmID:    &realmID,
		GroupID:    &groupID,
		CategoryID: categoryID,
		CreatorID:  actorID,
	}

	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceTicket), string(access.Write)).Return(true, nil)
	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockGroups.On("GetByID", mock.Anything, &models.GetGroupDTO{ID: groupID, RealmID: &realmID}).Return(&models.Group{ID: groupID, DefaultAssigneeID: &assigneeID}, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{}, nil)
	// Заказчик без групп: не менеджер, не начальник области и не исполнитель.
	mockGroups.On("GetMemberGroups", mock.Anything, actorID, &realmID).Return([]uuid.UUID{}, nil)
	mockCategories.On("GetByID", mock.Anything, &models.GetCategoryByIdDTO{ID: categoryID, RealmID: realmID}).Return(&models.Category{ID: categoryID, GroupID: groupID, DefaultDueDays: &days}, nil)
	mockRepo.On("Create", mock.Anything, nil, mock.Anything).Return(nil)
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: id}).Return(&models.Ticket{ID: id}, nil)
	mockNotifications.On("TicketCreated", mock.Anything, mock.AnythingOfType("*models.Ticket"), mock.AnythingOfType("uuid.UUID")).Return(nil)

	before := time.Now()
	err := svc.Create(context.Background(), dto)
	after := time.Now()
	require.NoError(t, err)
	require.NotNil(t, dto.DueDate)
	expectedA := calendar.AddWorkingDaysMonFri(before, days, time.Local)
	expectedB := calendar.AddWorkingDaysMonFri(after, days, time.Local)
	assert.True(t, dto.DueDate.Equal(expectedA) || dto.DueDate.Equal(expectedB),
		"due=%v expected %v or %v", *dto.DueDate, expectedA, expectedB)
}

func TestTicketService_Create_WithSubtasks_Success(t *testing.T) {
	mockRepo, mockLogs, mockSubtasks, _, mockNotifications, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	realmID := uuid.New()
	groupID := uuid.New()
	assigneeID := uuid.New()
	managerID := uuid.New()
	id := uuid.New()
	dto := &models.TicketDTO{
		ID:        &id,
		RealmID:   &realmID,
		Actor:     &models.Actor{ID: actorID, Name: "test"},
		Title:     "New Ticket With Subtasks",
		GroupID:   &groupID,
		CreatorID: actorID,
		Subtasks: []*models.SubtaskDTO{
			{Title: "Subtask 1", Description: "first"},
			{Title: "Subtask 2"},
		},
	}

	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceTicket), string(access.Write)).Return(true, nil)
	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockGroups.On("GetByID", mock.Anything, &models.GetGroupDTO{ID: groupID, RealmID: &realmID}).Return(&models.Group{
		ID:                groupID,
		DefaultAssigneeID: &assigneeID,
		ManagerID:         &managerID,
	}, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{}, nil)
	mockGroups.On("GetMemberGroups", mock.Anything, actorID, &realmID).Return([]uuid.UUID{}, nil)
	mockRepo.On("Create", mock.Anything, nil, dto).Return(nil)
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil)
	mockSubtasks.On("CreateManyOnCreate", mock.Anything, mock.Anything, mock.AnythingOfType("[]*models.SubtaskDTO")).Return(nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: id}).Return(&models.Ticket{ID: id}, nil)
	mockNotifications.On("TicketCreated", mock.Anything, mock.AnythingOfType("*models.Ticket"), mock.AnythingOfType("uuid.UUID")).Return(nil)

	err := svc.Create(context.Background(), dto)
	assert.NoError(t, err)
	assert.Equal(t, id, dto.Subtasks[0].TicketID)
	assert.Equal(t, id, dto.Subtasks[1].TicketID)
	assert.Equal(t, dto.Actor, dto.Subtasks[0].Actor)
	assert.Equal(t, dto.Actor, dto.Subtasks[1].Actor)
	mockSubtasks.AssertCalled(t, "CreateManyOnCreate", mock.Anything, mock.Anything, mock.Anything)
}

func TestTicketService_Create_DueDate_NonManagerDenied(t *testing.T) {
	mockRepo, _, _, _, _, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	realmID := uuid.New()
	groupID := uuid.New()
	assigneeID := uuid.New()
	id := uuid.New()
	dueDate := time.Now().Add(48 * time.Hour)
	dto := &models.TicketDTO{
		ID:         &id,
		RealmID:    &realmID,
		Actor:      &models.Actor{ID: actorID, Name: "test"},
		Title:      "New Ticket",
		GroupID:    &groupID,
		CreatorID:  actorID,
		AssigneeID: &assigneeID,
		DueDate:    &dueDate,
	}

	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceTicket), string(access.Write)).Return(true, nil)
	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockGroups.On("GetByID", mock.Anything, &models.GetGroupDTO{ID: groupID, RealmID: &realmID}).Return(&models.Group{ID: groupID, DefaultAssigneeID: &assigneeID}, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{}, nil)
	// Заказчик без групп: не менеджер, не начальник области и не исполнитель.
	mockGroups.On("GetMemberGroups", mock.Anything, actorID, &realmID).Return([]uuid.UUID{}, nil)

	err := svc.Create(context.Background(), dto)
	assert.ErrorIs(t, err, models.ErrPermissionDenied)
	mockRepo.AssertNotCalled(t, "Create", mock.Anything, mock.Anything, mock.Anything)
}

func TestTicketService_Create_DueDate_ManagerAllowed(t *testing.T) {
	mockRepo, mockLogs, _, _, mockNotifications, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	realmID := uuid.New()
	groupID := uuid.New()
	assigneeID := uuid.New()
	id := uuid.New()
	dueDate := time.Now().Add(48 * time.Hour)
	dto := &models.TicketDTO{
		ID:         &id,
		RealmID:    &realmID,
		Actor:      &models.Actor{ID: actorID, Name: "test"},
		Title:      "New Ticket",
		GroupID:    &groupID,
		CreatorID:  actorID,
		AssigneeID: &assigneeID,
		DueDate:    &dueDate,
	}

	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceTicket), string(access.Write)).Return(true, nil)
	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockGroups.On("GetByID", mock.Anything, &models.GetGroupDTO{ID: groupID, RealmID: &realmID}).Return(&models.Group{ID: groupID, DefaultAssigneeID: &assigneeID}, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{groupID}, nil)
	mockRepo.On("Create", mock.Anything, nil, dto).Return(nil)
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: id}).Return(&models.Ticket{ID: id}, nil)
	mockNotifications.On("TicketCreated", mock.Anything, mock.AnythingOfType("*models.Ticket"), mock.AnythingOfType("uuid.UUID")).Return(nil)

	err := svc.Create(context.Background(), dto)
	assert.NoError(t, err)
	assert.Equal(t, &assigneeID, dto.AssigneeID)
}

// Исполнитель (участник группы, но не менеджер и не начальник области)
// может задать срок выполнения при создании заявки.
func TestTicketService_Create_DueDate_ExecutorAllowed(t *testing.T) {
	mockRepo, mockLogs, _, _, mockNotifications, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	realmID := uuid.New()
	memberGroupID := uuid.New()
	groupID := uuid.New()
	assigneeID := uuid.New()
	id := uuid.New()
	dueDate := time.Now().Add(48 * time.Hour)
	dto := &models.TicketDTO{
		ID:         &id,
		RealmID:    &realmID,
		Actor:      &models.Actor{ID: actorID, Name: "test"},
		Title:      "New Ticket",
		GroupID:    &groupID,
		CreatorID:  actorID,
		AssigneeID: &assigneeID,
		DueDate:    &dueDate,
	}

	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceTicket), string(access.Write)).Return(true, nil)
	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockGroups.On("GetByID", mock.Anything, &models.GetGroupDTO{ID: groupID, RealmID: &realmID}).Return(&models.Group{ID: groupID, DefaultAssigneeID: &assigneeID}, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{}, nil)
	mockGroups.On("GetMemberGroups", mock.Anything, actorID, &realmID).Return([]uuid.UUID{memberGroupID}, nil)
	mockRepo.On("Create", mock.Anything, nil, dto).Return(nil)
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: id}).Return(&models.Ticket{ID: id}, nil)
	mockNotifications.On("TicketCreated", mock.Anything, mock.AnythingOfType("*models.Ticket"), mock.AnythingOfType("uuid.UUID")).Return(nil)

	err := svc.Create(context.Background(), dto)
	require.NoError(t, err)
	require.NotNil(t, dto.DueDate)
	assert.WithinDuration(t, dueDate, *dto.DueDate, time.Second)
}

// Автосрок из категории теперь получает и исполнитель — он вправе задать срок
// вручную, поэтому дефолт категории ему не навязывается в обход прав.
func TestTicketService_Create_CategoryDefaultDueDays_Executor(t *testing.T) {
	mockRepo, mockLogs, _, _, mockNotifications, mockGroups, mockPolicies, svc := ticketServiceFixtures()
	mockCategories := new(mocks.MockCategoriesRepo)
	svc.categories = mockCategories

	actorID := uuid.New()
	realmID := uuid.New()
	memberGroupID := uuid.New()
	groupID := uuid.New()
	categoryID := uuid.New()
	assigneeID := uuid.New()
	id := uuid.New()
	days := 3
	dto := &models.TicketDTO{
		ID:         &id,
		Actor:      &models.Actor{ID: actorID, Name: "test"},
		Title:      "Ticket",
		RealmID:    &realmID,
		GroupID:    &groupID,
		CategoryID: categoryID,
		CreatorID:  actorID,
		AssigneeID: &assigneeID,
	}

	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceTicket), string(access.Write)).Return(true, nil)
	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockGroups.On("GetByID", mock.Anything, &models.GetGroupDTO{ID: groupID, RealmID: &realmID}).Return(&models.Group{ID: groupID, DefaultAssigneeID: &assigneeID}, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{}, nil)
	mockGroups.On("GetMemberGroups", mock.Anything, actorID, &realmID).Return([]uuid.UUID{memberGroupID}, nil)
	mockCategories.On("GetByID", mock.Anything, &models.GetCategoryByIdDTO{ID: categoryID, RealmID: realmID}).Return(&models.Category{ID: categoryID, GroupID: groupID, DefaultDueDays: &days}, nil)
	mockRepo.On("Create", mock.Anything, nil, mock.Anything).Return(nil)
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: id}).Return(&models.Ticket{ID: id}, nil)
	mockNotifications.On("TicketCreated", mock.Anything, mock.AnythingOfType("*models.Ticket"), mock.AnythingOfType("uuid.UUID")).Return(nil)

	before := time.Now()
	err := svc.Create(context.Background(), dto)
	after := time.Now()
	require.NoError(t, err)
	require.NotNil(t, dto.DueDate)
	expectedA := calendar.AddWorkingDaysMonFri(before, days, time.Local)
	expectedB := calendar.AddWorkingDaysMonFri(after, days, time.Local)
	assert.True(t, dto.DueDate.Equal(expectedA) || dto.DueDate.Equal(expectedB),
		"due=%v expected %v or %v", *dto.DueDate, expectedA, expectedB)
}

func TestTicketService_Create_MissingGroup(t *testing.T) {
	_, _, _, _, _, _, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	id := uuid.New()
	dto := &models.TicketDTO{
		ID:    &id,
		Actor: &models.Actor{ID: actorID, Name: "test"},
		Title: "New Ticket",
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceTicket), string(access.Write)).Return(true, nil)

	err := svc.Create(context.Background(), dto)
	assert.Error(t, err)
}

func TestTicketService_Create_Executor_OwnerDefaultsToCreator(t *testing.T) {
	mockRepo, mockLogs, _, _, mockNotifications, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	realmID := uuid.New()
	categoryID := uuid.New()
	groupID := uuid.New()
	assigneeID := uuid.New()
	id := uuid.New()
	dto := &models.TicketDTO{
		ID:         &id,
		Actor:      &models.Actor{ID: actorID, Name: "test"},
		Title:      "New Ticket",
		RealmID:    &realmID,
		CategoryID: categoryID,
		CreatorID:  actorID,
	}

	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceTicket), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{}, nil)
	mockGroups.On("GetMemberGroups", mock.Anything, actorID, &realmID).Return([]uuid.UUID{uuid.New()}, nil)
	mockGroups.On("GetByID", mock.Anything, &models.GetGroupDTO{ID: groupID, RealmID: &realmID}).Return(&models.Group{
		ID:                groupID,
		DefaultAssigneeID: &assigneeID,
	}, nil)
	mockCategories := new(mocks.MockCategoriesRepo)
	svc.categories = mockCategories
	mockCategories.On("GetByID", mock.Anything, &models.GetCategoryByIdDTO{ID: categoryID, RealmID: realmID}).Return(&models.Category{ID: categoryID, GroupID: groupID}, nil)
	mockRepo.On("Create", mock.Anything, nil, mock.Anything).Return(nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: id}).Return(&models.Ticket{ID: id}, nil)
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil)
	mockNotifications.On("TicketCreated", mock.Anything, mock.AnythingOfType("*models.Ticket"), mock.AnythingOfType("uuid.UUID")).Return(nil)

	err := svc.Create(context.Background(), dto)
	assert.NoError(t, err)
	assert.Equal(t, &actorID, dto.OwnerID, "заказчик по умолчанию — создатель")
	mockRepo.AssertCalled(t, "Create", mock.Anything, mock.Anything, mock.Anything)
}

func TestTicketService_Create_Executor_OwnGroup(t *testing.T) {
	mockRepo, mockLogs, _, _, mockNotifications, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	realmID := uuid.New()
	groupID := uuid.New()
	categoryID := uuid.New()
	ownerID := uuid.New()
	id := uuid.New()
	dto := &models.TicketDTO{
		ID:         &id,
		Actor:      &models.Actor{ID: actorID, Name: "test"},
		Title:      "New Ticket",
		RealmID:    &realmID,
		CategoryID: categoryID,
		OwnerID:    &ownerID,
		CreatorID:  actorID,
	}

	mockCategories := new(mocks.MockCategoriesRepo)
	svc.categories = mockCategories

	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceTicket), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{}, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, &realmID).Return([]uuid.UUID{}, nil)
	mockGroups.On("GetMemberGroups", mock.Anything, actorID, &realmID).Return([]uuid.UUID{groupID}, nil)
	svc.users.(*mocks.MockUserService).On("GetByID", mock.Anything, ownerID).Return(&models.UserData{
		ID: ownerID, IsActive: true,
		Realms: []*models.UserRealm{{RealmID: realmID, IsActive: true}},
	}, nil)
	mockGroups.On("GetByID", mock.Anything, &models.GetGroupDTO{ID: groupID, RealmID: &realmID}).Return(&models.Group{
		ID: groupID,
	}, nil)
	mockCategories.On("GetByID", mock.Anything, &models.GetCategoryByIdDTO{ID: categoryID, RealmID: realmID}).Return(&models.Category{
		ID:       categoryID,
		GroupID:  groupID,
		Priority: models.PriorityHigh,
	}, nil)
	mockRepo.On("Create", mock.Anything, nil, mock.Anything).Return(nil)
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: id}).Return(&models.Ticket{ID: id}, nil)
	mockNotifications.On("TicketCreated", mock.Anything, mock.Anything, mock.Anything).Return(nil)

	err := svc.Create(context.Background(), dto)
	assert.NoError(t, err)
	assert.Equal(t, groupID, *dto.GroupID)
	assert.Equal(t, actorID, *dto.AssigneeID)
	assert.Equal(t, models.PriorityHigh, dto.Priority)
	assert.Nil(t, dto.DueDate)
}

// Исполнитель может явно назначить исполнителем себя, даже если категория ведёт
// в чужую группу (берёт заявку на себя).
func TestTicketService_Create_Executor_SelfAssignForeignGroup(t *testing.T) {
	mockRepo, mockLogs, _, _, mockNotifications, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	realmID := uuid.New()
	memberGroupID := uuid.New()
	foreignGroupID := uuid.New()
	categoryID := uuid.New()
	ownerID := uuid.New()
	id := uuid.New()
	dto := &models.TicketDTO{
		ID:         &id,
		Actor:      &models.Actor{ID: actorID, Name: "test"},
		Title:      "New Ticket",
		RealmID:    &realmID,
		CategoryID: categoryID,
		OwnerID:    &ownerID,
		CreatorID:  actorID,
		AssigneeID: &actorID,
	}

	mockCategories := new(mocks.MockCategoriesRepo)
	svc.categories = mockCategories

	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceTicket), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{}, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, &realmID).Return([]uuid.UUID{}, nil)
	mockGroups.On("GetMemberGroups", mock.Anything, actorID, &realmID).Return([]uuid.UUID{memberGroupID}, nil)
	mockGroups.On("GetByID", mock.Anything, &models.GetGroupDTO{ID: foreignGroupID, RealmID: &realmID}).Return(&models.Group{
		ID: foreignGroupID,
	}, nil)
	svc.users.(*mocks.MockUserService).On("GetByID", mock.Anything, ownerID).Return(&models.UserData{
		ID: ownerID, IsActive: true,
		Realms: []*models.UserRealm{{RealmID: realmID, IsActive: true}},
	}, nil)
	svc.users.(*mocks.MockUserService).On("GetByID", mock.Anything, actorID).Return(&models.UserData{
		ID: actorID, IsActive: true,
		Realms: []*models.UserRealm{{RealmID: realmID, IsActive: true}},
	}, nil)
	mockCategories.On("GetByID", mock.Anything, &models.GetCategoryByIdDTO{ID: categoryID, RealmID: realmID}).Return(&models.Category{
		ID:       categoryID,
		GroupID:  foreignGroupID,
		Priority: models.PriorityHigh,
	}, nil)
	mockRepo.On("Create", mock.Anything, nil, mock.Anything).Return(nil)
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: id}).Return(&models.Ticket{ID: id}, nil)
	mockNotifications.On("TicketCreated", mock.Anything, mock.Anything, mock.Anything).Return(nil)

	err := svc.Create(context.Background(), dto)
	assert.NoError(t, err)
	assert.Equal(t, foreignGroupID, *dto.GroupID)
	assert.Equal(t, actorID, *dto.AssigneeID)
	assert.Equal(t, models.PriorityHigh, dto.Priority)
	assert.Nil(t, dto.DueDate)
}

// Исполнитель может назначить исполнителем любого активного исполнителя реалма.
func TestTicketService_Create_Executor_AnyRealmAssignee(t *testing.T) {
	mockRepo, mockLogs, _, _, mockNotifications, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	realmID := uuid.New()
	memberGroupID := uuid.New()
	foreignGroupID := uuid.New()
	categoryID := uuid.New()
	ownerID := uuid.New()
	foreignAssigneeID := uuid.New()
	id := uuid.New()
	dto := &models.TicketDTO{
		ID:         &id,
		Actor:      &models.Actor{ID: actorID, Name: "test"},
		Title:      "New Ticket",
		RealmID:    &realmID,
		CategoryID: categoryID,
		OwnerID:    &ownerID,
		CreatorID:  actorID,
		AssigneeID: &foreignAssigneeID,
	}

	mockCategories := new(mocks.MockCategoriesRepo)
	svc.categories = mockCategories

	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceTicket), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{}, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, &realmID).Return([]uuid.UUID{}, nil)
	mockGroups.On("GetMemberGroups", mock.Anything, actorID, &realmID).Return([]uuid.UUID{memberGroupID}, nil)
	mockGroups.On("GetByID", mock.Anything, &models.GetGroupDTO{ID: foreignGroupID, RealmID: &realmID}).Return(&models.Group{
		ID: foreignGroupID,
	}, nil)
	svc.users.(*mocks.MockUserService).On("GetByID", mock.Anything, ownerID).Return(&models.UserData{
		ID: ownerID, IsActive: true,
		Realms: []*models.UserRealm{{RealmID: realmID, IsActive: true}},
	}, nil)
	svc.users.(*mocks.MockUserService).On("GetByID", mock.Anything, foreignAssigneeID).Return(&models.UserData{
		ID: foreignAssigneeID, IsActive: true,
		Realms: []*models.UserRealm{{RealmID: realmID, IsActive: true}},
	}, nil)
	mockGroups.On("GetMemberGroups", mock.Anything, foreignAssigneeID, &realmID).Return([]uuid.UUID{foreignGroupID}, nil)
	mockCategories.On("GetByID", mock.Anything, &models.GetCategoryByIdDTO{ID: categoryID, RealmID: realmID}).Return(&models.Category{
		ID:       categoryID,
		GroupID:  foreignGroupID,
		Priority: models.PriorityHigh,
	}, nil)
	mockRepo.On("Create", mock.Anything, nil, mock.Anything).Return(nil)
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: id}).Return(&models.Ticket{ID: id}, nil)
	mockNotifications.On("TicketCreated", mock.Anything, mock.Anything, mock.Anything).Return(nil)

	err := svc.Create(context.Background(), dto)
	assert.NoError(t, err)
	assert.Equal(t, foreignGroupID, *dto.GroupID)
	assert.Equal(t, foreignAssigneeID, *dto.AssigneeID)
	assert.Equal(t, models.PriorityHigh, dto.Priority)
	assert.Nil(t, dto.DueDate)
}

// Назначенный исполнитель должен быть активным исполнителем области: неактивный
// или находящийся вне реалма исполнителем не принимается (ErrInvalidInput).
func TestTicketService_Create_Executor_NonExecutorAssignee_Denied(t *testing.T) {
	mockRepo, mockLogs, _, _, mockNotifications, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	realmID := uuid.New()
	memberGroupID := uuid.New()
	foreignGroupID := uuid.New()
	categoryID := uuid.New()
	ownerID := uuid.New()
	inactiveAssigneeID := uuid.New()
	id := uuid.New()
	dto := &models.TicketDTO{
		ID:         &id,
		Actor:      &models.Actor{ID: actorID, Name: "test"},
		Title:      "New Ticket",
		RealmID:    &realmID,
		CategoryID: categoryID,
		OwnerID:    &ownerID,
		CreatorID:  actorID,
		AssigneeID: &inactiveAssigneeID,
	}

	mockCategories := new(mocks.MockCategoriesRepo)
	svc.categories = mockCategories

	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceTicket), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{}, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, &realmID).Return([]uuid.UUID{}, nil)
	mockGroups.On("GetMemberGroups", mock.Anything, actorID, &realmID).Return([]uuid.UUID{memberGroupID}, nil)
	mockGroups.On("GetByID", mock.Anything, &models.GetGroupDTO{ID: foreignGroupID, RealmID: &realmID}).Return(&models.Group{
		ID: foreignGroupID,
	}, nil)
	svc.users.(*mocks.MockUserService).On("GetByID", mock.Anything, ownerID).Return(&models.UserData{
		ID: ownerID, IsActive: true,
		Realms: []*models.UserRealm{{RealmID: realmID, IsActive: true}},
	}, nil)
	svc.users.(*mocks.MockUserService).On("GetByID", mock.Anything, inactiveAssigneeID).Return(&models.UserData{
		ID: inactiveAssigneeID, IsActive: false,
		Realms: []*models.UserRealm{{RealmID: realmID, IsActive: true}},
	}, nil)
	mockCategories.On("GetByID", mock.Anything, &models.GetCategoryByIdDTO{ID: categoryID, RealmID: realmID}).Return(&models.Category{
		ID:       categoryID,
		GroupID:  foreignGroupID,
		Priority: models.PriorityHigh,
	}, nil)
	mockRepo.On("Create", mock.Anything, nil, mock.Anything).Return(nil)
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: id}).Return(&models.Ticket{ID: id}, nil)
	mockNotifications.On("TicketCreated", mock.Anything, mock.Anything, mock.Anything).Return(nil)

	err := svc.Create(context.Background(), dto)
	assert.ErrorIs(t, err, models.ErrInvalidInput)
	mockRepo.AssertNotCalled(t, "Create", mock.Anything, mock.Anything, mock.Anything)
}

// TestTicketService_Create_OwnerInactive_Denied — серверная часть правила выбора
// заказчика (P2): явно выбранный заказчик должен быть активным пользователем области,
// поэтому неактивный заказчик отклоняется доменной ошибкой ErrInvalidInput.
func TestTicketService_Create_OwnerInactive_Denied(t *testing.T) {
	mockRepo, mockLogs, _, _, mockNotifications, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	realmID := uuid.New()
	groupID := uuid.New()
	categoryID := uuid.New()
	ownerID := uuid.New()
	id := uuid.New()
	dto := &models.TicketDTO{
		ID:         &id,
		Actor:      &models.Actor{ID: actorID, Name: "test"},
		Title:      "New Ticket",
		RealmID:    &realmID,
		CategoryID: categoryID,
		OwnerID:    &ownerID,
		CreatorID:  actorID,
	}

	mockCategories := new(mocks.MockCategoriesRepo)
	svc.categories = mockCategories

	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceTicket), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{}, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, &realmID).Return([]uuid.UUID{}, nil)
	mockGroups.On("GetMemberGroups", mock.Anything, actorID, &realmID).Return([]uuid.UUID{groupID}, nil)
	mockGroups.On("GetByID", mock.Anything, &models.GetGroupDTO{ID: groupID, RealmID: &realmID}).Return(&models.Group{
		ID: groupID,
	}, nil)
	svc.users.(*mocks.MockUserService).On("GetByID", mock.Anything, ownerID).Return(&models.UserData{ID: ownerID, IsActive: false}, nil)
	mockCategories.On("GetByID", mock.Anything, &models.GetCategoryByIdDTO{ID: categoryID, RealmID: realmID}).Return(&models.Category{
		ID:       categoryID,
		GroupID:  groupID,
		Priority: models.PriorityHigh,
	}, nil)
	mockRepo.On("Create", mock.Anything, nil, mock.Anything).Return(nil)
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: id}).Return(&models.Ticket{ID: id}, nil)
	mockNotifications.On("TicketCreated", mock.Anything, mock.Anything, mock.Anything).Return(nil)

	err := svc.Create(context.Background(), dto)
	assert.ErrorIs(t, err, models.ErrInvalidInput)
	mockRepo.AssertNotCalled(t, "Create", mock.Anything, mock.Anything, mock.Anything)
}

// TestTicketService_Create_OwnerForeignRealm_Denied — заказчик должен быть активным
// участником именно области заявки: пользователь из другого realm (или с
// деактивированным членством) не становится заказчиком, иначе владение дало бы ему
// read-доступ к заявке чужой области.
func TestTicketService_Create_OwnerForeignRealm_Denied(t *testing.T) {
	mockRepo, _, _, _, _, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	realmID := uuid.New()
	foreignRealmID := uuid.New()
	groupID := uuid.New()
	categoryID := uuid.New()
	ownerID := uuid.New()
	id := uuid.New()
	dto := &models.TicketDTO{
		ID:         &id,
		Actor:      &models.Actor{ID: actorID, Name: "test"},
		Title:      "New Ticket",
		RealmID:    &realmID,
		CategoryID: categoryID,
		OwnerID:    &ownerID,
		CreatorID:  actorID,
	}

	mockCategories := new(mocks.MockCategoriesRepo)
	svc.categories = mockCategories

	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceTicket), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{}, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, &realmID).Return([]uuid.UUID{}, nil)
	mockGroups.On("GetMemberGroups", mock.Anything, actorID, &realmID).Return([]uuid.UUID{groupID}, nil)
	mockGroups.On("GetByID", mock.Anything, &models.GetGroupDTO{ID: groupID, RealmID: &realmID}).Return(&models.Group{
		ID: groupID,
	}, nil)
	svc.users.(*mocks.MockUserService).On("GetByID", mock.Anything, ownerID).Return(&models.UserData{
		ID: ownerID, IsActive: true,
		Realms: []*models.UserRealm{{RealmID: foreignRealmID, IsActive: true}},
	}, nil)
	mockCategories.On("GetByID", mock.Anything, &models.GetCategoryByIdDTO{ID: categoryID, RealmID: realmID}).Return(&models.Category{
		ID:       categoryID,
		GroupID:  groupID,
		Priority: models.PriorityHigh,
	}, nil)

	err := svc.Create(context.Background(), dto)
	assert.ErrorIs(t, err, models.ErrInvalidInput)
	mockRepo.AssertNotCalled(t, "Create", mock.Anything, mock.Anything, mock.Anything)
}

// Группа — часть реалма тикета: попытка привязать её к группе чужого реалма
// (по id из тела) давала бы её участникам read-доступ к заявке, менеджеру —
// write/delete, а ответственному по умолчанию — назначение исполнителем.
func TestTicketService_Create_ForeignRealmGroup_Denied(t *testing.T) {
	mockRepo, _, _, _, _, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	realmID := uuid.New()
	foreignGroupID := uuid.New()
	id := uuid.New()
	dto := &models.TicketDTO{
		ID:        &id,
		RealmID:   &realmID,
		Actor:     &models.Actor{ID: actorID, Name: "test"},
		Title:     "New Ticket",
		GroupID:   &foreignGroupID,
		CreatorID: actorID,
	}

	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceTicket), string(access.Write)).Return(true, nil)
	// Группа чужого реалма под предиктом realm найдена не будет.
	mockGroups.On("GetByID", mock.Anything, &models.GetGroupDTO{ID: foreignGroupID, RealmID: &realmID}).
		Return(nil, models.ErrNotFound)

	err := svc.Create(context.Background(), dto)
	assert.ErrorIs(t, err, models.ErrNotFound)
	mockRepo.AssertNotCalled(t, "Create", mock.Anything, mock.Anything, mock.Anything)
}

func TestTicketService_Update_Success(t *testing.T) {
	mockRepo, mockLogs, _, _, mockNotifications, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	ticketID := uuid.New()
	dto := &models.TicketDTO{
		ID:       &ticketID,
		Actor:    &models.Actor{ID: actorID, Name: "test"},
		Title:    "Updated Ticket",
		Provided: map[string]bool{"title": true},
	}

	oldTicket := &models.Ticket{
		ID:      ticketID,
		Title:   "Original Ticket",
		Creator: models.UserShort{ID: actorID},
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceTicket), string(access.Write)).Return(true, nil)
	// Создатель правит собственный заголовок: права «поверх» заявки не нужны,
	// поэтому supervisor-роли у него нет (IsRealmSupervisor → category/site write).
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)
	markUserAsEmployee(mockGroups, actorID)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)
	mockRepo.On("Update", mock.Anything, nil, dto).Return(nil)
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil)
	mockNotifications.On("TicketUpdated", mock.Anything, mock.AnythingOfType("*models.Ticket"), actorID, mock.Anything).Return(nil)

	err := svc.Update(context.Background(), dto)
	assert.NoError(t, err)
}

// TestTicketService_Update_SameOwner_NotValidated — форма редактирования отправляет
// все поля разом, поэтому текущий заказчик приходит эхом. Это не новый выбор: автор
// без групп (заказчик) должен править заголовок своей заявки, хотя выбирать заказчика
// ему нельзя (canPickOwner у него false). Иначе P2-валидация ломала бы правку полей.
func TestTicketService_Update_SameOwner_NotValidated(t *testing.T) {
	mockRepo, mockLogs, _, _, mockNotifications, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	ticketID := uuid.New()
	dto := &models.TicketDTO{
		ID:       &ticketID,
		Actor:    &models.Actor{ID: actorID, Name: "test"},
		Title:    "Updated Ticket",
		OwnerID:  &actorID,
		Provided: map[string]bool{"title": true, "ownerId": true},
	}

	oldTicket := &models.Ticket{
		ID:      ticketID,
		Title:   "Original Ticket",
		Creator: models.UserShort{ID: actorID},
		Owner:   &models.UserShort{ID: actorID},
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceTicket), string(access.Write)).Return(true, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)
	markUserAsEmployee(mockGroups, actorID)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)
	mockRepo.On("Update", mock.Anything, nil, dto).Return(nil)
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil)
	mockNotifications.On("TicketUpdated", mock.Anything, mock.AnythingOfType("*models.Ticket"), actorID, mock.Anything).Return(nil)

	err := svc.Update(context.Background(), dto)
	assert.NoError(t, err)
	svc.users.(*mocks.MockUserService).AssertNotCalled(t, "GetByID", mock.Anything, mock.Anything)
}

// TestTicketService_Update_ClearOwner_DefaultsToCreator — снятый в форме заказчик не
// пишет NULL (колонка tickets.owner_id NOT NULL): заявка снова становится «для создателя»,
// ровно как при создании без заказчика.
func TestTicketService_Update_ClearOwner_DefaultsToCreator(t *testing.T) {
	mockRepo, mockLogs, _, _, mockNotifications, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	ownerID := uuid.New()
	ticketID := uuid.New()
	dto := &models.TicketDTO{
		ID:       &ticketID,
		Actor:    &models.Actor{ID: actorID, Name: "test"},
		Provided: map[string]bool{"ownerId": true},
	}

	oldTicket := &models.Ticket{
		ID:      ticketID,
		Title:   "Original Ticket",
		Creator: models.UserShort{ID: actorID},
		Owner:   &models.UserShort{ID: ownerID},
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceTicket), string(access.Write)).Return(true, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)
	markUserAsEmployee(mockGroups, actorID)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)
	mockRepo.On("Update", mock.Anything, nil, dto).Return(nil)
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil)
	mockNotifications.On("TicketUpdated", mock.Anything, mock.AnythingOfType("*models.Ticket"), actorID, mock.Anything).Return(nil)
	svc.users.(*mocks.MockUserService).On("GetByID", mock.Anything, actorID).Return(&models.UserData{ID: actorID, IsActive: true}, nil)

	err := svc.Update(context.Background(), dto)
	assert.NoError(t, err)
	require.NotNil(t, dto.OwnerID)
	assert.Equal(t, actorID, *dto.OwnerID, "снятый заказчик заменяется создателем")
	mockRepo.AssertCalled(t, "Update", mock.Anything, mock.Anything, dto)
}

func TestTicketService_Update_FieldEdit_WriteNoRole_Denied(t *testing.T) {
	mockRepo, _, _, _, _, _, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	ticketID := uuid.New()
	dto := &models.TicketDTO{
		ID:       &ticketID,
		Actor:    &models.Actor{ID: actorID, Name: "test"},
		Title:    "Updated Ticket",
		Provided: map[string]bool{"title": true},
	}

	oldTicket := &models.Ticket{
		ID:      ticketID,
		Title:   "Original Ticket",
		Creator: models.UserShort{ID: uuid.New()},
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceTicket), string(access.Write)).Return(true, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)

	err := svc.Update(context.Background(), dto)
	assert.ErrorIs(t, err, models.ErrPermissionDenied)
	mockRepo.AssertNotCalled(t, "Update")
}

func TestTicketService_Update_ManagerIdDenied(t *testing.T) {
	mockRepo, _, _, _, _, _, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	ticketID := uuid.New()
	managerID := uuid.New()
	dto := &models.TicketDTO{
		ID:        &ticketID,
		Actor:     &models.Actor{ID: actorID, Name: "test"},
		ManagerID: &managerID,
		Provided:  map[string]bool{"managerId": true},
	}

	oldTicket := &models.Ticket{ID: ticketID, Title: "Original Ticket"}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceTicket), string(access.Write)).Return(true, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)

	err := svc.Update(context.Background(), dto)
	assert.ErrorIs(t, err, models.ErrPermissionDenied)
	mockRepo.AssertNotCalled(t, "Update", mock.Anything, mock.Anything, mock.Anything)
}

func TestTicketService_Update_ManagerIdEcho_Allowed(t *testing.T) {
	mockRepo, mockLogs, _, _, mockNotifications, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	managerID := uuid.New()
	groupID := uuid.New()
	ticketID := uuid.New()
	dto := &models.TicketDTO{
		ID:          &ticketID,
		Actor:       &models.Actor{ID: actorID, Name: "test"},
		Description: "Updated description",
		ManagerID:   &managerID,
		Provided:    map[string]bool{"description": true, "managerId": true},
	}

	oldTicket := &models.Ticket{
		ID:          ticketID,
		Title:       "Original Ticket",
		Description: "Original description",
		Status:      models.StatusOpen,
		Creator:     models.UserShort{ID: actorID},
		Group:       &models.GroupShort{ID: groupID, Name: "Test Group"},
		Manager:     &models.UserShort{ID: managerID},
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceTicket), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)
	mockRepo.On("Update", mock.Anything, nil, dto).Return(nil)
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil)
	mockNotifications.On("TicketUpdated", mock.Anything, mock.AnythingOfType("*models.Ticket"), actorID, mock.Anything).Return(nil)
	// Автор — сотрудник: для проверки «не заказчик» достаточно управляемых групп.
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{groupID}, nil)

	err := svc.Update(context.Background(), dto)
	assert.NoError(t, err)
	mockRepo.AssertExpectations(t)
	mockLogs.AssertExpectations(t)
}

func TestTicketService_Update_DueDate_ManagerAllowed(t *testing.T) {
	mockRepo, mockLogs, _, _, mockNotifications, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	groupID := uuid.New()
	ticketID := uuid.New()
	dueDate := time.Now().Add(48 * time.Hour)
	dto := &models.TicketDTO{
		ID:       &ticketID,
		Actor:    &models.Actor{ID: actorID, Name: "test"},
		DueDate:  &dueDate,
		Provided: map[string]bool{"dueDate": true},
	}

	oldTicket := &models.Ticket{
		ID:      ticketID,
		Title:   "Original Ticket",
		Status:  models.StatusOpen,
		Creator: models.UserShort{ID: uuid.New()},
		Group:   &models.GroupShort{ID: groupID},
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceTicket), string(access.Write)).Return(true, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{groupID}, nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)
	mockRepo.On("Update", mock.Anything, nil, dto).Return(nil)
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil)
	mockNotifications.On("TicketUpdated", mock.Anything, mock.AnythingOfType("*models.Ticket"), actorID, mock.Anything).Return(nil)

	err := svc.Update(context.Background(), dto)
	assert.NoError(t, err)
}

func TestTicketService_Update_DueDate_ExecutorDenied(t *testing.T) {
	mockRepo, _, _, _, _, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	groupID := uuid.New()
	ticketID := uuid.New()
	dueDate := time.Now().Add(48 * time.Hour)
	dto := &models.TicketDTO{
		ID:       &ticketID,
		Actor:    &models.Actor{ID: actorID, Name: "test"},
		DueDate:  &dueDate,
		Provided: map[string]bool{"dueDate": true},
	}

	oldTicket := &models.Ticket{
		ID:       ticketID,
		Title:    "Original Ticket",
		Status:   models.StatusOpen,
		Creator:  models.UserShort{ID: uuid.New()},
		Assignee: &models.UserShort{ID: actorID},
		Group:    &models.GroupShort{ID: groupID},
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceTicket), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{}, nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)

	err := svc.Update(context.Background(), dto)
	assert.ErrorIs(t, err, models.ErrPermissionDenied)
	mockRepo.AssertNotCalled(t, "Update", mock.Anything, mock.Anything, mock.Anything)
}

func TestTicketService_Update_Status_WriteNoRole_Denied(t *testing.T) {
	mockRepo, _, _, _, _, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	groupID := uuid.New()
	ticketID := uuid.New()
	dto := &models.TicketDTO{
		ID:       &ticketID,
		Actor:    &models.Actor{ID: actorID, Name: "test"},
		Status:   models.StatusInProgress,
		Provided: map[string]bool{"status": true},
	}

	oldTicket := &models.Ticket{
		ID:       ticketID,
		Title:    "Original Ticket",
		Status:   models.StatusOpen,
		Creator:  models.UserShort{ID: uuid.New()},
		Assignee: &models.UserShort{ID: uuid.New()},
		Group:    &models.GroupShort{ID: groupID},
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceTicket), string(access.Write)).Return(true, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{}, nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)

	err := svc.Update(context.Background(), dto)
	assert.ErrorIs(t, err, models.ErrPermissionDenied)
	mockRepo.AssertNotCalled(t, "Update", mock.Anything, mock.Anything, mock.Anything)
}

func TestTicketService_Update_Status_ManagerAllowed(t *testing.T) {
	mockRepo, mockLogs, _, _, mockNotifications, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	groupID := uuid.New()
	ticketID := uuid.New()
	dto := &models.TicketDTO{
		ID:       &ticketID,
		Actor:    &models.Actor{ID: actorID, Name: "test"},
		Status:   models.StatusInProgress,
		Provided: map[string]bool{"status": true},
	}

	oldTicket := &models.Ticket{
		ID:       ticketID,
		Title:    "Original Ticket",
		Status:   models.StatusOpen,
		Creator:  models.UserShort{ID: uuid.New()},
		Assignee: &models.UserShort{ID: uuid.New()},
		Group:    &models.GroupShort{ID: groupID},
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceTicket), string(access.Write)).Return(true, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{groupID}, nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)
	mockRepo.On("Update", mock.Anything, nil, dto).Return(nil)
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil)
	mockNotifications.On("TicketUpdated", mock.Anything, mock.AnythingOfType("*models.Ticket"), actorID, mock.Anything).Return(nil)

	err := svc.Update(context.Background(), dto)
	assert.NoError(t, err)
}

func TestTicketService_Update_StatusOnly_Assignee(t *testing.T) {
	mockRepo, mockLogs, _, _, mockNotifications, _, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	ticketID := uuid.New()
	dto := &models.TicketDTO{
		ID:       &ticketID,
		Actor:    &models.Actor{ID: actorID, Name: "test"},
		Status:   models.StatusInProgress,
		Provided: map[string]bool{"status": true},
	}

	oldTicket := &models.Ticket{
		ID:       ticketID,
		Title:    "Original Ticket",
		Priority: models.PriorityHigh,
		Status:   models.StatusOpen,
		Creator:  models.UserShort{ID: uuid.New()},
		Assignee: &models.UserShort{ID: actorID},
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceTicket), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)
	mockRepo.On("Update", mock.Anything, nil, dto).Return(nil)
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil)
	mockNotifications.On("TicketUpdated", mock.Anything, mock.AnythingOfType("*models.Ticket"), actorID, mock.Anything).Return(nil)

	err := svc.Update(context.Background(), dto)
	assert.NoError(t, err)
	mockRepo.AssertExpectations(t)
	mockLogs.AssertExpectations(t)
	mockNotifications.AssertExpectations(t)
}

func TestTicketService_Update_Assignee_SetResolved_Success(t *testing.T) {
	mockRepo, mockLogs, mockSubtasks, _, mockNotifications, _, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	ticketID := uuid.New()
	dto := &models.TicketDTO{
		ID:       &ticketID,
		Actor:    &models.Actor{ID: actorID, Name: "test"},
		Status:   models.StatusResolved,
		Provided: map[string]bool{"status": true},
	}

	oldTicket := &models.Ticket{
		ID:       ticketID,
		Title:    "Original Ticket",
		Status:   models.StatusInProgress,
		Creator:  models.UserShort{ID: uuid.New()},
		Assignee: &models.UserShort{ID: actorID},
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceTicket), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)
	mockSubtasks.On("GetUnresolvedCount", mock.Anything, ticketID).Return(0, nil)
	mockRepo.On("Update", mock.Anything, nil, dto).Return(nil)
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil)
	mockNotifications.On("TicketUpdated", mock.Anything, mock.AnythingOfType("*models.Ticket"), actorID, mock.Anything).Return(nil)

	err := svc.Update(context.Background(), dto)
	assert.NoError(t, err)
	assert.NotNil(t, dto.ResolvedAt)
	assert.Nil(t, dto.ClosedAt)
	mockRepo.AssertExpectations(t)
}

// Переход в «замороженный» статус снимает temporary-пины заявки у всех
// пользователей — иначе пин остаётся навсегда (кнопка «Открепить» скрыта).
func TestTicketService_Update_Resolve_CleansTemporaryFavorites(t *testing.T) {
	mockRepo, mockLogs, mockSubtasks, _, mockNotifications, _, mockPolicies, svc, favorites := ticketServiceFixturesWithFavorites()

	actorID := uuid.New()
	ticketID := uuid.New()
	dto := &models.TicketDTO{
		ID:       &ticketID,
		Actor:    &models.Actor{ID: actorID, Name: "test"},
		Status:   models.StatusResolved,
		Provided: map[string]bool{"status": true},
	}

	oldTicket := &models.Ticket{
		ID:       ticketID,
		Title:    "Original Ticket",
		Status:   models.StatusInProgress,
		Creator:  models.UserShort{ID: uuid.New()},
		Assignee: &models.UserShort{ID: actorID},
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceTicket), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)
	mockSubtasks.On("GetUnresolvedCount", mock.Anything, ticketID).Return(0, nil)
	mockRepo.On("Update", mock.Anything, nil, dto).Return(nil)
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil)
	mockNotifications.On("TicketUpdated", mock.Anything, mock.AnythingOfType("*models.Ticket"), actorID, mock.Anything).Return(nil)

	err := svc.Update(context.Background(), dto)
	assert.NoError(t, err)
	assert.Equal(t, []uuid.UUID{ticketID}, favorites.ticketIDs())
}

// Обычная смена статуса (в активный) пины не трогает.
func TestTicketService_Update_ActiveStatus_KeepsTemporaryFavorites(t *testing.T) {
	mockRepo, mockLogs, _, _, mockNotifications, _, mockPolicies, svc, favorites := ticketServiceFixturesWithFavorites()

	actorID := uuid.New()
	ticketID := uuid.New()
	dto := &models.TicketDTO{
		ID:       &ticketID,
		Actor:    &models.Actor{ID: actorID, Name: "test"},
		Status:   models.StatusPending,
		Provided: map[string]bool{"status": true},
	}

	oldTicket := &models.Ticket{
		ID:       ticketID,
		Title:    "Original Ticket",
		Status:   models.StatusInProgress,
		Creator:  models.UserShort{ID: uuid.New()},
		Assignee: &models.UserShort{ID: actorID},
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceTicket), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)
	mockRepo.On("Update", mock.Anything, nil, dto).Return(nil)
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil)
	mockNotifications.On("TicketUpdated", mock.Anything, mock.AnythingOfType("*models.Ticket"), actorID, mock.Anything).Return(nil)

	err := svc.Update(context.Background(), dto)
	assert.NoError(t, err)
	assert.Empty(t, favorites.ticketIDs())
}

// Сбой очистки откатывает и смену статуса: иначе заявка осталась бы замороженной
// с пином, который нельзя снять из UI.
func TestTicketService_Update_Resolve_CleanupError(t *testing.T) {
	mockRepo, mockLogs, mockSubtasks, _, _, _, mockPolicies, svc, favorites := ticketServiceFixturesWithFavorites()

	actorID := uuid.New()
	ticketID := uuid.New()
	dto := &models.TicketDTO{
		ID:       &ticketID,
		Actor:    &models.Actor{ID: actorID, Name: "test"},
		Status:   models.StatusResolved,
		Provided: map[string]bool{"status": true},
	}

	oldTicket := &models.Ticket{
		ID:       ticketID,
		Title:    "Original Ticket",
		Status:   models.StatusInProgress,
		Creator:  models.UserShort{ID: uuid.New()},
		Assignee: &models.UserShort{ID: actorID},
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceTicket), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)
	mockSubtasks.On("GetUnresolvedCount", mock.Anything, ticketID).Return(0, nil)
	mockRepo.On("Update", mock.Anything, nil, dto).Return(nil)
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil)
	favorites.err = errors.New("favorites are unavailable")

	err := svc.Update(context.Background(), dto)
	assert.Error(t, err)
}

func TestTicketService_Update_Resolve_UnresolvedSubtasks_Denied(t *testing.T) {
	mockRepo, _, mockSubtasks, _, _, _, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	ticketID := uuid.New()
	dto := &models.TicketDTO{
		ID:       &ticketID,
		Actor:    &models.Actor{ID: actorID, Name: "test"},
		Status:   models.StatusResolved,
		Provided: map[string]bool{"status": true},
	}

	oldTicket := &models.Ticket{
		ID:       ticketID,
		Title:    "Original Ticket",
		Status:   models.StatusInProgress,
		Creator:  models.UserShort{ID: uuid.New()},
		Assignee: &models.UserShort{ID: actorID},
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceTicket), string(access.Write)).Return(false, nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)
	mockSubtasks.On("GetUnresolvedCount", mock.Anything, ticketID).Return(1, nil)

	err := svc.Update(context.Background(), dto)
	assert.ErrorIs(t, err, models.ErrSubtasksNotResolved)
	assert.Nil(t, dto.ResolvedAt)
	mockRepo.AssertExpectations(t)
	mockRepo.AssertNotCalled(t, "Update")
}

func TestTicketService_Update_Resolve_CancelledSubtasks_Success(t *testing.T) {
	mockRepo, mockLogs, mockSubtasks, _, mockNotifications, _, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	ticketID := uuid.New()
	dto := &models.TicketDTO{
		ID:       &ticketID,
		Actor:    &models.Actor{ID: actorID, Name: "test"},
		Status:   models.StatusResolved,
		Provided: map[string]bool{"status": true},
	}

	oldTicket := &models.Ticket{
		ID:       ticketID,
		Title:    "Original Ticket",
		Status:   models.StatusInProgress,
		Creator:  models.UserShort{ID: uuid.New()},
		Assignee: &models.UserShort{ID: actorID},
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceTicket), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)
	mockSubtasks.On("GetUnresolvedCount", mock.Anything, ticketID).Return(0, nil)
	mockRepo.On("Update", mock.Anything, nil, dto).Return(nil)
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil)
	mockNotifications.On("TicketUpdated", mock.Anything, mock.AnythingOfType("*models.Ticket"), actorID, mock.Anything).Return(nil)

	err := svc.Update(context.Background(), dto)
	assert.NoError(t, err)
	mockRepo.AssertExpectations(t)
}

func TestTicketService_Update_Resolve_SubtaskCheckError(t *testing.T) {
	mockRepo, _, mockSubtasks, _, _, _, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	ticketID := uuid.New()
	dto := &models.TicketDTO{
		ID:       &ticketID,
		Actor:    &models.Actor{ID: actorID, Name: "test"},
		Status:   models.StatusResolved,
		Provided: map[string]bool{"status": true},
	}

	oldTicket := &models.Ticket{
		ID:       ticketID,
		Title:    "Original Ticket",
		Status:   models.StatusInProgress,
		Creator:  models.UserShort{ID: uuid.New()},
		Assignee: &models.UserShort{ID: actorID},
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceTicket), string(access.Write)).Return(false, nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)
	mockSubtasks.On("GetUnresolvedCount", mock.Anything, ticketID).Return(0, assert.AnError)

	err := svc.Update(context.Background(), dto)
	assert.Error(t, err)
	assert.ErrorIs(t, err, assert.AnError)
	mockRepo.AssertNotCalled(t, "Update")
}

func TestTicketService_Update_Assignee_SetClosed_Denied(t *testing.T) {
	mockRepo, _, _, _, _, _, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	ticketID := uuid.New()
	dto := &models.TicketDTO{
		ID:       &ticketID,
		Actor:    &models.Actor{ID: actorID, Name: "test"},
		Status:   models.StatusClosed,
		Provided: map[string]bool{"status": true},
	}

	oldTicket := &models.Ticket{
		ID:       ticketID,
		Title:    "Original Ticket",
		Status:   models.StatusInProgress,
		Creator:  models.UserShort{ID: uuid.New()},
		Assignee: &models.UserShort{ID: actorID},
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)

	err := svc.Update(context.Background(), dto)
	assert.ErrorIs(t, err, models.ErrPermissionDenied)
	mockRepo.AssertExpectations(t)
	mockRepo.AssertNotCalled(t, "Update")
}

func TestTicketService_Update_Creator_SetClosed_Success(t *testing.T) {
	mockRepo, mockLogs, _, _, mockNotifications, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	groupID := uuid.New()
	ticketID := uuid.New()
	dto := &models.TicketDTO{
		ID:       &ticketID,
		Actor:    &models.Actor{ID: actorID, Name: "test"},
		Status:   models.StatusClosed,
		Provided: map[string]bool{"status": true},
	}

	oldTicket := &models.Ticket{
		ID:      ticketID,
		Title:   "Original Ticket",
		Status:  models.StatusResolved,
		Creator: models.UserShort{ID: actorID},
		Group:   &models.GroupShort{ID: groupID, Name: "Test Group"},
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceTicket), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)
	markUserAsEmployee(mockGroups, actorID)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)
	mockRepo.On("Update", mock.Anything, nil, dto).Return(nil)
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil)
	mockNotifications.On("TicketUpdated", mock.Anything, mock.AnythingOfType("*models.Ticket"), actorID, mock.Anything).Return(nil)

	err := svc.Update(context.Background(), dto)
	assert.NoError(t, err)
	assert.NotNil(t, dto.ClosedAt)
	mockRepo.AssertExpectations(t)
}

// TestTicketService_Update_CreatorNotOwner_Cancel_Denied — автор без групп,
// не владелец заявки, не может её отменить: права owner-переходов есть только
// у владельца, а не у автора.
func TestTicketService_Update_CreatorNotOwner_Cancel_Denied(t *testing.T) {
	mockRepo, _, _, _, _, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	ownerID := uuid.New()
	groupID := uuid.New()
	ticketID := uuid.New()
	dto := &models.TicketDTO{
		ID:       &ticketID,
		Actor:    &models.Actor{ID: actorID, Name: "test"},
		Status:   models.StatusCancelled,
		Provided: map[string]bool{"status": true},
	}

	oldTicket := &models.Ticket{
		ID:      ticketID,
		Title:   "Original Ticket",
		Status:  models.StatusOpen,
		Creator: models.UserShort{ID: actorID},
		Owner:   &models.UserShort{ID: ownerID},
		Group:   &models.GroupShort{ID: groupID, Name: "Test Group"},
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)
	// Автор без групп — «заказчик»: ни управляемых, ни членских групп.
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{}, nil)
	mockGroups.On("GetMemberGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{}, nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)

	err := svc.Update(context.Background(), dto)
	assert.ErrorIs(t, err, models.ErrPermissionDenied)
	mockRepo.AssertExpectations(t)
}

// TestTicketService_Update_CreatorWithoutOwner_Cancel_Success — автор без групп
// и без владельца может отменить свою заявку: ownerTransitionAllowed разрешает
// open → cancelled для автора, когда владелец не задан.
func TestTicketService_Update_CreatorWithoutOwner_Cancel_Success(t *testing.T) {
	mockRepo, mockLogs, _, _, mockNotifications, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	groupID := uuid.New()
	ticketID := uuid.New()
	dto := &models.TicketDTO{
		ID:       &ticketID,
		Actor:    &models.Actor{ID: actorID, Name: "test"},
		Status:   models.StatusCancelled,
		Provided: map[string]bool{"status": true},
	}

	oldTicket := &models.Ticket{
		ID:      ticketID,
		Title:   "Original Ticket",
		Status:  models.StatusOpen,
		Creator: models.UserShort{ID: actorID},
		// Owner не задан
		Group: &models.GroupShort{ID: groupID, Name: "Test Group"},
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)
	// Автор без групп — «заказчик»: ни управляемых, ни членских групп.
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{}, nil)
	mockGroups.On("GetMemberGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{}, nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)
	mockRepo.On("Update", mock.Anything, nil, dto).Return(nil)
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil)
	mockNotifications.On("TicketUpdated", mock.Anything, mock.AnythingOfType("*models.Ticket"), actorID, mock.Anything).Return(nil)
	svc.users.(*mocks.MockUserService).On("GetByID", mock.Anything, actorID).Return(&models.UserData{ID: actorID, IsActive: true}, nil)

	err := svc.Update(context.Background(), dto)
	assert.NoError(t, err)
	mockRepo.AssertExpectations(t)
}

// TestTicketService_Update_CustomerCreator_NotOwner_ArbitraryStatus_Denied — автор без
// групп не переводит активную заявку в произвольный статус (open → in_progress):
// ownerTransitionAllowed оставляет ему только решения владельца (отмена/подтверждение/
// возврат).
func TestTicketService_Update_CustomerCreator_NotOwner_ArbitraryStatus_Denied(t *testing.T) {
	mockRepo, _, _, _, _, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	ownerID := uuid.New()
	groupID := uuid.New()
	ticketID := uuid.New()
	dto := &models.TicketDTO{
		ID:       &ticketID,
		Actor:    &models.Actor{ID: actorID, Name: "test"},
		Status:   models.StatusInProgress,
		Provided: map[string]bool{"status": true},
	}

	oldTicket := &models.Ticket{
		ID:      ticketID,
		Title:   "Original Ticket",
		Status:  models.StatusOpen,
		Creator: models.UserShort{ID: actorID},
		Owner:   &models.UserShort{ID: ownerID},
		Group:   &models.GroupShort{ID: groupID, Name: "Test Group"},
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{}, nil)
	mockGroups.On("GetMemberGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{}, nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)

	err := svc.Update(context.Background(), dto)
	assert.ErrorIs(t, err, models.ErrPermissionDenied)
	mockRepo.AssertNotCalled(t, "Update")
}

func TestTicketService_Update_Close_NotResolved_Denied(t *testing.T) {
	mockRepo, _, _, _, _, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	groupID := uuid.New()
	ticketID := uuid.New()
	dto := &models.TicketDTO{
		ID:       &ticketID,
		Actor:    &models.Actor{ID: actorID, Name: "test"},
		Status:   models.StatusClosed,
		Provided: map[string]bool{"status": true},
	}

	oldTicket := &models.Ticket{
		ID:      ticketID,
		Title:   "Original Ticket",
		Status:  models.StatusInProgress,
		Creator: models.UserShort{ID: actorID},
		Group:   &models.GroupShort{ID: groupID, Name: "Test Group"},
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceTicket), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)
	markUserAsEmployee(mockGroups, actorID)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)

	err := svc.Update(context.Background(), dto)
	assert.ErrorIs(t, err, models.ErrCloseRequiresResolved)
	mockRepo.AssertExpectations(t)
	mockRepo.AssertNotCalled(t, "Update")
}

func TestTicketService_Update_Manager_SetCancelled_Success(t *testing.T) {
	mockRepo, mockLogs, _, _, mockNotifications, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	groupID := uuid.New()
	ticketID := uuid.New()
	dto := &models.TicketDTO{
		ID:       &ticketID,
		Actor:    &models.Actor{ID: actorID, Name: "test"},
		Status:   models.StatusCancelled,
		Provided: map[string]bool{"status": true},
	}

	oldTicket := &models.Ticket{
		ID:      ticketID,
		Title:   "Original Ticket",
		Status:  models.StatusInProgress,
		Creator: models.UserShort{ID: uuid.New()},
		Group:   &models.GroupShort{ID: groupID, Name: "Test Group"},
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceTicket), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{groupID}, nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)
	mockRepo.On("Update", mock.Anything, nil, dto).Return(nil)
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil)
	mockNotifications.On("TicketUpdated", mock.Anything, mock.AnythingOfType("*models.Ticket"), actorID, mock.Anything).Return(nil)

	err := svc.Update(context.Background(), dto)
	assert.NoError(t, err)
	assert.NotNil(t, dto.ClosedAt)
	mockRepo.AssertExpectations(t)
}

func TestTicketService_Update_Owner_Accept_FromResolved_Success(t *testing.T) {
	mockRepo, mockLogs, _, _, mockNotifications, _, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	ticketID := uuid.New()
	dto := &models.TicketDTO{
		ID:       &ticketID,
		Actor:    &models.Actor{ID: actorID, Name: "test"},
		Status:   models.StatusClosed,
		Provided: map[string]bool{"status": true},
	}

	oldTicket := &models.Ticket{
		ID:      ticketID,
		Title:   "Original Ticket",
		Status:  models.StatusResolved,
		Creator: models.UserShort{ID: uuid.New()},
		Owner:   &models.UserShort{ID: actorID},
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceTicket), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)
	mockRepo.On("Update", mock.Anything, nil, dto).Return(nil)
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil)
	mockNotifications.On("TicketUpdated", mock.Anything, mock.AnythingOfType("*models.Ticket"), actorID, mock.Anything).Return(nil)

	err := svc.Update(context.Background(), dto)
	assert.NoError(t, err)
	assert.NotNil(t, dto.ClosedAt)
	mockRepo.AssertExpectations(t)
}

func TestTicketService_Update_Owner_ReturnToWork_FromResolved_Success(t *testing.T) {
	mockRepo, mockLogs, _, _, mockNotifications, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	groupID := uuid.New()
	ticketID := uuid.New()
	dto := &models.TicketDTO{
		ID:       &ticketID,
		Actor:    &models.Actor{ID: actorID, Name: "test"},
		Status:   models.StatusInProgress,
		Provided: map[string]bool{"status": true},
	}

	resolvedAt := time.Now()
	oldTicket := &models.Ticket{
		ID:         ticketID,
		Title:      "Original Ticket",
		Status:     models.StatusResolved,
		Creator:    models.UserShort{ID: uuid.New()},
		Owner:      &models.UserShort{ID: actorID},
		ResolvedAt: &resolvedAt,
		Group:      &models.GroupShort{ID: groupID, Name: "Test Group"},
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceTicket), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{}, nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)
	mockRepo.On("Update", mock.Anything, nil, dto).Return(nil)
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil)
	mockNotifications.On("TicketUpdated", mock.Anything, mock.AnythingOfType("*models.Ticket"), actorID, mock.Anything).Return(nil)

	err := svc.Update(context.Background(), dto)
	assert.NoError(t, err)
	assert.Nil(t, dto.ResolvedAt)
	assert.Nil(t, dto.ClosedAt)
	// Возврат основной в работу не снимает пометку дублей: они остаются
	// закрытыми, пока исполнитель явно не отвяжет каждый из них.
	mockRepo.AssertNotCalled(t, "ClearDuplicate", mock.Anything, mock.Anything, mock.Anything)
	mockRepo.AssertNotCalled(t, "RepointDuplicates", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	mockRepo.AssertNotCalled(t, "DeleteDuplicateNotifiers", mock.Anything, mock.Anything, mock.Anything)
	mockRepo.AssertExpectations(t)
}

func TestTicketService_Update_Owner_Cancel_FromOpen_Success(t *testing.T) {
	mockRepo, mockLogs, _, _, mockNotifications, _, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	ticketID := uuid.New()
	dto := &models.TicketDTO{
		ID:       &ticketID,
		Actor:    &models.Actor{ID: actorID, Name: "test"},
		Status:   models.StatusCancelled,
		Provided: map[string]bool{"status": true},
	}

	oldTicket := &models.Ticket{
		ID:      ticketID,
		Title:   "Original Ticket",
		Status:  models.StatusOpen,
		Creator: models.UserShort{ID: uuid.New()},
		Owner:   &models.UserShort{ID: actorID},
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceTicket), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)
	mockRepo.On("Update", mock.Anything, nil, dto).Return(nil)
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil)
	mockNotifications.On("TicketUpdated", mock.Anything, mock.AnythingOfType("*models.Ticket"), actorID, mock.Anything).Return(nil)

	err := svc.Update(context.Background(), dto)
	assert.NoError(t, err)
	assert.NotNil(t, dto.ClosedAt)
	mockRepo.AssertExpectations(t)
}

func TestTicketService_Update_Owner_Cancel_FromInProgress_Denied(t *testing.T) {
	mockRepo, _, _, _, _, _, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	ticketID := uuid.New()
	dto := &models.TicketDTO{
		ID:       &ticketID,
		Actor:    &models.Actor{ID: actorID, Name: "test"},
		Status:   models.StatusCancelled,
		Provided: map[string]bool{"status": true},
	}

	oldTicket := &models.Ticket{
		ID:      ticketID,
		Title:   "Original Ticket",
		Status:  models.StatusInProgress,
		Creator: models.UserShort{ID: uuid.New()},
		Owner:   &models.UserShort{ID: actorID},
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)

	err := svc.Update(context.Background(), dto)
	assert.ErrorIs(t, err, models.ErrPermissionDenied)
	mockRepo.AssertExpectations(t)
	mockRepo.AssertNotCalled(t, "Update")
}

func TestTicketService_Update_Owner_Cancel_FromResolved_Denied(t *testing.T) {
	mockRepo, _, _, _, _, _, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	ticketID := uuid.New()
	dto := &models.TicketDTO{
		ID:       &ticketID,
		Actor:    &models.Actor{ID: actorID, Name: "test"},
		Status:   models.StatusCancelled,
		Provided: map[string]bool{"status": true},
	}

	oldTicket := &models.Ticket{
		ID:      ticketID,
		Title:   "Original Ticket",
		Status:  models.StatusResolved,
		Creator: models.UserShort{ID: uuid.New()},
		Owner:   &models.UserShort{ID: actorID},
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)

	err := svc.Update(context.Background(), dto)
	assert.ErrorIs(t, err, models.ErrPermissionDenied)
	mockRepo.AssertExpectations(t)
	mockRepo.AssertNotCalled(t, "Update")
}

func TestTicketService_Update_Owner_StatusChange_FromNonResolved_Denied(t *testing.T) {
	mockRepo, _, _, _, _, _, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	ticketID := uuid.New()
	dto := &models.TicketDTO{
		ID:       &ticketID,
		Actor:    &models.Actor{ID: actorID, Name: "test"},
		Status:   models.StatusInProgress,
		Provided: map[string]bool{"status": true},
	}

	oldTicket := &models.Ticket{
		ID:      ticketID,
		Title:   "Original Ticket",
		Status:  models.StatusOpen,
		Creator: models.UserShort{ID: uuid.New()},
		Owner:   &models.UserShort{ID: actorID},
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)

	err := svc.Update(context.Background(), dto)
	assert.ErrorIs(t, err, models.ErrPermissionDenied)
	mockRepo.AssertExpectations(t)
	mockRepo.AssertNotCalled(t, "Update")
}

func TestTicketService_Update_Owner_FieldChange_Denied(t *testing.T) {
	mockRepo, _, _, _, _, _, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	ticketID := uuid.New()
	dto := &models.TicketDTO{
		ID:       &ticketID,
		Actor:    &models.Actor{ID: actorID, Name: "test"},
		Title:    "Updated Ticket",
		Provided: map[string]bool{"title": true},
	}

	oldTicket := &models.Ticket{
		ID:      ticketID,
		Title:   "Original Ticket",
		Status:  models.StatusInProgress,
		Creator: models.UserShort{ID: uuid.New()},
		Owner:   &models.UserShort{ID: actorID},
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceTicket), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)

	err := svc.Update(context.Background(), dto)
	assert.ErrorIs(t, err, models.ErrPermissionDenied)
	mockRepo.AssertExpectations(t)
	mockRepo.AssertNotCalled(t, "Update")
}

func TestTicketService_Update_PolicyWrite_NotManager_SetClosed_Denied(t *testing.T) {
	mockRepo, _, _, _, _, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	groupID := uuid.New()
	ticketID := uuid.New()
	dto := &models.TicketDTO{
		ID:       &ticketID,
		Actor:    &models.Actor{ID: actorID, Name: "test"},
		Status:   models.StatusClosed,
		Provided: map[string]bool{"status": true},
	}

	oldTicket := &models.Ticket{
		ID:      ticketID,
		Title:   "Original Ticket",
		Status:  models.StatusInProgress,
		Creator: models.UserShort{ID: uuid.New()},
		Group:   &models.GroupShort{ID: groupID, Name: "Test Group"},
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceTicket), string(access.Write)).Return(true, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{}, nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)

	err := svc.Update(context.Background(), dto)
	assert.ErrorIs(t, err, models.ErrPermissionDenied)
	mockRepo.AssertExpectations(t)
	mockRepo.AssertNotCalled(t, "Update")
}

func TestTicketService_Update_Group_NonAdmin_Denied(t *testing.T) {
	mockRepo, _, _, _, _, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	groupID := uuid.New()
	newGroupID := uuid.New()
	ticketID := uuid.New()
	dto := &models.TicketDTO{
		ID:       &ticketID,
		Actor:    &models.Actor{ID: actorID, Name: "test"},
		GroupID:  &newGroupID,
		Provided: map[string]bool{"groupId": true},
	}

	oldTicket := &models.Ticket{
		ID:      ticketID,
		Title:   "Original Ticket",
		Creator: models.UserShort{ID: actorID},
		Group:   &models.GroupShort{ID: groupID, Name: "Test Group"},
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceTicket), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)
	markUserAsEmployee(mockGroups, actorID)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)

	err := svc.Update(context.Background(), dto)
	assert.ErrorIs(t, err, models.ErrPermissionDenied)
	mockRepo.AssertNotCalled(t, "Update")
}

func TestTicketService_Update_Group_Admin_Success(t *testing.T) {
	mockRepo, mockLogs, _, _, mockNotifications, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	realmID := uuid.New()
	groupID := uuid.New()
	newGroupID := uuid.New()
	ticketID := uuid.New()
	dto := &models.TicketDTO{
		ID:       &ticketID,
		Actor:    &models.Actor{ID: actorID, Name: "test"},
		GroupID:  &newGroupID,
		Provided: map[string]bool{"groupId": true},
	}

	oldTicket := &models.Ticket{
		ID:      ticketID,
		RealmID: &realmID,
		Title:   "Original Ticket",
		Creator: models.UserShort{ID: uuid.New()},
		Group:   &models.GroupShort{ID: groupID, Name: "Test Group"},
	}

	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceTicket), string(access.Write)).Return(true, nil)
	// «Администратором» заявки теперь выступает начальник области, а не обладатель
	// ticket:write: право переносить заявку в другую группу больше не выдаётся
	// рядовым пользователям вместе с правом работать с заявками.
	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceCategory), string(access.Write)).Return(true, nil)
	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{}, nil)
	// Новая группа обязана принадлежать реалму тикета — иначе её участники
	// получили бы доступ к заявке (см. TestTicketService_Update_Group_ForeignRealm).
	mockGroups.On("GetByID", mock.Anything, &models.GetGroupDTO{ID: newGroupID, RealmID: &realmID}).
		Return(&models.Group{ID: newGroupID}, nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)
	mockRepo.On("Update", mock.Anything, nil, dto).Return(nil)
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil)
	mockNotifications.On("TicketUpdated", mock.Anything, mock.AnythingOfType("*models.Ticket"), actorID, mock.Anything).Return(nil)

	err := svc.Update(context.Background(), dto)
	assert.NoError(t, err)
	mockRepo.AssertExpectations(t)
	mockLogs.AssertExpectations(t)
}

// Смена группы на группу чужого реалма запрещена: проверка идёт по realm тикета,
// а право смены принадлежит администратору реалма. Чужой id отвечает ErrNotFound.
func TestTicketService_Update_Group_ForeignRealm_Denied(t *testing.T) {
	mockRepo, _, _, _, _, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	realmID := uuid.New()
	groupID := uuid.New()
	foreignGroupID := uuid.New()
	ticketID := uuid.New()
	dto := &models.TicketDTO{
		ID:       &ticketID,
		Actor:    &models.Actor{ID: actorID, Name: "test"},
		GroupID:  &foreignGroupID,
		Provided: map[string]bool{"groupId": true},
	}

	oldTicket := &models.Ticket{
		ID:      ticketID,
		RealmID: &realmID,
		Title:   "Original Ticket",
		Creator: models.UserShort{ID: uuid.New()},
		Group:   &models.GroupShort{ID: groupID, Name: "Test Group"},
	}

	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceTicket), string(access.Write)).Return(true, nil)
	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceCategory), string(access.Write)).Return(true, nil)
	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{}, nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)
	mockGroups.On("GetByID", mock.Anything, &models.GetGroupDTO{ID: foreignGroupID, RealmID: &realmID}).
		Return(nil, models.ErrNotFound)

	err := svc.Update(context.Background(), dto)
	assert.ErrorIs(t, err, models.ErrNotFound)
	mockRepo.AssertNotCalled(t, "Update")
}

func TestTicketService_Update_Assignee_NonAdmin_NonManager_Denied(t *testing.T) {
	mockRepo, _, _, _, _, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	groupID := uuid.New()
	newAssigneeID := uuid.New()
	ticketID := uuid.New()
	dto := &models.TicketDTO{
		ID:         &ticketID,
		Actor:      &models.Actor{ID: actorID, Name: "test"},
		AssigneeID: &newAssigneeID,
		Provided:   map[string]bool{"assigneeId": true},
	}

	oldTicket := &models.Ticket{
		ID:       ticketID,
		Title:    "Original Ticket",
		Creator:  models.UserShort{ID: actorID},
		Group:    &models.GroupShort{ID: groupID, Name: "Test Group"},
		Assignee: &models.UserShort{ID: uuid.New()},
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceTicket), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{}, nil)
	mockGroups.On("GetMemberGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{groupID}, nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)

	err := svc.Update(context.Background(), dto)
	assert.ErrorIs(t, err, models.ErrPermissionDenied)
	mockRepo.AssertNotCalled(t, "Update")
}

func TestTicketService_Update_Assignee_GroupManager_Success(t *testing.T) {
	mockRepo, mockLogs, _, _, mockNotifications, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	groupID := uuid.New()
	newAssigneeID := uuid.New()
	ticketID := uuid.New()
	dto := &models.TicketDTO{
		ID:         &ticketID,
		Actor:      &models.Actor{ID: actorID, Name: "test"},
		AssigneeID: &newAssigneeID,
		Provided:   map[string]bool{"assigneeId": true},
	}

	oldTicket := &models.Ticket{
		ID:       ticketID,
		Title:    "Original Ticket",
		Creator:  models.UserShort{ID: uuid.New()},
		Group:    &models.GroupShort{ID: groupID, Name: "Test Group"},
		Assignee: &models.UserShort{ID: uuid.New()},
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceTicket), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{groupID}, nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)
	mockRepo.On("Update", mock.Anything, nil, dto).Return(nil)
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil)
	mockNotifications.On("TicketUpdated", mock.Anything, mock.AnythingOfType("*models.Ticket"), actorID, mock.Anything).Return(nil)
	svc.users.(*mocks.MockUserService).On("GetByID", mock.Anything, newAssigneeID).Return(&models.UserData{ID: newAssigneeID, IsActive: true}, nil)

	err := svc.Update(context.Background(), dto)
	assert.NoError(t, err)
	mockRepo.AssertExpectations(t)
	mockLogs.AssertExpectations(t)
}

func TestTicketService_AutoCloseResolved_Disabled(t *testing.T) {
	mockRepo, _, _, _, _, _, _, svc := ticketServiceFixtures()

	n, err := svc.AutoCloseResolved(context.Background(), 0)
	assert.NoError(t, err)
	assert.Equal(t, int64(0), n)
	mockRepo.AssertNotCalled(t, "CloseResolved")
}

func TestTicketService_AutoCloseResolved_Success(t *testing.T) {
	mockRepo, _, _, _, mockNotifications, _, _, svc, favorites := ticketServiceFixturesWithFavorites()

	closedIDs := []uuid.UUID{uuid.New(), uuid.New(), uuid.New()}
	mockRepo.On("CloseResolved", mock.Anything, nil, mock.Anything).Return(closedIDs, nil)

	n, err := svc.AutoCloseResolved(context.Background(), 24*time.Hour)
	assert.NoError(t, err)
	assert.Equal(t, int64(3), n)
	// Temporary-пины закрываемых заявок снимаются в той же транзакции.
	assert.ElementsMatch(t, closedIDs, favorites.ticketIDs())
	// Автозакрытие — технический cron: статус меняется молча, уведомлений нет.
	mockRepo.AssertNotCalled(t, "GetByID", mock.Anything, mock.Anything)
	mockNotifications.AssertNotCalled(t, "TicketUpdated", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	mockRepo.AssertExpectations(t)
}

func TestTicketService_AutoCloseResolved_NoTickets(t *testing.T) {
	mockRepo, _, _, _, _, _, _, svc, favorites := ticketServiceFixturesWithFavorites()

	mockRepo.On("CloseResolved", mock.Anything, nil, mock.Anything).Return([]uuid.UUID{}, nil)

	n, err := svc.AutoCloseResolved(context.Background(), 24*time.Hour)
	assert.NoError(t, err)
	assert.Equal(t, int64(0), n)
	assert.Empty(t, favorites.ticketIDs())
}

func TestTicketService_AutoCloseResolved_CleanupError(t *testing.T) {
	mockRepo, _, _, _, _, _, _, svc, favorites := ticketServiceFixturesWithFavorites()

	closedIDs := []uuid.UUID{uuid.New()}
	mockRepo.On("CloseResolved", mock.Anything, nil, mock.Anything).Return(closedIDs, nil)
	favorites.err = errors.New("favorites are unavailable")

	n, err := svc.AutoCloseResolved(context.Background(), 24*time.Hour)
	assert.Error(t, err)
	assert.Equal(t, int64(0), n)
}

func TestTicketService_Delete_Success(t *testing.T) {
	mockRepo, mockLogs, mockSubtasks, mockAttachments, mockNotifications, _, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	ticketID := uuid.New()
	dto := &models.DeleteTicketDTO{
		ID:    ticketID,
		Actor: &models.Actor{ID: actorID, Name: "test"},
	}

	ticket := &models.Ticket{ID: ticketID, Title: "Test Ticket"}

	// Удаление по атрибутной модели доступно менеджеру группы; здесь им является
	// начальник области (обход через IsRealmSupervisor). Одного realm-wide
	// ticket:delete, без связи с тикетом, теперь недостаточно.
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceTicket), string(access.Delete)).Return(true, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(true, nil)
	mockRepo.On("LockTickets", mock.Anything, mock.Anything, []uuid.UUID{ticketID}).Return(nil).Once()
	mockRepo.On("HasDuplicateReferences", mock.Anything, mock.Anything, ticketID).Return(false, nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(ticket, nil)
	mockAttachments.On("DeleteByEntity", mock.Anything, nil, "ticket", ticketID).Return(nil)
	mockSubtasks.On("GetByTicketID", mock.Anything, ticketID, actorID).Return([]*models.Subtask{}, nil)
	mockRepo.On("Delete", mock.Anything, nil, dto).Return(nil)
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil)
	mockNotifications.On("TicketDeleted", mock.Anything, ticket).Return(nil)
	// Файлы вложений снимаются с диска только после коммита транзакции.
	mockAttachments.On("RemoveEntityDir", "ticket", ticketID).Return()

	err := svc.Delete(context.Background(), dto)
	assert.NoError(t, err)
	mockAttachments.AssertExpectations(t)
}

// TestTicketService_Delete_RemovesAttachmentDirsAfterCommit — директории вложений
// тикета и его подзадач очищаются после коммита, а не внутри транзакции: файловая
// система в транзакцию не входит, и удаление до коммита при откате потеряло бы файлы
// безвозвратно.
func TestTicketService_Delete_RemovesAttachmentDirsAfterCommit(t *testing.T) {
	mockRepo, mockLogs, mockSubtasks, mockAttachments, mockNotifications, _, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	ticketID := uuid.New()
	subID := uuid.New()
	dto := &models.DeleteTicketDTO{ID: ticketID, Actor: &models.Actor{ID: actorID, Name: "test"}}

	ticket := &models.Ticket{ID: ticketID, Title: "Test Ticket"}
	sub := &models.Subtask{ID: subID}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceTicket), string(access.Delete)).Return(true, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(true, nil)
	mockRepo.On("LockTickets", mock.Anything, mock.Anything, []uuid.UUID{ticketID}).Return(nil).Once()
	mockRepo.On("HasDuplicateReferences", mock.Anything, mock.Anything, ticketID).Return(false, nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(ticket, nil)
	mockAttachments.On("DeleteByEntity", mock.Anything, nil, "ticket", ticketID).Return(nil)
	mockAttachments.On("DeleteByEntity", mock.Anything, nil, "subtask", subID).Return(nil)
	mockSubtasks.On("GetByTicketID", mock.Anything, ticketID, actorID).Return([]*models.Subtask{sub}, nil)
	mockRepo.On("Delete", mock.Anything, nil, dto).Return(nil)
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil)
	mockNotifications.On("TicketDeleted", mock.Anything, ticket).Return(nil)
	mockAttachments.On("RemoveEntityDir", "ticket", ticketID).Return()
	mockAttachments.On("RemoveEntityDir", "subtask", subID).Return()

	err := svc.Delete(context.Background(), dto)
	assert.NoError(t, err)
	mockAttachments.AssertExpectations(t)
}

// TestTicketService_Delete_RollbackKeepsFiles — регрессия на потерю файлов: если
// транзакция откатилась (здесь — ошибка удаления строки тикета уже после очистки
// записей вложений), директории с диска сниматься не должны. Раньше DeleteByEntity
// удалял их внутри транзакции, и файлы пропадали безвозвратно при живых записях БД.
func TestTicketService_Delete_RollbackKeepsFiles(t *testing.T) {
	mockRepo, mockLogs, mockSubtasks, mockAttachments, _, _, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	ticketID := uuid.New()
	dto := &models.DeleteTicketDTO{ID: ticketID, Actor: &models.Actor{ID: actorID, Name: "test"}}

	ticket := &models.Ticket{ID: ticketID, Title: "Test Ticket"}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceTicket), string(access.Delete)).Return(true, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(true, nil)
	mockRepo.On("LockTickets", mock.Anything, mock.Anything, []uuid.UUID{ticketID}).Return(nil).Once()
	mockRepo.On("HasDuplicateReferences", mock.Anything, mock.Anything, ticketID).Return(false, nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(ticket, nil)
	mockAttachments.On("DeleteByEntity", mock.Anything, nil, "ticket", ticketID).Return(nil)
	mockSubtasks.On("GetByTicketID", mock.Anything, ticketID, actorID).Return([]*models.Subtask{}, nil)
	// Откат: удаление строки тикета падает после очистки записей вложений.
	mockRepo.On("Delete", mock.Anything, nil, dto).Return(assert.AnError)
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil)

	err := svc.Delete(context.Background(), dto)
	assert.Error(t, err)

	// Файлы обязаны остаться на месте.
	mockAttachments.AssertNotCalled(t, "RemoveEntityDir", mock.Anything, mock.Anything)
}

// TestTicketService_CheckAccess_PolicyGranted: realm-wide ticket:read сам по себе
// больше не открывает заявку — решение принимает атрибутная модель. Обход есть
// только у начальника области (supervisor), поэтому доступ получает именно он.
func TestTicketService_CheckAccess_PolicyGranted(t *testing.T) {
	mockRepo, _, _, _, _, mockGroups, mockPolicies, _ := ticketServiceFixtures()
	accessSvc := NewTicketAccessService(mockRepo, mockGroups, mockPolicies)

	actorID := uuid.New()
	ticketID := uuid.New()
	groupID := uuid.New()

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceTicket), string(access.Read)).Return(true, nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(&models.Ticket{
		ID:    ticketID,
		Group: &models.GroupShort{ID: groupID, Name: "Test Group"},
	}, nil)
	// Ни в группе, ни её менеджером акт не связан, но у него права начальника области.
	mockGroups.On("IsMember", mock.Anything, groupID, actorID).Return(false, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{}, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(true, nil)

	err := accessSvc.CheckAccess(context.Background(), &models.AccessCheckDTO{TicketID: ticketID, UserID: actorID, Action: string(access.Read)})
	assert.NoError(t, err)
}

// TestTicketService_CheckAccess_PolicyGrantedWithoutAttributes_Denied фиксирует
// исходную проблему: заявитель с realm-wide ticket:read не должен видеть чужую
// заявку, в которой он не создатель, не исполнитель, не участник и не менеджер.
func TestTicketService_CheckAccess_PolicyGrantedWithoutAttributes_Denied(t *testing.T) {
	mockRepo, _, _, _, _, mockGroups, mockPolicies, _ := ticketServiceFixtures()
	accessSvc := NewTicketAccessService(mockRepo, mockGroups, mockPolicies)

	actorID := uuid.New()
	ticketID := uuid.New()
	groupID := uuid.New()

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceTicket), string(access.Read)).Return(true, nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(&models.Ticket{
		ID:      ticketID,
		Creator: models.UserShort{ID: uuid.New()},
		Group:   &models.GroupShort{ID: groupID, Name: "Test Group"},
	}, nil)
	mockGroups.On("IsMember", mock.Anything, groupID, actorID).Return(false, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{}, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)

	err := accessSvc.CheckAccess(context.Background(), &models.AccessCheckDTO{TicketID: ticketID, UserID: actorID, Action: string(access.Read)})
	assert.ErrorIs(t, err, models.ErrPermissionDenied)
}

func TestTicketService_CheckAccess_GroupMember(t *testing.T) {
	mockRepo, _, _, _, _, mockGroups, mockPolicies, _ := ticketServiceFixtures()
	accessSvc := NewTicketAccessService(mockRepo, mockGroups, mockPolicies)

	actorID := uuid.New()
	ticketID := uuid.New()
	groupID := uuid.New()

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceTicket), string(access.Read)).Return(false, nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(&models.Ticket{
		ID:    ticketID,
		Group: &models.GroupShort{ID: groupID, Name: "Test Group"},
	}, nil)
	mockGroups.On("IsMember", mock.Anything, groupID, actorID).Return(true, nil)

	err := accessSvc.CheckAccess(context.Background(), &models.AccessCheckDTO{TicketID: ticketID, UserID: actorID, Action: string(access.Read)})
	assert.NoError(t, err)
}

func TestTicketService_CheckAccess_Denied(t *testing.T) {
	mockRepo, _, _, _, _, mockGroups, mockPolicies, _ := ticketServiceFixtures()
	accessSvc := NewTicketAccessService(mockRepo, mockGroups, mockPolicies)

	actorID := uuid.New()
	ticketID := uuid.New()
	groupID := uuid.New()

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(&models.Ticket{
		ID:    ticketID,
		Group: &models.GroupShort{ID: groupID, Name: "Test Group"},
	}, nil)
	mockGroups.On("IsMember", mock.Anything, groupID, actorID).Return(false, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{}, nil)

	err := accessSvc.CheckAccess(context.Background(), &models.AccessCheckDTO{TicketID: ticketID, UserID: actorID, Action: string(access.Read)})
	assert.Error(t, err)
	assert.ErrorIs(t, err, models.ErrPermissionDenied)
}

// TestTicketService_CheckAccess_AttributeMatrix закрепляет атрибутную модель
// целиком: кто что видит и что правит при наличии/отсутствии группы тикета и при
// наличии/отсутствии realm-wide прав. Ключевая проверка — заявитель с общим
// ticket:read/write не выходит за пределы собственных заявок, тогда как
// участник группы сохраняет доступ даже без coarse-прав, а начальник области
// (category:write) видит всё — в том числе без realm-wide ticket:read/write:
// coarse-права на тикет в модели доступа не участвуют.
func TestTicketService_CheckAccess_AttributeMatrix(t *testing.T) {
	type attrs struct {
		creator, assignee, owner, member, manager, supervisor, coarse bool
		noGroup                                                       bool
		groupless                                                     bool
	}
	// coarse в атрибутах не участвует — CheckAccessOnTicket больше не смотрит в
	// Casbin за ticket:read/write. Поле осталось, чтобы кейсы прямо называли
	// ситуацию «realm-wide права есть» и тем самым закрепляли, что они ничего
	// не меняют.
	cases := []struct {
		name   string
		action string
		attrs  attrs
		allow  bool
	}{
		// Тикет с группой.
		{"grouped/creator/read", string(access.Read), attrs{creator: true}, true},
		{"grouped/creator/write", string(access.Write), attrs{creator: true}, true},
		{"grouped/creator/delete", string(access.Delete), attrs{creator: true}, false},
		{"grouped/assignee/read", string(access.Read), attrs{assignee: true}, true},
		{"grouped/assignee/write", string(access.Write), attrs{assignee: true}, false},
		// Заказчик (owner) видит заявку, но не правит и не удаляет её: доступ по
		// владению даёт только чтение.
		{"grouped/owner/read", string(access.Read), attrs{owner: true}, true},
		{"grouped/owner/write", string(access.Write), attrs{owner: true}, false},
		{"grouped/owner/delete", string(access.Delete), attrs{owner: true}, false},
		{"grouped/member/read", string(access.Read), attrs{member: true}, true},
		{"grouped/member/write", string(access.Write), attrs{member: true}, false},
		{"grouped/manager/read", string(access.Read), attrs{manager: true}, true},
		{"grouped/manager/write", string(access.Write), attrs{manager: true}, true},
		{"grouped/manager/delete", string(access.Delete), attrs{manager: true}, true},
		{"grouped/stranger/read", string(access.Read), attrs{}, false},
		{"grouped/stranger/write", string(access.Write), attrs{}, false},
		{"grouped/stranger/delete", string(access.Delete), attrs{}, false},
		// Заявитель с realm-wide правами не выходит за пределы своей заявки.
		{"grouped/requester_coarse/own_read", string(access.Read), attrs{creator: true, coarse: true}, true},
		{"grouped/requester_coarse/own_write", string(access.Write), attrs{creator: true, coarse: true}, true},
		{"grouped/requester_coarse/foreign_read", string(access.Read), attrs{coarse: true}, false},
		{"grouped/requester_coarse/foreign_write", string(access.Write), attrs{coarse: true}, false},
		{"grouped/requester_coarse/foreign_delete", string(access.Delete), attrs{coarse: true}, false},
		// Начальник области видит всё независимо от coarse-прав.
		{"grouped/supervisor/foreign_read", string(access.Read), attrs{supervisor: true, coarse: true}, true},
		{"grouped/supervisor/foreign_write", string(access.Write), attrs{supervisor: true, coarse: true}, true},
		{"grouped/supervisor/foreign_delete", string(access.Delete), attrs{supervisor: true, coarse: true}, true},
		{"grouped/supervisor_no_coarse/foreign_read", string(access.Read), attrs{supervisor: true}, true},
		{"grouped/supervisor_no_coarse/foreign_write", string(access.Write), attrs{supervisor: true}, true},
		{"grouped/supervisor_no_coarse/foreign_delete", string(access.Delete), attrs{supervisor: true}, true},
		// Участник/менеджер без realm-wide прав не теряют доступ.
		{"grouped/member_no_coarse/read", string(access.Read), attrs{member: true}, true},
		{"grouped/manager_no_coarse/write", string(access.Write), attrs{manager: true}, true},
		// Тикет без группы: решение только по автору и исполнителю.
		{"ungrouped/creator/read", string(access.Read), attrs{creator: true, noGroup: true}, true},
		{"ungrouped/creator/write", string(access.Write), attrs{creator: true, noGroup: true}, true},
		{"ungrouped/creator/delete", string(access.Delete), attrs{creator: true, noGroup: true}, false},
		{"ungrouped/assignee/read", string(access.Read), attrs{assignee: true, noGroup: true}, true},
		{"ungrouped/assignee/write", string(access.Write), attrs{assignee: true, noGroup: true}, true},
		{"ungrouped/owner/read", string(access.Read), attrs{owner: true, noGroup: true}, true},
		{"ungrouped/owner/write", string(access.Write), attrs{owner: true, noGroup: true}, false},
		{"ungrouped/owner/delete", string(access.Delete), attrs{owner: true, noGroup: true}, false},
		{"ungrouped/stranger/read", string(access.Read), attrs{noGroup: true}, false},
		{"ungrouped/stranger/write", string(access.Write), attrs{noGroup: true}, false},
		{"ungrouped/member_no_group/read", string(access.Read), attrs{member: true, manager: true, noGroup: true}, false},
		{"ungrouped/supervisor/foreign_read", string(access.Read), attrs{supervisor: true, coarse: true, noGroup: true}, true},
		{"ungrouped/supervisor_no_coarse/foreign_read", string(access.Read), attrs{supervisor: true, noGroup: true}, true},
		{"ungrouped/supervisor_no_coarse/foreign_write", string(access.Write), attrs{supervisor: true, noGroup: true}, true},
		// Автор без групп — «заказчик», а не рабочий: write-доступа у него нет,
		// хотя чтение своей заявки сохраняется. Модель едина и для тикета с
		// группой, и без неё.
		{"grouped/groupless_creator/read", string(access.Read), attrs{creator: true, groupless: true}, true},
		{"grouped/groupless_creator/write", string(access.Write), attrs{creator: true, groupless: true}, false},
		{"ungrouped/groupless_creator/read", string(access.Read), attrs{creator: true, noGroup: true, groupless: true}, true},
		{"ungrouped/groupless_creator/write", string(access.Write), attrs{creator: true, noGroup: true, groupless: true}, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mockRepo, _, _, _, _, mockGroups, mockPolicies, _ := ticketServiceFixtures()
			accessSvc := NewTicketAccessService(mockRepo, mockGroups, mockPolicies)

			actorID, ticketID, groupID := uuid.New(), uuid.New(), uuid.New()
			ticket := &models.Ticket{ID: ticketID, Title: "T", Creator: models.UserShort{ID: uuid.New()}}
			if tc.attrs.assignee {
				ticket.Assignee = &models.UserShort{ID: actorID}
			}
			if tc.attrs.creator {
				ticket.Creator.ID = actorID
			}
			if tc.attrs.owner {
				ticket.Owner = &models.UserShort{ID: actorID}
			}
			if !tc.attrs.noGroup {
				ticket.Group = &models.GroupShort{ID: groupID, Name: "G"}
			}

			mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(ticket, nil)
			if !tc.attrs.noGroup {
				mockGroups.On("IsMember", mock.Anything, groupID, actorID).
					Return(tc.attrs.member && !tc.attrs.creator && !tc.attrs.assignee && !tc.attrs.manager, nil)
			}
			managed := []uuid.UUID{}
			if tc.attrs.manager && !tc.attrs.noGroup {
				managed = append(managed, groupID)
			}
			mockGroups.On("GetManagedGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return(managed, nil)
			// Пользователь считается «рабочим» (не заказчиком), если у него есть
			// хотя бы одна членская группа. Кейс groupless описывает заказчика.
			memberGroups := []uuid.UUID{}
			if !tc.attrs.groupless {
				memberGroups = append(memberGroups, groupID)
			}
			mockGroups.On("GetMemberGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return(memberGroups, nil)
			mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(tc.attrs.supervisor, nil)
			mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)

			err := accessSvc.CheckAccess(context.Background(), &models.AccessCheckDTO{
				TicketID: ticketID, UserID: actorID, Action: tc.action,
			})
			if tc.allow {
				assert.NoError(t, err, "доступ должен быть разрешён")
			} else {
				assert.ErrorIs(t, err, models.ErrPermissionDenied, "доступ должен быть запрещён")
			}
		})
	}
}

func TestTicketService_Take_NoAssignee_Success(t *testing.T) {
	mockRepo, mockLogs, _, _, mockNotifications, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	ticketID := uuid.New()
	dto := &models.TakeTicketDTO{ID: ticketID, Actor: &models.Actor{ID: actorID, Name: "test"}}

	oldTicket := &models.Ticket{
		ID:      ticketID,
		Title:   "Ticket",
		Status:  models.StatusOpen,
		Creator: models.UserShort{ID: actorID},
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceTicket), string(access.Read)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)
	markUserAsEmployee(mockGroups, actorID)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)
	mockRepo.On("Update", mock.Anything, nil, mock.Anything).Return(nil).Run(func(args mock.Arguments) {
		dtoUpdate := args.Get(2).(*models.TicketDTO)
		assert.Equal(t, models.StatusInProgress, dtoUpdate.Status)
		assert.Equal(t, actorID, *dtoUpdate.AssigneeID)
		assert.True(t, dtoUpdate.HasField("status"))
		assert.True(t, dtoUpdate.HasField("assigneeId"))
	})
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil)
	mockNotifications.On("TicketUpdated", mock.Anything, mock.AnythingOfType("*models.Ticket"), actorID, mock.Anything).Return(nil)
	svc.users.(*mocks.MockUserService).On("GetByID", mock.Anything, actorID).Return(&models.UserData{ID: actorID, IsActive: true}, nil)

	err := svc.Take(context.Background(), dto)
	assert.NoError(t, err)
	mockRepo.AssertExpectations(t)
}

func TestTicketService_Take_OtherAssignee_Open_Success(t *testing.T) {
	mockRepo, mockLogs, _, _, mockNotifications, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	otherID := uuid.New()
	ticketID := uuid.New()
	dto := &models.TakeTicketDTO{ID: ticketID, Actor: &models.Actor{ID: actorID, Name: "test"}}

	oldTicket := &models.Ticket{
		ID:       ticketID,
		Title:    "Ticket",
		Status:   models.StatusOpen,
		Creator:  models.UserShort{ID: actorID},
		Assignee: &models.UserShort{ID: otherID},
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceTicket), string(access.Read)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)
	markUserAsEmployee(mockGroups, actorID)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)
	mockRepo.On("Update", mock.Anything, nil, mock.Anything).Return(nil)
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil)
	mockNotifications.On("TicketUpdated", mock.Anything, mock.AnythingOfType("*models.Ticket"), actorID, mock.Anything).Return(nil)
	svc.users.(*mocks.MockUserService).On("GetByID", mock.Anything, actorID).Return(&models.UserData{ID: actorID, IsActive: true}, nil)

	err := svc.Take(context.Background(), dto)
	assert.NoError(t, err)
}

func TestTicketService_Take_OtherAssignee_NotOpen_Denied(t *testing.T) {
	mockRepo, _, _, _, _, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	otherID := uuid.New()
	ticketID := uuid.New()
	dto := &models.TakeTicketDTO{ID: ticketID, Actor: &models.Actor{ID: actorID, Name: "test"}}

	oldTicket := &models.Ticket{
		ID:       ticketID,
		Title:    "Ticket",
		Status:   models.StatusInProgress,
		Creator:  models.UserShort{ID: actorID},
		Assignee: &models.UserShort{ID: otherID},
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)
	markUserAsEmployee(mockGroups, actorID)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)

	err := svc.Take(context.Background(), dto)
	assert.ErrorIs(t, err, models.ErrPermissionDenied)
}

// TestTicketService_Take_SupervisorOtherAssigneeNotOpen_Success — начальник
// области (в т.ч. root в реалме тикета: тот же Enforce category:write) может
// забрать ведущуюся другим заявку: он и так вправе переназначить её через
// Update (adminOnlyEdit), гейт «не украсть in_progress» — для рядовых рабочих.
func TestTicketService_Take_SupervisorOtherAssigneeNotOpen_Success(t *testing.T) {
	mockRepo, mockLogs, _, _, mockNotifications, _, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	otherID := uuid.New()
	ticketID := uuid.New()
	dto := &models.TakeTicketDTO{ID: ticketID, Actor: &models.Actor{ID: actorID, Name: "test"}}

	oldTicket := &models.Ticket{
		ID:       ticketID,
		Title:    "Ticket",
		Status:   models.StatusInProgress,
		Creator:  models.UserShort{ID: uuid.New()},
		Assignee: &models.UserShort{ID: otherID},
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(true, nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)
	mockRepo.On("Update", mock.Anything, nil, mock.Anything).Return(nil)
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil)
	mockNotifications.On("TicketUpdated", mock.Anything, mock.AnythingOfType("*models.Ticket"), actorID, mock.Anything).Return(nil)
	mockUsers := svc.users.(*mocks.MockUserService)
	mockUsers.On("GetByID", mock.Anything, actorID).Return(&models.UserData{ID: actorID, IsActive: true}, nil)
	mockUsers.On("GetByID", mock.Anything, otherID).Return(&models.UserData{ID: otherID, IsActive: true}, nil)

	err := svc.Take(context.Background(), dto)
	assert.NoError(t, err)
	mockRepo.AssertExpectations(t)
}

func TestTicketService_Take_AlreadyAssignee_Denied(t *testing.T) {
	mockRepo, _, _, _, _, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	ticketID := uuid.New()
	dto := &models.TakeTicketDTO{ID: ticketID, Actor: &models.Actor{ID: actorID, Name: "test"}}

	oldTicket := &models.Ticket{
		ID:       ticketID,
		Title:    "Ticket",
		Status:   models.StatusOpen,
		Creator:  models.UserShort{ID: actorID},
		Assignee: &models.UserShort{ID: actorID},
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)
	markUserAsEmployee(mockGroups, actorID)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)

	err := svc.Take(context.Background(), dto)
	assert.ErrorIs(t, err, models.ErrPermissionDenied)
}

func TestTicketService_Take_InactiveStatus_Frozen(t *testing.T) {
	mockRepo, _, _, _, _, _, _, svc := ticketServiceFixtures()

	actorID := uuid.New()
	ticketID := uuid.New()
	dto := &models.TakeTicketDTO{ID: ticketID, Actor: &models.Actor{ID: actorID, Name: "test"}}

	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(&models.Ticket{
		ID:     ticketID,
		Title:  "Ticket",
		Status: models.StatusResolved,
	}, nil)

	err := svc.Take(context.Background(), dto)
	assert.ErrorIs(t, err, models.ErrTicketFrozen)
}

func TestTicketService_Take_OwnerOnly_Denied(t *testing.T) {
	mockRepo, _, _, _, _, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	groupID := uuid.New()
	ticketID := uuid.New()
	dto := &models.TakeTicketDTO{ID: ticketID, Actor: &models.Actor{ID: actorID, Name: "test"}}

	oldTicket := &models.Ticket{
		ID:      ticketID,
		Title:   "Ticket",
		Status:  models.StatusOpen,
		Creator: models.UserShort{ID: uuid.New()},
		Owner:   &models.UserShort{ID: actorID},
		Group:   &models.GroupShort{ID: groupID, Name: "G"},
	}

	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)
	mockGroups.On("IsMember", mock.Anything, groupID, actorID).Return(false, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{}, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)

	err := svc.Take(context.Background(), dto)
	assert.ErrorIs(t, err, models.ErrPermissionDenied)
}

// TestTicketService_Take_Customer_Denied — автор без групп («заказчик»), он же owner,
// не берёт заявку в работу: роль заказчика — решения, а не работа.
func TestTicketService_Take_Customer_Denied(t *testing.T) {
	mockRepo, _, _, _, _, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	ticketID := uuid.New()
	dto := &models.TakeTicketDTO{ID: ticketID, Actor: &models.Actor{ID: actorID, Name: "test"}}

	oldTicket := &models.Ticket{
		ID:      ticketID,
		Title:   "Ticket",
		Status:  models.StatusOpen,
		Creator: models.UserShort{ID: actorID},
		Owner:   &models.UserShort{ID: actorID},
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{}, nil)
	mockGroups.On("GetMemberGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{}, nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)

	err := svc.Take(context.Background(), dto)
	assert.ErrorIs(t, err, models.ErrPermissionDenied)
	mockRepo.AssertNotCalled(t, "Update", mock.Anything, mock.Anything, mock.Anything)
}

func TestTicketService_Take_OwnerAndMember_Success(t *testing.T) {
	mockRepo, mockLogs, _, _, mockNotifications, mockGroups, _, svc := ticketServiceFixtures()

	actorID := uuid.New()
	groupID := uuid.New()
	ticketID := uuid.New()
	dto := &models.TakeTicketDTO{ID: ticketID, Actor: &models.Actor{ID: actorID, Name: "test"}}

	oldTicket := &models.Ticket{
		ID:      ticketID,
		Title:   "Ticket",
		Status:  models.StatusOpen,
		Creator: models.UserShort{ID: uuid.New()},
		Owner:   &models.UserShort{ID: actorID},
		Group:   &models.GroupShort{ID: groupID, Name: "G"},
	}

	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)
	// Заказчик, который ещё и участник группы тикета, — рабочий: «взять в работу» можно.
	mockGroups.On("IsMember", mock.Anything, groupID, actorID).Return(true, nil)
	mockRepo.On("Update", mock.Anything, nil, mock.Anything).Return(nil)
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil)
	mockNotifications.On("TicketUpdated", mock.Anything, mock.AnythingOfType("*models.Ticket"), actorID, mock.Anything).Return(nil)
	svc.users.(*mocks.MockUserService).On("GetByID", mock.Anything, actorID).Return(&models.UserData{ID: actorID, IsActive: true}, nil)

	err := svc.Take(context.Background(), dto)
	assert.NoError(t, err)
}

func TestTicketService_Transfer_Success(t *testing.T) {
	mockRepo, mockLogs, _, _, mockNotifications, mockGroups, _, svc := ticketServiceFixtures()

	actorID := uuid.New()
	newAssigneeID := uuid.New()
	groupID := uuid.New()
	ticketID := uuid.New()
	dto := &models.TransferTicketDTO{
		ID:         &ticketID,
		Actor:      &models.Actor{ID: actorID, Name: "test"},
		AssigneeID: &newAssigneeID,
	}

	oldTicket := &models.Ticket{
		ID:       ticketID,
		Title:    "Ticket",
		Status:   models.StatusInProgress,
		Creator:  models.UserShort{ID: uuid.New()},
		Group:    &models.GroupShort{ID: groupID, Name: "Group"},
		Assignee: &models.UserShort{ID: actorID},
	}

	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)
	mockGroups.On("IsMember", mock.Anything, groupID, newAssigneeID).Return(true, nil)
	mockRepo.On("Update", mock.Anything, nil, mock.Anything).Return(nil).Run(func(args mock.Arguments) {
		dtoUpdate := args.Get(2).(*models.TicketDTO)
		assert.Equal(t, &newAssigneeID, dtoUpdate.AssigneeID)
		assert.True(t, dtoUpdate.HasField("assigneeId"))
	})
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil)
	mockNotifications.On("TicketUpdated", mock.Anything, mock.AnythingOfType("*models.Ticket"), actorID, mock.Anything).Return(nil)
	svc.users.(*mocks.MockUserService).On("GetByID", mock.Anything, newAssigneeID).Return(&models.UserData{ID: newAssigneeID, IsActive: true}, nil)

	err := svc.Transfer(context.Background(), dto)
	assert.NoError(t, err)
}

func TestTicketService_Transfer_NotAssignee_Denied(t *testing.T) {
	mockRepo, _, _, _, _, _, _, svc := ticketServiceFixtures()

	actorID := uuid.New()
	otherID := uuid.New()
	newAssigneeID := uuid.New()
	groupID := uuid.New()
	ticketID := uuid.New()
	dto := &models.TransferTicketDTO{
		ID:         &ticketID,
		Actor:      &models.Actor{ID: actorID, Name: "test"},
		AssigneeID: &newAssigneeID,
	}

	oldTicket := &models.Ticket{
		ID:       ticketID,
		Title:    "Ticket",
		Status:   models.StatusInProgress,
		Creator:  models.UserShort{ID: uuid.New()},
		Group:    &models.GroupShort{ID: groupID, Name: "Group"},
		Assignee: &models.UserShort{ID: otherID},
	}

	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)

	err := svc.Transfer(context.Background(), dto)
	assert.ErrorIs(t, err, models.ErrPermissionDenied)
}

func TestTicketService_Transfer_NotGroupMember_Denied(t *testing.T) {
	mockRepo, _, _, _, _, mockGroups, _, svc := ticketServiceFixtures()

	actorID := uuid.New()
	newAssigneeID := uuid.New()
	groupID := uuid.New()
	ticketID := uuid.New()
	dto := &models.TransferTicketDTO{
		ID:         &ticketID,
		Actor:      &models.Actor{ID: actorID, Name: "test"},
		AssigneeID: &newAssigneeID,
	}

	oldTicket := &models.Ticket{
		ID:       ticketID,
		Title:    "Ticket",
		Status:   models.StatusInProgress,
		Creator:  models.UserShort{ID: uuid.New()},
		Group:    &models.GroupShort{ID: groupID, Name: "Group"},
		Assignee: &models.UserShort{ID: actorID},
	}

	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)
	mockGroups.On("IsMember", mock.Anything, groupID, newAssigneeID).Return(false, nil)

	err := svc.Transfer(context.Background(), dto)
	assert.ErrorIs(t, err, models.ErrPermissionDenied)
}

func TestTicketService_Transfer_Inactive_Frozen(t *testing.T) {
	mockRepo, _, _, _, _, _, _, svc := ticketServiceFixtures()

	actorID := uuid.New()
	newAssigneeID := uuid.New()
	ticketID := uuid.New()
	dto := &models.TransferTicketDTO{
		ID:         &ticketID,
		Actor:      &models.Actor{ID: actorID, Name: "test"},
		AssigneeID: &newAssigneeID,
	}

	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(&models.Ticket{
		ID:     ticketID,
		Title:  "Ticket",
		Status: models.StatusResolved,
	}, nil)

	err := svc.Transfer(context.Background(), dto)
	assert.ErrorIs(t, err, models.ErrTicketFrozen)
}

func TestTicketService_Update_Owner_EditInOpen_Success(t *testing.T) {
	mockRepo, mockLogs, _, _, mockNotifications, _, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	ticketID := uuid.New()
	dto := &models.TicketDTO{
		ID:       &ticketID,
		Actor:    &models.Actor{ID: actorID, Name: "test"},
		Title:    "Updated",
		Provided: map[string]bool{"title": true},
	}

	oldTicket := &models.Ticket{
		ID:     ticketID,
		Title:  "Original",
		Status: models.StatusOpen,
		Owner:  &models.UserShort{ID: actorID},
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)
	// Начальником области владелец заявки не является: тонкие права проверяются
	// всегда, даже когда правка идёт по пути ownerOnly.
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)
	mockRepo.On("Update", mock.Anything, nil, dto).Return(nil)
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil)
	mockNotifications.On("TicketUpdated", mock.Anything, mock.AnythingOfType("*models.Ticket"), actorID, mock.Anything).Return(nil)

	err := svc.Update(context.Background(), dto)
	assert.NoError(t, err)
}

func TestTicketService_Update_Owner_EditNotOpen_Denied(t *testing.T) {
	mockRepo, _, _, _, _, _, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	ticketID := uuid.New()
	dto := &models.TicketDTO{
		ID:       &ticketID,
		Actor:    &models.Actor{ID: actorID, Name: "test"},
		Title:    "Updated",
		Provided: map[string]bool{"title": true},
	}

	oldTicket := &models.Ticket{
		ID:      ticketID,
		Title:   "Original",
		Status:  models.StatusInProgress,
		Owner:   &models.UserShort{ID: actorID},
		Creator: models.UserShort{ID: uuid.New()},
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceTicket), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)

	err := svc.Update(context.Background(), dto)
	assert.ErrorIs(t, err, models.ErrPermissionDenied)
}

func TestTicketService_Update_Assignee_EditFields_Denied(t *testing.T) {
	mockRepo, _, _, _, _, _, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	ticketID := uuid.New()
	dto := &models.TicketDTO{
		ID:       &ticketID,
		Actor:    &models.Actor{ID: actorID, Name: "test"},
		Title:    "Updated",
		Provided: map[string]bool{"title": true},
	}

	oldTicket := &models.Ticket{
		ID:       ticketID,
		Title:    "Original",
		Status:   models.StatusInProgress,
		Creator:  models.UserShort{ID: uuid.New()},
		Assignee: &models.UserShort{ID: actorID},
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceTicket), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)

	err := svc.Update(context.Background(), dto)
	assert.ErrorIs(t, err, models.ErrPermissionDenied)
}

func TestTicketService_GetAccessFlags_CanEditFields(t *testing.T) {
	_, _, mockSubtasks, _, _, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	creatorID := uuid.New()
	groupID := uuid.New()

	mockPolicies.On("Enforce", creatorID.String(), mock.Anything, string(access.ResourceTicket), string(access.Write)).Return(true, nil)
	mockPolicies.On("Enforce", creatorID.String(), mock.Anything, string(access.ResourceTicket), string(access.Delete)).Return(false, nil)
	mockPolicies.On("Enforce", creatorID.String(), mock.Anything, string(access.ResourceTicket), string(access.Read)).Return(true, nil)
	mockPolicies.On("Enforce", creatorID.String(), mock.Anything, string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", creatorID.String(), mock.Anything, string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, creatorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{groupID}, nil)
	mockSubtasks.On("GetUnresolvedCount", mock.Anything, mock.Anything).Return(0, nil)

	ticket := &models.Ticket{
		ID:      uuid.New(),
		Title:   "Ticket",
		Status:  models.StatusOpen,
		Creator: models.UserShort{ID: creatorID},
		Group:   &models.GroupShort{ID: groupID, Name: "Group"},
	}

	flags, err := svc.GetAccessFlags(context.Background(), ticket, creatorID)
	assert.NoError(t, err)
	assert.True(t, flags.CanEditFields)
}

func TestTicketService_GetAccessFlags_IsAdmin(t *testing.T) {
	_, _, mockSubtasks, _, _, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	adminID := uuid.New()
	groupID := uuid.New()

	mockPolicies.On("Enforce", adminID.String(), mock.Anything, string(access.ResourceTicket), string(access.Write)).Return(true, nil)
	mockPolicies.On("Enforce", adminID.String(), mock.Anything, string(access.ResourceTicket), string(access.Delete)).Return(false, nil)
	// IsAdmin = начальник области, а не обладатель ticket:write.
	mockPolicies.On("Enforce", adminID.String(), mock.Anything, string(access.ResourceCategory), string(access.Write)).Return(true, nil)
	mockGroups.On("IsMember", mock.Anything, groupID, adminID).Return(false, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, adminID, (*uuid.UUID)(nil)).Return([]uuid.UUID{}, nil)
	mockSubtasks.On("GetUnresolvedCount", mock.Anything, mock.Anything).Return(0, nil)

	ticket := &models.Ticket{
		ID:      uuid.New(),
		Title:   "Ticket",
		Status:  models.StatusOpen,
		Creator: models.UserShort{ID: uuid.New()},
		Group:   &models.GroupShort{ID: groupID, Name: "Group"},
	}

	flags, err := svc.GetAccessFlags(context.Background(), ticket, adminID)
	assert.NoError(t, err)
	assert.True(t, flags.IsAdmin)
	assert.False(t, flags.IsManager)
}

func TestTicketService_GetAccessFlags_IsManager(t *testing.T) {
	_, _, mockSubtasks, _, _, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	managerID := uuid.New()
	groupID := uuid.New()

	mockPolicies.On("Enforce", managerID.String(), mock.Anything, string(access.ResourceTicket), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", managerID.String(), mock.Anything, string(access.ResourceTicket), string(access.Delete)).Return(false, nil)
	mockPolicies.On("Enforce", managerID.String(), mock.Anything, string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", managerID.String(), mock.Anything, string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockGroups.On("IsMember", mock.Anything, groupID, managerID).Return(false, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, managerID, (*uuid.UUID)(nil)).Return([]uuid.UUID{groupID}, nil)
	mockSubtasks.On("GetUnresolvedCount", mock.Anything, mock.Anything).Return(0, nil)

	ticket := &models.Ticket{
		ID:      uuid.New(),
		Title:   "Ticket",
		Status:  models.StatusOpen,
		Creator: models.UserShort{ID: uuid.New()},
		Group:   &models.GroupShort{ID: groupID, Name: "Group"},
	}

	flags, err := svc.GetAccessFlags(context.Background(), ticket, managerID)
	assert.NoError(t, err)
	assert.False(t, flags.IsAdmin)
	assert.True(t, flags.IsManager)
}

func TestTicketService_GetAccessFlags_NoRoles(t *testing.T) {
	_, _, mockSubtasks, _, _, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	userID := uuid.New()
	groupID := uuid.New()

	mockPolicies.On("Enforce", userID.String(), mock.Anything, string(access.ResourceTicket), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", userID.String(), mock.Anything, string(access.ResourceTicket), string(access.Delete)).Return(false, nil)
	mockPolicies.On("Enforce", userID.String(), mock.Anything, string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", userID.String(), mock.Anything, string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockGroups.On("IsMember", mock.Anything, groupID, userID).Return(false, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, userID, (*uuid.UUID)(nil)).Return([]uuid.UUID{}, nil)
	mockSubtasks.On("GetUnresolvedCount", mock.Anything, mock.Anything).Return(0, nil)

	ticket := &models.Ticket{
		ID:      uuid.New(),
		Title:   "Ticket",
		Status:  models.StatusOpen,
		Creator: models.UserShort{ID: uuid.New()},
		Group:   &models.GroupShort{ID: groupID, Name: "Group"},
	}

	flags, err := svc.GetAccessFlags(context.Background(), ticket, userID)
	assert.NoError(t, err)
	assert.False(t, flags.CanRead, "без атрибутов и без supervisor read-доступа нет")
	assert.False(t, flags.CanTake, "без read-доступа «взять в работу» недоступно")
	assert.False(t, flags.IsAdmin)
	assert.False(t, flags.IsManager)
}

// TestTicketService_GetAccessFlags_Customer — автор без групп («заказчик»): не рабочий,
// но правит свои поля и остаётся владельцем (если он же owner). Проверяем весь набор
// флагов: write/work/take выключены, canEditFields — включён, статусы — только отмена
// для активной заявки.
func TestTicketService_GetAccessFlags_Customer(t *testing.T) {
	_, _, mockSubtasks, _, _, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	userID := uuid.New()
	ticketID := uuid.New()

	mockPolicies.On("Enforce", userID.String(), "", string(access.ResourceTicket), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", userID.String(), "", string(access.ResourceTicket), string(access.Delete)).Return(false, nil)
	mockPolicies.On("Enforce", userID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", userID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)
	// Заказчик: ни управляемых, ни членских групп.
	mockGroups.On("GetManagedGroups", mock.Anything, userID, (*uuid.UUID)(nil)).Return([]uuid.UUID{}, nil)
	mockGroups.On("GetMemberGroups", mock.Anything, userID, (*uuid.UUID)(nil)).Return([]uuid.UUID{}, nil)
	mockSubtasks.On("GetUnresolvedCount", mock.Anything, mock.Anything).Return(0, nil)

	ticket := &models.Ticket{
		ID:      ticketID,
		Title:   "Ticket",
		Status:  models.StatusOpen,
		Creator: models.UserShort{ID: userID},
		Owner:   &models.UserShort{ID: userID},
	}

	flags, err := svc.GetAccessFlags(context.Background(), ticket, userID)
	assert.NoError(t, err)
	assert.False(t, flags.CanWrite, "заказчик не получает write-доступ")
	assert.False(t, flags.CanWork, "заказчик не рабочий")
	assert.False(t, flags.CanTake, "заказчику нельзя «взять в работу»")
	assert.True(t, flags.CanEditFields, "автор правит свои поля")
	assert.False(t, flags.IsAdmin)
	assert.False(t, flags.IsManager)
	assert.ElementsMatch(t, []models.TicketStatus{models.StatusCancelled}, flags.AllowedStatuses)
}

// TestTicketService_GetAccessFlags_TerminalTicket — терминальная заявка
// (closed/cancelled) не предлагает никаких переходов статусов: Update её
// морозит (TK003), и флаг, предлагавший взаимообмен closed⇄cancelled,
// расходился с сервером. Supervisor здесь для read/write/delete через fallback.
func TestTicketService_GetAccessFlags_TerminalTicket(t *testing.T) {
	_, _, _, _, _, _, mockPolicies, svc := ticketServiceFixtures()

	userID := uuid.New()

	mockPolicies.On("Enforce", userID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(true, nil)

	ticket := &models.Ticket{
		ID:      uuid.New(),
		Title:   "Ticket",
		Status:  models.StatusClosed,
		Creator: models.UserShort{ID: uuid.New()},
	}

	flags, err := svc.GetAccessFlags(context.Background(), ticket, userID)
	assert.NoError(t, err)
	assert.True(t, flags.CanRead)
	assert.False(t, flags.CanTake, "терминальную заявку взять нельзя")
	assert.Empty(t, flags.AllowedStatuses, "терминальная заявка не предлагает переходов")
}

// TestTicketService_GetAccessFlags_OwnerDecisions — трио «решений владельца»
// (canCancel/canConfirm/canReopen) в AccessFlags: отмена — владельцу новой (open)
// заявки, подтверждение и возврат — владельцу решённой (resolved). Владелец — это
// заказчик, а если заказчик не задан — автор (isOwnerOnlyOrCreatorWithoutOwner).
// Отдельно фиксируем, что автор с чужим заказчиком кнопок не получает: решения
// принимает заказчик, и это намеренное правило, а не недосмотр.
func TestTicketService_GetAccessFlags_OwnerDecisions(t *testing.T) {
	ownerID := uuid.New()
	creatorID := uuid.New()
	strangerID := uuid.New()

	owner := &models.UserShort{ID: ownerID, LastName: "Owner"}
	creator := models.UserShort{ID: creatorID, LastName: "Creator"}

	cases := []struct {
		name       string
		status     models.TicketStatus
		ticket     *models.Ticket
		userID     uuid.UUID
		canCancel  bool
		canConfirm bool
		canReopen  bool
	}{
		{
			name:      "owner open can cancel only",
			status:    models.StatusOpen,
			ticket:    &models.Ticket{Creator: creator, Owner: owner},
			userID:    ownerID,
			canCancel: true,
		},
		{
			name:       "owner resolved can confirm and reopen",
			status:     models.StatusResolved,
			ticket:     &models.Ticket{Creator: creator, Owner: owner},
			userID:     ownerID,
			canConfirm: true,
			canReopen:  true,
		},
		{
			name:   "owner closed no decisions",
			status: models.StatusClosed,
			ticket: &models.Ticket{Creator: creator, Owner: owner},
			userID: ownerID,
		},
		{
			name:      "author without owner is owner of own ticket",
			status:    models.StatusOpen,
			ticket:    &models.Ticket{Creator: creator},
			userID:    creatorID,
			canCancel: true,
		},
		{
			name:   "author with another customer gets no decisions",
			status: models.StatusOpen,
			ticket: &models.Ticket{Creator: creator, Owner: owner},
			userID: creatorID,
		},
		{
			name:   "stranger gets no decisions",
			status: models.StatusOpen,
			ticket: &models.Ticket{Creator: creator, Owner: owner},
			userID: strangerID,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, mockSubtasks, _, _, mockGroups, mockPolicies, svc := ticketServiceFixtures()

			userID := tc.userID
			mockPolicies.On("Enforce", userID.String(), mock.Anything, string(access.ResourceTicket), string(access.Write)).Return(false, nil)
			mockPolicies.On("Enforce", userID.String(), mock.Anything, string(access.ResourceTicket), string(access.Delete)).Return(false, nil)
			mockPolicies.On("Enforce", userID.String(), mock.Anything, string(access.ResourceCategory), string(access.Write)).Return(false, nil)
			mockPolicies.On("Enforce", userID.String(), mock.Anything, string(access.ResourceSite), string(access.Write)).Return(false, nil)
			mockGroups.On("GetManagedGroups", mock.Anything, userID, (*uuid.UUID)(nil)).Return([]uuid.UUID{}, nil)
			mockGroups.On("GetMemberGroups", mock.Anything, userID, (*uuid.UUID)(nil)).Return([]uuid.UUID{}, nil)
			mockSubtasks.On("GetUnresolvedCount", mock.Anything, mock.Anything).Return(0, nil)

			tc.ticket.ID = uuid.New()
			tc.ticket.Status = tc.status

			flags, err := svc.GetAccessFlags(context.Background(), tc.ticket, userID)
			assert.NoError(t, err)
			assert.Equal(t, tc.canCancel, flags.CanCancel, "canCancel")
			assert.Equal(t, tc.canConfirm, flags.CanConfirm, "canConfirm")
			assert.Equal(t, tc.canReopen, flags.CanReopen, "canReopen")
		})
	}
}

// TestTicketService_GetAccessFlags_ThinRights фиксирует новые «тонкие» флаги
// (canCreateSubtask/canAttachToTicket/canManage): они должны совпадать с формулами
// TicketAccessService, по которым бэкенд реально пускает в подзадачи/вложения/управление.
func TestTicketService_GetAccessFlags_ThinRights(t *testing.T) {
	creatorID := uuid.New()
	groupID := uuid.New()

	cases := []struct {
		name              string
		status            models.TicketStatus
		ticket            func() *models.Ticket
		userID            uuid.UUID
		managed           []uuid.UUID
		member            []uuid.UUID
		canCreateSubtask  bool
		canAttachToTicket bool
		canManage         bool
		canPickModifier   bool
	}{
		{
			name:   "creator and group manager",
			status: models.StatusOpen,
			ticket: func() *models.Ticket {
				return &models.Ticket{Creator: models.UserShort{ID: creatorID}, Group: &models.GroupShort{ID: groupID}}
			},
			userID:            creatorID,
			managed:           []uuid.UUID{groupID},
			canCreateSubtask:  true,
			canAttachToTicket: true,
			canManage:         true,
		},
		{
			name:   "groupless creator is customer",
			status: models.StatusOpen,
			ticket: func() *models.Ticket {
				return &models.Ticket{Creator: models.UserShort{ID: creatorID}}
			},
			userID:            creatorID,
			canAttachToTicket: true,
		},
		{
			name:   "assignee",
			status: models.StatusOpen,
			ticket: func() *models.Ticket {
				return &models.Ticket{Creator: models.UserShort{ID: uuid.New()}, Assignee: &models.UserShort{ID: creatorID}}
			},
			userID:            creatorID,
			canCreateSubtask:  true,
			canAttachToTicket: true,
			canPickModifier:   true,
		},
		{
			name:   "notifier",
			status: models.StatusOpen,
			ticket: func() *models.Ticket {
				return &models.Ticket{Creator: models.UserShort{ID: uuid.New()}, Notifiers: []models.UserShort{{ID: creatorID}}}
			},
			userID:            creatorID,
			canAttachToTicket: true,
		},
		{
			name:   "frozen ticket",
			status: models.StatusClosed,
			ticket: func() *models.Ticket {
				return &models.Ticket{Creator: models.UserShort{ID: creatorID}, Group: &models.GroupShort{ID: groupID}}
			},
			userID:    creatorID,
			managed:   []uuid.UUID{groupID},
			canManage: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, mockSubtasks, _, _, mockGroups, mockPolicies, svc := ticketServiceFixtures()

			mockPolicies.On("Enforce", tc.userID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
			mockPolicies.On("Enforce", tc.userID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)
			mockGroups.On("GetManagedGroups", mock.Anything, tc.userID, (*uuid.UUID)(nil)).Return(tc.managed, nil)
			mockGroups.On("GetMemberGroups", mock.Anything, tc.userID, (*uuid.UUID)(nil)).Return(tc.member, nil)
			mockSubtasks.On("GetUnresolvedCount", mock.Anything, mock.Anything).Return(0, nil)

			ticket := tc.ticket()
			ticket.ID = uuid.New()
			ticket.Status = tc.status

			flags, err := svc.GetAccessFlags(context.Background(), ticket, tc.userID)
			require.NoError(t, err)
			assert.Equal(t, tc.canCreateSubtask, flags.CanCreateSubtask, "canCreateSubtask")
			assert.Equal(t, tc.canAttachToTicket, flags.CanAttachToTicket, "canAttachToTicket")
			assert.Equal(t, tc.canManage, flags.CanManage, "canManage")
			assert.Equal(t, tc.canPickModifier, flags.CanPickModifier, "canPickModifier")
		})
	}
}

func TestTicketService_GetSummary(t *testing.T) {
	mockRepo, _, _, _, _, _, _, svc := ticketServiceFixtures()

	ticketID := uuid.New()
	expected := &models.Ticket{
		ID:      ticketID,
		Title:   "Summary Ticket",
		RealmID: func() *uuid.UUID { r := uuid.New(); return &r }(),
	}
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(expected, nil)

	got, err := svc.GetSummary(context.Background(), ticketID)
	assert.NoError(t, err)
	assert.Equal(t, expected, got)
	mockRepo.AssertExpectations(t)
}

func TestTicketService_GetSummary_NotFound(t *testing.T) {
	mockRepo, _, _, _, _, _, _, svc := ticketServiceFixtures()

	ticketID := uuid.New()
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(nil, models.ErrNoRows)

	_, err := svc.GetSummary(context.Background(), ticketID)
	assert.ErrorIs(t, err, models.ErrNoRows)
	mockRepo.AssertExpectations(t)
}

// TestTicketService_Update_Supervisor_MultiField_Allowed — начальник области может
// править любые поля чужой заявки кроме заголовка/описания: приоритет, категорию,
// площадку, срок и заявителя. Ранее супервизор после провала canEditFields уходил
// в assignedOnly и получал ErrPermissionDenied на любом не-статусном поле.
func TestTicketService_Update_Supervisor_MultiField_Allowed(t *testing.T) {
	mockRepo, mockLogs, _, _, mockNotifications, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	realmID := uuid.New()
	ticketID := uuid.New()
	oldCategoryID := uuid.New()
	newCategoryID := uuid.New()
	oldSiteID := uuid.New()
	newSiteID := uuid.New()
	oldOwnerID := uuid.New()
	newOwnerID := uuid.New()
	dueDate := time.Now().Add(48 * time.Hour)

	dto := &models.TicketDTO{
		ID:         &ticketID,
		Actor:      &models.Actor{ID: actorID, Name: "test"},
		Priority:   models.PriorityHigh,
		CategoryID: newCategoryID,
		SiteID:     newSiteID,
		OwnerID:    &newOwnerID,
		DueDate:    &dueDate,
		Provided: map[string]bool{
			"priority":   true,
			"categoryId": true,
			"siteId":     true,
			"ownerId":    true,
			"dueDate":    true,
		},
	}

	oldTicket := &models.Ticket{
		ID:       ticketID,
		RealmID:  &realmID,
		Title:    "Original Ticket",
		Status:   models.StatusOpen,
		Creator:  models.UserShort{ID: uuid.New()},
		Group:    &models.GroupShort{ID: uuid.New(), Name: "Test Group"},
		Category: &models.CategoryShort{ID: oldCategoryID, Name: "Old"},
		Site:     &models.SiteShort{ID: oldSiteID, Name: "Old Site"},
		Owner:    &models.UserShort{ID: oldOwnerID},
		Priority: models.PriorityMedium,
	}

	// CheckAccess(Write): атрибуты не дают доступа (создатель чужой, менеджером группы
	// не является), решение принимает обход начальника области.
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{}, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, &realmID).Return([]uuid.UUID{}, nil)
	mockGroups.On("GetMemberGroups", mock.Anything, actorID, &realmID).Return([]uuid.UUID{}, nil)
	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceCategory), string(access.Write)).Return(true, nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)
	// Резолв имени категории для снапшота журнала (хьюманизация лога).
	svc.categories.(*mocks.MockCategoriesRepo).On("GetByID", mock.Anything, &models.GetCategoryByIdDTO{ID: newCategoryID, RealmID: realmID}).
		Return(&models.Category{ID: newCategoryID, Name: "New Category"}, nil)
	svc.sites.(*mocks.MockSitesRepo).On("GetByID", mock.Anything, &models.GetSiteByIdDTO{ID: newSiteID}).
		Return(&models.Site{ID: newSiteID, Name: "New Site"}, nil)
	mockRepo.On("Update", mock.Anything, nil, dto).Return(nil)
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil)
	mockNotifications.On("TicketUpdated", mock.Anything, mock.AnythingOfType("*models.Ticket"), actorID, mock.Anything).Return(nil)
	svc.users.(*mocks.MockUserService).On("GetByID", mock.Anything, newOwnerID).Return(&models.UserData{
		ID: newOwnerID, IsActive: true,
		Realms: []*models.UserRealm{{RealmID: realmID, IsActive: true}},
	}, nil)

	err := svc.Update(context.Background(), dto)
	assert.NoError(t, err)
	mockRepo.AssertExpectations(t)
	mockLogs.AssertExpectations(t)
}

// TestTicketService_Update_Supervisor_Title_Denied — заголовок чужой заявки начальнику
// области менять запрещено: режим adminOnlyEdit пропускает любые поля кроме
// заголовка и описания.
func TestTicketService_Update_Supervisor_Title_Denied(t *testing.T) {
	mockRepo, _, _, _, _, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	realmID := uuid.New()
	ticketID := uuid.New()
	dto := &models.TicketDTO{
		ID:       &ticketID,
		Actor:    &models.Actor{ID: actorID, Name: "test"},
		Title:    "Updated Title",
		Provided: map[string]bool{"title": true},
	}

	oldTicket := &models.Ticket{
		ID:      ticketID,
		RealmID: &realmID,
		Title:   "Original Title",
		Status:  models.StatusOpen,
		Creator: models.UserShort{ID: uuid.New()},
		Group:   &models.GroupShort{ID: uuid.New(), Name: "Test Group"},
	}

	mockGroups.On("GetManagedGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{}, nil)
	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceCategory), string(access.Write)).Return(true, nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)

	err := svc.Update(context.Background(), dto)
	assert.ErrorIs(t, err, models.ErrPermissionDenied)
	mockRepo.AssertNotCalled(t, "Update", mock.Anything, mock.Anything, mock.Anything)
}

// TestTicketService_Update_Supervisor_Description_Denied — описание чужой заявки
// начальнику области менять запрещено (см. Title_Denied).
func TestTicketService_Update_Supervisor_Description_Denied(t *testing.T) {
	mockRepo, _, _, _, _, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	actorID := uuid.New()
	realmID := uuid.New()
	ticketID := uuid.New()
	dto := &models.TicketDTO{
		ID:          &ticketID,
		Actor:       &models.Actor{ID: actorID, Name: "test"},
		Description: "Updated description",
		Provided:    map[string]bool{"description": true},
	}

	oldTicket := &models.Ticket{
		ID:          ticketID,
		RealmID:     &realmID,
		Title:       "Original Title",
		Description: "Original description",
		Status:      models.StatusOpen,
		Creator:     models.UserShort{ID: uuid.New()},
		Group:       &models.GroupShort{ID: uuid.New(), Name: "Test Group"},
	}

	mockGroups.On("GetManagedGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{}, nil)
	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceCategory), string(access.Write)).Return(true, nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)

	err := svc.Update(context.Background(), dto)
	assert.ErrorIs(t, err, models.ErrPermissionDenied)
	mockRepo.AssertNotCalled(t, "Update", mock.Anything, mock.Anything, mock.Anything)
}

// TestTicketService_Update_LogValues_Humanized — снапшот журнала («История»)
// пишет человекочитаемые значения: id исполнителя/группы/площадки/категории
// заменяются ФИО/именами. Уведомления при этом продолжают получать исходный
// []*FieldChange с id — MM-механика «Вам назначена задача» парсит NewVal как uuid
// и не должна сломаться.
func TestTicketService_Update_LogValues_Humanized(t *testing.T) {
	mockRepo, mockLogs, _, _, mockNotifications, mockGroups, mockPolicies, svc := ticketServiceFixtures()
	mockUsers := new(mocks.MockUserService)
	mockSites := new(mocks.MockSitesRepo)
	svc.users = mockUsers
	svc.sites = mockSites

	actorID := uuid.New()
	realmID := uuid.New()
	oldAssigneeID := uuid.New()
	newAssigneeID := uuid.New()
	oldGroupID := uuid.New()
	newGroupID := uuid.New()
	oldSiteID := uuid.New()
	newSiteID := uuid.New()
	oldCategoryID := uuid.New()
	newCategoryID := uuid.New()
	ticketID := uuid.New()

	dto := &models.TicketDTO{
		ID:         &ticketID,
		Actor:      &models.Actor{ID: actorID, Name: "test"},
		AssigneeID: &newAssigneeID,
		GroupID:    &newGroupID,
		SiteID:     newSiteID,
		CategoryID: newCategoryID,
		Provided: map[string]bool{
			"assigneeId": true,
			"groupId":    true,
			"siteId":     true,
			"categoryId": true,
		},
	}

	oldTicket := &models.Ticket{
		ID:       ticketID,
		RealmID:  &realmID,
		Title:    "Original Ticket",
		Status:   models.StatusOpen,
		Creator:  models.UserShort{ID: uuid.New()},
		Assignee: &models.UserShort{ID: oldAssigneeID, FirstName: "Иван", LastName: "Иванов", Username: "iivanov"},
		Group:    &models.GroupShort{ID: oldGroupID, Name: "IT"},
		Site:     &models.SiteShort{ID: oldSiteID, Name: "Site A"},
		Category: &models.CategoryShort{ID: oldCategoryID, Name: "Bug"},
	}

	// Начальник области: атрибуты доступа не дают, решение принимает обход
	// через IsRealmSupervisor (realm-wide category:write), он же — админ для
	// «тонких прав» (смена группы/исполнителя) и режима adminOnlyEdit.
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{}, nil)
	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceTicket), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceCategory), string(access.Write)).Return(true, nil)
	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)
	// Резолв новых значений для снапшота журнала. Группа смокана один раз —
	// тот же GetGroupDTO{ID, RealmID} используется и checkGroupRealm, и резолвом.
	mockGroups.On("GetByID", mock.Anything, &models.GetGroupDTO{ID: newGroupID, RealmID: &realmID}).
		Return(&models.Group{ID: newGroupID, Name: "Support"}, nil)
	svc.categories.(*mocks.MockCategoriesRepo).On("GetByID", mock.Anything, &models.GetCategoryByIdDTO{ID: newCategoryID, RealmID: realmID}).
		Return(&models.Category{ID: newCategoryID, Name: "Feature"}, nil)
	mockSites.On("GetByID", mock.Anything, &models.GetSiteByIdDTO{ID: newSiteID}).
		Return(&models.Site{ID: newSiteID, Name: "Site B"}, nil)
	mockUsers.On("GetByID", mock.Anything, newAssigneeID).
		Return(&models.UserData{ID: newAssigneeID, FirstName: "Пётр", LastName: "Петров", Username: "ppetrov"}, nil)
	mockRepo.On("Update", mock.Anything, nil, dto).Return(nil)
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil).Run(func(args mock.Arguments) {
		logs := args.Get(2).([]*models.ActivityLogDTO)
		if assert.Len(t, logs, 1) {
			var oldVals, newVals map[string]string
			if assert.NoError(t, json.Unmarshal(*logs[0].OldValues, &oldVals)) &&
				assert.NoError(t, json.Unmarshal(*logs[0].NewValues, &newVals)) {
				assert.Equal(t, "Иванов Иван (iivanov)", oldVals["assign_changed"], "старый исполнитель — ФИО")
				assert.Equal(t, "Петров Пётр (ppetrov)", newVals["assign_changed"], "новый исполнитель — ФИО")
				assert.Equal(t, "IT", oldVals["group_changed"], "старая группа — имя")
				assert.Equal(t, "Support", newVals["group_changed"], "новая группа — имя")
				assert.Equal(t, "Site A", oldVals["site_changed"], "старая площадка — имя")
				assert.Equal(t, "Site B", newVals["site_changed"], "новая площадка — имя")
				assert.Equal(t, "Bug", oldVals["category_changed"], "старая категория — имя")
				assert.Equal(t, "Feature", newVals["category_changed"], "новая категория — имя")
			}
		}
	})
	mockNotifications.On("TicketUpdated", mock.Anything, mock.AnythingOfType("*models.Ticket"), actorID, mock.Anything).Return(nil).Run(func(args mock.Arguments) {
		changes := args.Get(3).([]*models.FieldChange)
		for _, c := range changes {
			if c.Tag == models.ActionAssignChanged {
				assert.Equal(t, oldAssigneeID.String(), c.OldVal, "уведомления несут исходный id")
				assert.Equal(t, newAssigneeID.String(), c.NewVal, "уведомления несут исходный id")
			}
		}
	})

	err := svc.Update(context.Background(), dto)
	assert.NoError(t, err)
	mockRepo.AssertExpectations(t)
	mockLogs.AssertExpectations(t)
}

// TestTicketService_Update_LogValues_ResolverFallback — сбой резолва имени не
// проваливает операцию: в лог уходит исходный id, а "none" остаётся "none".
func TestTicketService_Update_LogValues_ResolverFallback(t *testing.T) {
	mockRepo, mockLogs, _, _, mockNotifications, mockGroups, mockPolicies, svc := ticketServiceFixtures()
	mockUsers := new(mocks.MockUserService)
	svc.users = mockUsers

	actorID := uuid.New()
	groupID := uuid.New()
	newAssigneeID := uuid.New()
	ticketID := uuid.New()
	dto := &models.TicketDTO{
		ID:         &ticketID,
		Actor:      &models.Actor{ID: actorID, Name: "test"},
		AssigneeID: &newAssigneeID,
		Provided:   map[string]bool{"assigneeId": true},
	}

	oldTicket := &models.Ticket{
		ID:      ticketID,
		Title:   "Original Ticket",
		Creator: models.UserShort{ID: uuid.New()},
		Group:   &models.GroupShort{ID: groupID, Name: "Test Group"},
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceTicket), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{groupID}, nil)
	mockUsers.On("GetByID", mock.Anything, newAssigneeID).Return(nil, models.ErrNotFound)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)
	mockRepo.On("Update", mock.Anything, nil, dto).Return(nil)
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil).Run(func(args mock.Arguments) {
		logs := args.Get(2).([]*models.ActivityLogDTO)
		if assert.Len(t, logs, 1) {
			var oldVals, newVals map[string]string
			if assert.NoError(t, json.Unmarshal(*logs[0].OldValues, &oldVals)) &&
				assert.NoError(t, json.Unmarshal(*logs[0].NewValues, &newVals)) {
				assert.Equal(t, "none", oldVals["assigned"], "исполнителя не было — \"none\" не трогаем")
				assert.Equal(t, newAssigneeID.String(), newVals["assigned"], "сбой резолва — в лог уходит исходный id")
			}
		}
	})
	mockNotifications.On("TicketUpdated", mock.Anything, mock.AnythingOfType("*models.Ticket"), actorID, mock.Anything).Return(nil)

	err := svc.Update(context.Background(), dto)
	assert.NoError(t, err)
	mockRepo.AssertExpectations(t)
	mockLogs.AssertExpectations(t)
}

// TestTicketService_Take_LogValue_AssigneeName — «Взять в работу»: снапшот журнала
// получает ФИО нового исполнителя вместо id (старое значение — "none").
func TestTicketService_Take_LogValue_AssigneeName(t *testing.T) {
	mockRepo, mockLogs, _, _, mockNotifications, mockGroups, mockPolicies, svc := ticketServiceFixtures()
	mockUsers := new(mocks.MockUserService)
	svc.users = mockUsers

	actorID := uuid.New()
	ticketID := uuid.New()
	dto := &models.TakeTicketDTO{ID: ticketID, Actor: &models.Actor{ID: actorID, Name: "test"}}

	oldTicket := &models.Ticket{
		ID:      ticketID,
		Title:   "Ticket",
		Status:  models.StatusOpen,
		Creator: models.UserShort{ID: actorID},
	}

	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceTicket), string(access.Read)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceSite), string(access.Write)).Return(false, nil)
	markUserAsEmployee(mockGroups, actorID)
	mockUsers.On("GetByID", mock.Anything, actorID).
		Return(&models.UserData{ID: actorID, FirstName: "Иван", LastName: "Иванов", Username: "iivanov"}, nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)
	mockRepo.On("Update", mock.Anything, nil, mock.Anything).Return(nil)
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil).Run(func(args mock.Arguments) {
		logs := args.Get(2).([]*models.ActivityLogDTO)
		if assert.Len(t, logs, 1) {
			var oldVals, newVals map[string]string
			if assert.NoError(t, json.Unmarshal(*logs[0].OldValues, &oldVals)) &&
				assert.NoError(t, json.Unmarshal(*logs[0].NewValues, &newVals)) {
				assert.Equal(t, "none", oldVals["assigned"])
				assert.Equal(t, "Иванов Иван (iivanov)", newVals["assigned"])
			}
		}
	})
	mockNotifications.On("TicketUpdated", mock.Anything, mock.AnythingOfType("*models.Ticket"), actorID, mock.Anything).Return(nil)

	err := svc.Take(context.Background(), dto)
	assert.NoError(t, err)
	mockRepo.AssertExpectations(t)
	mockLogs.AssertExpectations(t)
}

// TestTicketService_Delete_LogValue_AssigneeName — снапшот журнала удаления тикета
// пишет ФИО исполнителя вместо id.
func TestTicketService_Delete_LogValue_AssigneeName(t *testing.T) {
	mockRepo, mockLogs, mockSubtasks, mockAttachments, mockNotifications, _, mockPolicies, svc := ticketServiceFixtures()
	mockUsers := new(mocks.MockUserService)
	svc.users = mockUsers

	actorID := uuid.New()
	ticketID := uuid.New()
	assigneeID := uuid.New()
	dto := &models.DeleteTicketDTO{ID: ticketID, Actor: &models.Actor{ID: actorID, Name: "test"}}

	ticket := &models.Ticket{
		ID:       ticketID,
		Title:    "Test Ticket",
		Assignee: &models.UserShort{ID: assigneeID, FirstName: "Иван", LastName: "Иванов", Username: "iivanov"},
	}

	// Удаление по атрибутной модели — менеджер группы; здесь это начальник
	// области (обход через IsRealmSupervisor).
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceTicket), string(access.Delete)).Return(true, nil)
	mockPolicies.On("Enforce", actorID.String(), "", string(access.ResourceCategory), string(access.Write)).Return(true, nil)
	mockRepo.On("LockTickets", mock.Anything, mock.Anything, []uuid.UUID{ticketID}).Return(nil).Once()
	mockRepo.On("HasDuplicateReferences", mock.Anything, mock.Anything, ticketID).Return(false, nil)
	mockUsers.On("GetByID", mock.Anything, assigneeID).
		Return(&models.UserData{ID: assigneeID, FirstName: "Иван", LastName: "Иванов", Username: "iivanov"}, nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(ticket, nil)
	mockAttachments.On("DeleteByEntity", mock.Anything, nil, "ticket", ticketID).Return(nil)
	mockSubtasks.On("GetByTicketID", mock.Anything, ticketID, actorID).Return([]*models.Subtask{}, nil)
	mockRepo.On("Delete", mock.Anything, nil, dto).Return(nil)
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil).Run(func(args mock.Arguments) {
		logs := args.Get(2).([]*models.ActivityLogDTO)
		if assert.Len(t, logs, 1) {
			var oldVals map[string]string
			if assert.NoError(t, json.Unmarshal(*logs[0].OldValues, &oldVals)) {
				assert.Equal(t, "Иванов Иван (iivanov)", oldVals["assignee"])
			}
		}
	})
	mockNotifications.On("TicketDeleted", mock.Anything, ticket).Return(nil)
	mockAttachments.On("RemoveEntityDir", "ticket", ticketID).Return()

	err := svc.Delete(context.Background(), dto)
	assert.NoError(t, err)
	mockAttachments.AssertExpectations(t)
}

func activeRealmMembership(realmID uuid.UUID) *models.UserRealm {
	return &models.UserRealm{RealmID: realmID, IsActive: true}
}

func TestTicketService_Create_WithNotifiers_Syncs(t *testing.T) {
	mockRepo, mockLogs, _, _, mockNotifications, mockGroups, mockPolicies, svc := ticketServiceFixtures()
	mockUsers := new(mocks.MockUserService)
	mockCategories := new(mocks.MockCategoriesRepo)
	svc.users = mockUsers
	svc.categories = mockCategories

	realmID := uuid.New()
	actorID := uuid.New()
	notifierID := uuid.New()
	categoryID := uuid.New()
	groupID := uuid.New()
	siteID := uuid.New()

	assigneeID := uuid.New()
	managerID := uuid.New()
	dto := &models.TicketDTO{
		Title:       "title",
		Description: "desc",
		Status:      models.StatusOpen,
		Priority:    models.PriorityMedium,
		RealmID:     &realmID,
		SiteID:      siteID,
		CategoryID:  categoryID,
		GroupID:     &groupID,
		CreatorID:   actorID,
		AssigneeID:  &assigneeID,
		ManagerID:   &managerID,
		Actor:       &models.Actor{ID: actorID, Name: "actor"},
		NotifierIDs: []uuid.UUID{notifierID},
	}
	dto.MarkProvided("notifierIds")

	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceTicket), string(access.Write)).Return(true, nil)
	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, &realmID).Return([]uuid.UUID{}, nil)
	mockGroups.On("GetMemberGroups", mock.Anything, actorID, &realmID).Return([]uuid.UUID{uuid.New()}, nil) // not customer
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{}, nil)
	mockGroups.On("GetByID", mock.Anything, &models.GetGroupDTO{ID: groupID, RealmID: &realmID}).Return(&models.Group{ID: groupID}, nil)
	mockCategories.On("GetByID", mock.Anything, &models.GetCategoryByIdDTO{ID: categoryID, RealmID: realmID}).Return(&models.Category{ID: categoryID}, nil)
	svc.sites.(*mocks.MockSitesRepo).On("GetByID", mock.Anything, &models.GetSiteByIdDTO{ID: siteID}).Return(&models.Site{ID: siteID}, nil)
	mockUsers.On("GetByID", mock.Anything, notifierID).Return(&models.UserData{ID: notifierID, IsActive: true, Realms: []*models.UserRealm{activeRealmMembership(realmID)}}, nil)
	createdID := uuid.New()
	mockRepo.On("Create", mock.Anything, nil, mock.Anything).Return(nil).Run(func(args mock.Arguments) {
		d := args.Get(2).(*models.TicketDTO)
		d.ID = &createdID
	})
	mockRepo.On("SyncNotifiers", mock.Anything, nil, createdID, actorID, []uuid.UUID{notifierID}).Return(nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: createdID}).Return(&models.Ticket{
		ID:        createdID,
		Title:     "title",
		RealmID:   &realmID,
		Creator:   models.UserShort{ID: actorID},
		Notifiers: []models.UserShort{{ID: notifierID}},
	}, nil)
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil)
	mockNotifications.On("TicketCreated", mock.Anything, mock.AnythingOfType("*models.Ticket"), actorID).Return(nil)

	err := svc.Create(context.Background(), dto)
	require.NoError(t, err)
	mockRepo.AssertCalled(t, "SyncNotifiers", mock.Anything, nil, mock.AnythingOfType("uuid.UUID"), actorID, []uuid.UUID{notifierID})
}

func TestTicketService_Create_WithNotifiers_GrouplessCustomerDenied(t *testing.T) {
	mockRepo, _, _, _, _, mockGroups, mockPolicies, svc := ticketServiceFixtures()
	mockUsers := new(mocks.MockUserService)
	svc.users = mockUsers

	realmID := uuid.New()
	actorID := uuid.New()

	dto := &models.TicketDTO{
		Title:       "title",
		Description: "desc",
		Status:      models.StatusOpen,
		Priority:    models.PriorityMedium,
		RealmID:     &realmID,
		SiteID:      uuid.New(),
		CategoryID:  uuid.New(),
		CreatorID:   actorID,
		Actor:       &models.Actor{ID: actorID, Name: "actor"},
		NotifierIDs: []uuid.UUID{uuid.New()},
	}
	dto.MarkProvided("notifierIds")

	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceTicket), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, &realmID).Return([]uuid.UUID{}, nil)
	mockGroups.On("GetMemberGroups", mock.Anything, actorID, &realmID).Return([]uuid.UUID{}, nil)

	err := svc.Create(context.Background(), dto)
	require.ErrorIs(t, err, models.ErrPermissionDenied)
	mockRepo.AssertNotCalled(t, "Create", mock.Anything, mock.Anything, mock.Anything)
}

func TestTicketService_Update_WithNotifiers_Syncs(t *testing.T) {
	mockRepo, mockLogs, _, _, mockNotifications, mockGroups, mockPolicies, svc := ticketServiceFixtures()
	mockUsers := new(mocks.MockUserService)
	svc.users = mockUsers

	realmID := uuid.New()
	actorID := uuid.New()
	notifierID := uuid.New()
	ticketID := uuid.New()
	groupID := uuid.New()

	oldTicket := &models.Ticket{
		ID:          ticketID,
		Title:       "old",
		Description: "old",
		Status:      models.StatusOpen,
		Priority:    models.PriorityMedium,
		RealmID:     &realmID,
		Creator:     models.UserShort{ID: actorID},
		Group:       &models.GroupShort{ID: groupID},
		Site:        &models.SiteShort{ID: uuid.New()},
		Category:    &models.CategoryShort{ID: uuid.New()},
	}
	markUserAsEmployee(mockGroups, actorID)
	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, &realmID).Return([]uuid.UUID{}, nil)
	mockGroups.On("GetMemberGroups", mock.Anything, actorID, &realmID).Return([]uuid.UUID{groupID}, nil)
	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(oldTicket, nil)
	mockUsers.On("GetByID", mock.Anything, notifierID).Return(&models.UserData{ID: notifierID, IsActive: true, Realms: []*models.UserRealm{activeRealmMembership(realmID)}}, nil)
	mockRepo.On("Update", mock.Anything, nil, mock.Anything).Return(nil)
	mockRepo.On("SyncNotifiers", mock.Anything, nil, ticketID, actorID, []uuid.UUID{notifierID}).Return(nil)
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil)
	mockNotifications.On("TicketUpdated", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil)

	dto := &models.TicketDTO{
		ID:          &ticketID,
		Actor:       &models.Actor{ID: actorID, Name: "actor"},
		NotifierIDs: []uuid.UUID{notifierID},
	}
	dto.MarkProvided("notifierIds")

	err := svc.Update(context.Background(), dto)
	require.NoError(t, err)
	mockRepo.AssertCalled(t, "SyncNotifiers", mock.Anything, nil, ticketID, actorID, []uuid.UUID{notifierID})
	mockLogs.AssertExpectations(t)
	mockNotifications.AssertExpectations(t)
}

func TestTicketService_GetAccessFlags_NotifierReadOnlyCannotTake(t *testing.T) {
	_, _, _, _, _, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	realmID := uuid.New()
	userID := uuid.New()
	groupID := uuid.New()
	ticket := &models.Ticket{
		ID:        uuid.New(),
		Status:    models.StatusOpen,
		RealmID:   &realmID,
		Group:     &models.GroupShort{ID: groupID},
		Creator:   models.UserShort{ID: uuid.New()},
		Notifiers: []models.UserShort{{ID: userID}},
	}

	mockGroups.On("GetManagedGroups", mock.Anything, userID, &realmID).Return([]uuid.UUID{}, nil)
	mockGroups.On("GetMemberGroups", mock.Anything, userID, &realmID).Return([]uuid.UUID{}, nil)
	mockGroups.On("IsMember", mock.Anything, groupID, userID).Return(false, nil)
	mockPolicies.On("Enforce", userID.String(), realmID.String(), string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", userID.String(), realmID.String(), string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, userID, (*uuid.UUID)(nil)).Return([]uuid.UUID{}, nil)

	flags, err := svc.GetAccessFlags(context.Background(), ticket, userID)
	require.NoError(t, err)
	assert.True(t, flags.CanRead)
	assert.False(t, flags.CanWrite)
	assert.False(t, flags.CanWork)
	assert.False(t, flags.CanTake)
}

func TestTicketService_Take_NotifierDenied(t *testing.T) {
	mockRepo, _, _, _, _, mockGroups, mockPolicies, svc := ticketServiceFixtures()

	realmID := uuid.New()
	actorID := uuid.New()
	ticketID := uuid.New()
	ticket := &models.Ticket{
		ID:        ticketID,
		Status:    models.StatusOpen,
		RealmID:   &realmID,
		Creator:   models.UserShort{ID: uuid.New()},
		Notifiers: []models.UserShort{{ID: actorID}},
	}

	mockRepo.On("GetByID", mock.Anything, &models.GetTicketByIdDTO{ID: ticketID}).Return(ticket, nil)
	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceCategory), string(access.Write)).Return(false, nil)
	mockPolicies.On("Enforce", actorID.String(), realmID.String(), string(access.ResourceSite), string(access.Write)).Return(false, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, &realmID).Return([]uuid.UUID{}, nil)
	mockGroups.On("GetMemberGroups", mock.Anything, actorID, &realmID).Return([]uuid.UUID{}, nil)
	mockGroups.On("GetManagedGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{}, nil)
	mockGroups.On("GetMemberGroups", mock.Anything, actorID, (*uuid.UUID)(nil)).Return([]uuid.UUID{}, nil)

	err := svc.Take(context.Background(), &models.TakeTicketDTO{
		ID:    ticketID,
		Actor: &models.Actor{ID: actorID, Name: "actor"},
	})
	require.ErrorIs(t, err, models.ErrPermissionDenied)
	mockRepo.AssertNotCalled(t, "Update", mock.Anything, mock.Anything, mock.Anything)
}
