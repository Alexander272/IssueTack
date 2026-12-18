package notifications

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/services/mocks"
	json "github.com/goccy/go-json"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// notificationFixtureSubs задаёт подписчиков для тестов рассылок. По умолчанию списки пустые.
type notificationFixtureSubs struct {
	ticketSubs   []uuid.UUID // подписка на сам тикет (в т.ч. авто-подписка при создании)
	eventSubs    []uuid.UUID // явный opt-in в матрице «категория × событие»
	categorySubs []uuid.UUID // подписка на события категории
}

func notificationServiceFixtures(subs ...notificationFixtureSubs) (*mocks.MockNotificationsRepo, *mocks.MockNotifier, *NotificationService) {
	mockRepo := new(mocks.MockNotificationsRepo)
	mockSubs := new(mocks.MockTicketSubscriptionOps)
	mockUserRealms := new(mocks.MockUserRealmsService)
	mockGroups := new(mocks.MockGroupsRepo)
	mockNotifier := new(mocks.MockNotifier)

	fixtureSubs := notificationFixtureSubs{}
	if len(subs) > 0 {
		fixtureSubs = subs[0]
	}
	if fixtureSubs.ticketSubs == nil {
		fixtureSubs.ticketSubs = []uuid.UUID{}
	}
	if fixtureSubs.eventSubs == nil {
		fixtureSubs.eventSubs = []uuid.UUID{}
	}
	if fixtureSubs.categorySubs == nil {
		fixtureSubs.categorySubs = []uuid.UUID{}
	}

	mockUserRealms.On("GetRealmSupervisors", mock.Anything, mock.Anything).Return([]uuid.UUID{}, nil).Maybe()
	mockSubs.On("GetByTicket", mock.Anything, mock.Anything).Return(fixtureSubs.ticketSubs, nil).Maybe()
	mockSubs.On("GetSubscribersByEvent", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(fixtureSubs.eventSubs, nil).Maybe()
	mockGroups.On("GetByID", mock.Anything, mock.Anything).Return(&models.Group{}, nil).Maybe()
	mockRepo.On("GetCategoryEventSubscribers", mock.Anything, mock.Anything, mock.Anything).Return(fixtureSubs.categorySubs, nil).Maybe()
	mockRepo.On("GetGroupEventSubscribers", mock.Anything, mock.Anything, mock.Anything).Return([]uuid.UUID{}, nil).Maybe()
	mockRepo.On("GetOverdueTicketIDsByPriority", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return([]uuid.UUID{}, nil).Maybe()
	mockNotifier.On("Name").Return("mock").Maybe()

	svc := &NotificationService{
		repo:             mockRepo,
		subscriptions:    mockSubs,
		realmSupervisors: mockUserRealms,
		groups:           mockGroups,
		txManager:        &mocks.MockTransactionManager{},
		channels:         []Notifier{mockNotifier},
	}
	return mockRepo, mockNotifier, svc
}

func expectDeliverAndPersist(mockRepo *mocks.MockNotificationsRepo, mockNotifier *mocks.MockNotifier, userIDs ...uuid.UUID) {
	for _, userID := range userIDs {
		mockNotifier.On("Notify", mock.Anything, userID, mock.Anything, mock.Anything).Return(true, nil).Once()
		mockRepo.On("Create", mock.Anything, nil, mock.Anything).Return(nil).Once()
	}
}

func TestNotificationService_TicketCreated_Success(t *testing.T) {
	mockRepo, mockNotifier, svc := notificationServiceFixtures()

	managerID := uuid.New()
	categoryID := uuid.New()
	ticket := &models.Ticket{
		ID:      uuid.New(),
		Title:   "Test Ticket",
		Manager: &models.UserShort{ID: managerID},
		Category: &models.CategoryShort{
			ID: categoryID,
		},
	}

	mockRepo.On("GetResponsibleByCategory", mock.Anything, categoryID).Return([]uuid.UUID{}, nil)
	expectDeliverAndPersist(mockRepo, mockNotifier, managerID)

	err := svc.TicketCreated(context.Background(), ticket, uuid.New())
	assert.NoError(t, err)
	mockRepo.AssertExpectations(t)
	mockNotifier.AssertExpectations(t)
}

func TestNotificationService_TicketCreated_CreatorExcluded(t *testing.T) {
	mockRepo, mockNotifier, svc := notificationServiceFixtures()

	creatorID := uuid.New()
	categoryID := uuid.New()
	ticket := &models.Ticket{
		ID:      uuid.New(),
		Title:   "Test Ticket",
		Manager: &models.UserShort{ID: creatorID},
		Category: &models.CategoryShort{
			ID: categoryID,
		},
	}

	mockRepo.On("GetResponsibleByCategory", mock.Anything, categoryID).Return([]uuid.UUID{}, nil)

	err := svc.TicketCreated(context.Background(), ticket, creatorID)
	assert.NoError(t, err)
	mockRepo.AssertNotCalled(t, "Create", mock.Anything, mock.Anything, mock.Anything)
	mockNotifier.AssertNotCalled(t, "Notify", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
}

func TestNotificationService_TicketCreated_WithResponsible(t *testing.T) {
	mockRepo, mockNotifier, svc := notificationServiceFixtures()

	managerID := uuid.New()
	categoryID := uuid.New()
	respID := uuid.New()
	ticket := &models.Ticket{
		ID:      uuid.New(),
		Title:   "Test Ticket",
		Manager: &models.UserShort{ID: managerID},
		Category: &models.CategoryShort{
			ID: categoryID,
		},
	}

	mockRepo.On("GetResponsibleByCategory", mock.Anything, categoryID).Return([]uuid.UUID{respID}, nil)
	expectDeliverAndPersist(mockRepo, mockNotifier, managerID, respID)

	err := svc.TicketCreated(context.Background(), ticket, uuid.New())
	assert.NoError(t, err)
	mockRepo.AssertExpectations(t)
	mockNotifier.AssertExpectations(t)
}

func TestNotificationService_TicketCreated_NotifiesWithType(t *testing.T) {
	mockRepo, mockNotifier, svc := notificationServiceFixtures()

	managerID := uuid.New()
	ticket := &models.Ticket{
		ID:      uuid.New(),
		Title:   "Test Ticket",
		Manager: &models.UserShort{ID: managerID},
	}

	mockRepo.On("Create", mock.Anything, nil, mock.MatchedBy(func(dto *models.CreateNotificationDTO) bool {
		return dto.Type == string(models.NotificationTicketCreated)
	})).Return(nil).Once()
	mockNotifier.On("Notify", mock.Anything, managerID, mock.Anything, mock.Anything).Return(true, nil).Once()

	err := svc.TicketCreated(context.Background(), ticket, uuid.New())
	assert.NoError(t, err)
}

// Дедупликация: один и тот же человек (надзитель реалма == менеджер группы == ответственный
// за категорию == менеджер заявки) должен получить уведомление ровно один раз. До фикса
// GetRealmSupervisors поднимал по роли user вышестоящих ролей как «надзителей», и менеджер,
// входящий в user, уведомлялся повторно плюс без дедупликации двойной рассылки.
func TestNotificationService_TicketCreated_DedupSupervisorResponsibleManager(t *testing.T) {
	mockRepo := new(mocks.MockNotificationsRepo)
	mockSubs := new(mocks.MockTicketSubscriptionOps)
	mockUserRealms := new(mocks.MockUserRealmsService)
	mockGroups := new(mocks.MockGroupsRepo)
	mockNotifier := new(mocks.MockNotifier)

	x := uuid.New()
	assigneeID := uuid.New()
	realmID := uuid.New()
	categoryID := uuid.New()
	groupID := uuid.New()

	mockUserRealms.On("GetRealmSupervisors", mock.Anything, realmID).Return([]uuid.UUID{x}, nil).Once()
	mockRepo.On("GetResponsibleByCategory", mock.Anything, categoryID).Return([]uuid.UUID{x}, nil).Once()
	mockGroups.On("GetByID", mock.Anything, mock.Anything).Return(&models.Group{ID: groupID, ManagerID: &x}, nil).Once()
	mockRepo.On("GetSettings", mock.Anything, x).Return(&models.NotificationSettings{UserID: x, Settings: []byte(`{"enabled":true}`)}, nil).Once()
	mockSubs.On("SubscribeInternal", mock.Anything, mock.Anything, x).Return(nil).Once()
	mockRepo.On("GetCategoryEventSubscribers", mock.Anything, categoryID, mock.Anything).Return([]uuid.UUID{}, nil).Once()
	mockRepo.On("GetGroupEventSubscribers", mock.Anything, groupID, mock.Anything).Return([]uuid.UUID{}, nil).Once()
	mockRepo.On("GetGroupMembersByGroupID", mock.Anything, groupID).Return([]uuid.UUID{}, nil).Once()
	mockNotifier.On("Name").Return("mock").Maybe()

	ticket := &models.Ticket{
		ID:       uuid.New(),
		Title:    "Test Ticket",
		RealmID:  &realmID,
		Manager:  &models.UserShort{ID: x},
		Assignee: &models.UserShort{ID: assigneeID},
		Group:    &models.GroupShort{ID: groupID},
		Category: &models.CategoryShort{ID: categoryID},
	}

	expectDeliverAndPersist(mockRepo, mockNotifier, x, assigneeID)

	svc := &NotificationService{
		repo:             mockRepo,
		subscriptions:    mockSubs,
		realmSupervisors: mockUserRealms,
		groups:           mockGroups,
		txManager:        &mocks.MockTransactionManager{},
		channels:         []Notifier{mockNotifier},
	}

	err := svc.TicketCreated(context.Background(), ticket, uuid.New())
	assert.NoError(t, err)

	mockNotifier.AssertExpectations(t)
	mockRepo.AssertExpectations(t)
	// Ровно по одному уведомлению на получателя — повторной рассылки X нет.
	mockNotifier.AssertNumberOfCalls(t, "Notify", 2)
	mockRepo.AssertNumberOfCalls(t, "Create", 2)
}

// Группа тикета: уведомление о создании получает все участники группы, даже без
// исполнителя (участники группы не видят тикет иначе).
func TestNotificationService_TicketCreated_GroupMembersNotifiedWithoutAssignee(t *testing.T) {
	mockRepo, mockNotifier, svc := notificationServiceFixtures()

	groupID := uuid.New()
	memberID := uuid.New()
	mockRepo.On("GetGroupMembersByGroupID", mock.Anything, groupID).Return([]uuid.UUID{memberID}, nil).Maybe()

	ticket := &models.Ticket{
		ID:    uuid.New(),
		Title: "Test Ticket",
		Group: &models.GroupShort{ID: groupID},
	}

	expectDeliverAndPersist(mockRepo, mockNotifier, memberID)

	err := svc.TicketCreated(context.Background(), ticket, uuid.New())
	assert.NoError(t, err)
	mockRepo.AssertExpectations(t)
	mockNotifier.AssertExpectations(t)
}

// Дедупликация в TicketUpdated: менеджер заявки == исполнитель == подписчик события «статус» —
// всё ещё одно уведомление.
func TestNotificationService_TicketUpdated_DedupAssigneeManagerSubscriber(t *testing.T) {
	mockRepo := new(mocks.MockNotificationsRepo)
	mockSubs := new(mocks.MockTicketSubscriptionOps)
	mockUserRealms := new(mocks.MockUserRealmsService)
	mockGroups := new(mocks.MockGroupsRepo)
	mockNotifier := new(mocks.MockNotifier)

	x := uuid.New()
	actorID := uuid.New()
	categoryID := uuid.New()
	ticket := &models.Ticket{
		ID:       uuid.New(),
		Title:    "Test",
		Manager:  &models.UserShort{ID: x},
		Assignee: &models.UserShort{ID: x},
		Category: &models.CategoryShort{ID: categoryID},
	}
	changes := []*models.FieldChange{
		{Tag: models.ActionStatusChanged, OldVal: "open", NewVal: "in_progress"},
	}

	mockSubs.On("GetSubscribersByEvent", mock.Anything, ticket.ID, categoryID, mock.Anything).Return([]uuid.UUID{x}, nil).Once()
	mockRepo.On("GetCategoryEventSubscribers", mock.Anything, categoryID, mock.Anything).Return([]uuid.UUID{}, nil).Once()
	mockNotifier.On("Name").Return("mock").Maybe()

	expectDeliverAndPersist(mockRepo, mockNotifier, x)

	svc := &NotificationService{
		repo:             mockRepo,
		subscriptions:    mockSubs,
		realmSupervisors: mockUserRealms,
		groups:           mockGroups,
		txManager:        &mocks.MockTransactionManager{},
		channels:         []Notifier{mockNotifier},
	}

	err := svc.TicketUpdated(context.Background(), ticket, actorID, changes)
	assert.NoError(t, err)

	mockNotifier.AssertNumberOfCalls(t, "Notify", 1)
	mockRepo.AssertNumberOfCalls(t, "Create", 1)
}

func TestNotificationService_TicketCreated_NotDelivered_NotPersisted(t *testing.T) {
	mockRepo, mockNotifier, svc := notificationServiceFixtures()

	managerID := uuid.New()
	ticket := &models.Ticket{
		ID:      uuid.New(),
		Title:   "Test Ticket",
		Manager: &models.UserShort{ID: managerID},
	}

	mockNotifier.On("Notify", mock.Anything, managerID, mock.Anything, mock.Anything).Return(false, nil).Once()

	err := svc.TicketCreated(context.Background(), ticket, uuid.New())
	assert.NoError(t, err)
	mockRepo.AssertNotCalled(t, "Create", mock.Anything, mock.Anything, mock.Anything)
	mockNotifier.AssertExpectations(t)
}

func TestNotificationService_TicketCreated_ChannelError_NotPersisted(t *testing.T) {
	mockRepo, mockNotifier, svc := notificationServiceFixtures()

	managerID := uuid.New()
	ticket := &models.Ticket{
		ID:      uuid.New(),
		Title:   "Test Ticket",
		Manager: &models.UserShort{ID: managerID},
	}

	mockNotifier.On("Notify", mock.Anything, managerID, mock.Anything, mock.Anything).Return(false, assert.AnError).Once()

	err := svc.TicketCreated(context.Background(), ticket, uuid.New())
	assert.NoError(t, err)
	mockRepo.AssertNotCalled(t, "Create", mock.Anything, mock.Anything, mock.Anything)
	mockNotifier.AssertExpectations(t)
}

func TestNotificationService_TicketUpdated_Success(t *testing.T) {
	mockRepo, mockNotifier, svc := notificationServiceFixtures()

	actorID := uuid.New()
	managerID := uuid.New()
	ticket := &models.Ticket{
		ID:      uuid.New(),
		Title:   "Test",
		Manager: &models.UserShort{ID: managerID},
		Category: &models.CategoryShort{
			ID: uuid.New(),
		},
	}
	changes := []*models.FieldChange{
		{Tag: "title", OldVal: "Old", NewVal: "New"},
	}

	expectDeliverAndPersist(mockRepo, mockNotifier, managerID)

	err := svc.TicketUpdated(context.Background(), ticket, actorID, changes)
	assert.NoError(t, err)
	mockRepo.AssertExpectations(t)
	mockNotifier.AssertExpectations(t)
}

func TestNotificationService_TicketUpdated_ActorExcluded(t *testing.T) {
	mockRepo, mockNotifier, svc := notificationServiceFixtures()

	actorID := uuid.New()
	ticket := &models.Ticket{
		ID:      uuid.New(),
		Title:   "Test",
		Manager: &models.UserShort{ID: actorID},
		Category: &models.CategoryShort{
			ID: uuid.New(),
		},
	}
	changes := []*models.FieldChange{
		{Tag: "title", OldVal: "Old", NewVal: "New"},
	}

	err := svc.TicketUpdated(context.Background(), ticket, actorID, changes)
	assert.NoError(t, err)
	mockRepo.AssertNotCalled(t, "Create", mock.Anything, mock.Anything, mock.Anything)
	mockNotifier.AssertNotCalled(t, "Notify", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
}

func TestNotificationService_TicketUpdated_ActionAssigned_SelfAssign(t *testing.T) {
	mockRepo, mockNotifier, svc := notificationServiceFixtures()

	actorID := uuid.New()
	categoryID := uuid.New()
	respID := uuid.New()
	ticket := &models.Ticket{
		ID:    uuid.New(),
		Title: "Test",
		Category: &models.CategoryShort{
			ID: categoryID,
		},
	}

	changes := []*models.FieldChange{
		{Tag: models.ActionAssigned, OldVal: "", NewVal: actorID.String()},
	}

	mockRepo.On("GetResponsibleByCategory", mock.Anything, categoryID).Return([]uuid.UUID{respID}, nil)
	expectDeliverAndPersist(mockRepo, mockNotifier, respID)

	err := svc.TicketUpdated(context.Background(), ticket, actorID, changes)
	assert.NoError(t, err)
	mockRepo.AssertExpectations(t)
	mockNotifier.AssertExpectations(t)
}

func TestNotificationService_TicketUpdated_ActionAssigned_Other(t *testing.T) {
	mockRepo, mockNotifier, svc := notificationServiceFixtures()

	actorID := uuid.New()
	newAssigneeID := uuid.New()
	ticket := &models.Ticket{
		ID:    uuid.New(),
		Title: "Test",
		Category: &models.CategoryShort{
			ID: uuid.New(),
		},
	}

	changes := []*models.FieldChange{
		{Tag: models.ActionAssigned, OldVal: "", NewVal: newAssigneeID.String()},
	}

	expectDeliverAndPersist(mockRepo, mockNotifier, newAssigneeID)

	err := svc.TicketUpdated(context.Background(), ticket, actorID, changes)
	assert.NoError(t, err)
	mockRepo.AssertExpectations(t)
	mockNotifier.AssertExpectations(t)
}

func TestNotificationService_TicketUpdated_ActionAssignChanged_NotifiesOldAndNewAssignee(t *testing.T) {
	mockRepo, mockNotifier, svc := notificationServiceFixtures()

	actorID := uuid.New()
	oldAssigneeID := uuid.New()
	newAssigneeID := uuid.New()
	ticket := &models.Ticket{
		ID:       uuid.New(),
		Title:    "Test",
		Assignee: &models.UserShort{ID: newAssigneeID},
		Category: &models.CategoryShort{ID: uuid.New()},
	}

	changes := []*models.FieldChange{
		{Tag: models.ActionAssignChanged, OldVal: oldAssigneeID.String(), NewVal: newAssigneeID.String()},
	}

	expectDeliverAndPersist(mockRepo, mockNotifier, newAssigneeID, oldAssigneeID)

	err := svc.TicketUpdated(context.Background(), ticket, actorID, changes)
	assert.NoError(t, err)
	mockRepo.AssertExpectations(t)
	mockNotifier.AssertExpectations(t)
}

func TestNotificationService_TicketUpdated_ActionAssignChanged_TakenByOther_ActorExcluded(t *testing.T) {
	mockRepo, mockNotifier, svc := notificationServiceFixtures()

	actorID := uuid.New()
	oldAssigneeID := uuid.New()
	ticket := &models.Ticket{
		ID:       uuid.New(),
		Title:    "Test",
		Assignee: &models.UserShort{ID: actorID},
		Category: &models.CategoryShort{ID: uuid.New()},
	}

	changes := []*models.FieldChange{
		{Tag: models.ActionAssignChanged, OldVal: oldAssigneeID.String(), NewVal: actorID.String()},
	}

	// Новый исполнитель — сам актор, поэтому уведомление получает только прежний исполнитель.
	expectDeliverAndPersist(mockRepo, mockNotifier, oldAssigneeID)

	err := svc.TicketUpdated(context.Background(), ticket, actorID, changes)
	assert.NoError(t, err)
	mockRepo.AssertExpectations(t)
	mockNotifier.AssertExpectations(t)
}

func TestNotificationService_TicketUpdated_InvalidAssigneeUUID(t *testing.T) {
	mockRepo, _, svc := notificationServiceFixtures()

	ticket := &models.Ticket{
		ID:    uuid.New(),
		Title: "Test",
		Category: &models.CategoryShort{
			ID: uuid.New(),
		},
	}
	changes := []*models.FieldChange{
		{Tag: models.ActionAssigned, OldVal: "", NewVal: "not-a-uuid"},
	}

	err := svc.TicketUpdated(context.Background(), ticket, uuid.New(), changes)
	assert.NoError(t, err)
	mockRepo.AssertNotCalled(t, "Create", mock.Anything, mock.Anything, mock.Anything)
}

func TestNotificationService_TicketUpdated_StatusChange_AssigneeNotified(t *testing.T) {
	mockRepo, mockNotifier, svc := notificationServiceFixtures()

	assigneeID := uuid.New()
	ticket := &models.Ticket{
		ID:       uuid.New(),
		Title:    "Test",
		Assignee: &models.UserShort{ID: assigneeID},
		Category: &models.CategoryShort{ID: uuid.New()},
	}

	changes := []*models.FieldChange{
		{Tag: models.ActionStatusChanged, OldVal: "open", NewVal: "in_progress"},
	}

	expectDeliverAndPersist(mockRepo, mockNotifier, assigneeID)

	err := svc.TicketUpdated(context.Background(), ticket, uuid.New(), changes)
	assert.NoError(t, err)
	mockRepo.AssertExpectations(t)
	mockNotifier.AssertExpectations(t)
}

func TestNotificationService_TicketUpdated_StatusChange_AssigneeIsActor(t *testing.T) {
	mockRepo, mockNotifier, svc := notificationServiceFixtures()

	actorID := uuid.New()
	ticket := &models.Ticket{
		ID:       uuid.New(),
		Title:    "Test",
		Assignee: &models.UserShort{ID: actorID},
		Category: &models.CategoryShort{ID: uuid.New()},
	}

	changes := []*models.FieldChange{
		{Tag: models.ActionStatusChanged, OldVal: "open", NewVal: "in_progress"},
	}

	err := svc.TicketUpdated(context.Background(), ticket, actorID, changes)
	assert.NoError(t, err)
	mockRepo.AssertNotCalled(t, "Create", mock.Anything, mock.Anything, mock.Anything)
	mockNotifier.AssertNotCalled(t, "Notify", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
}

// Заказчик уведомляется о смене статуса заявки.
func TestNotificationService_TicketUpdated_StatusChange_OwnerNotified(t *testing.T) {
	mockRepo, mockNotifier, svc := notificationServiceFixtures()

	ownerID := uuid.New()
	ticket := &models.Ticket{
		ID:       uuid.New(),
		Title:    "Test",
		Owner:    &models.UserShort{ID: ownerID},
		Category: &models.CategoryShort{ID: uuid.New()},
	}

	changes := []*models.FieldChange{
		{Tag: models.ActionStatusChanged, OldVal: "open", NewVal: "in_progress"},
	}

	expectDeliverAndPersist(mockRepo, mockNotifier, ownerID)

	err := svc.TicketUpdated(context.Background(), ticket, uuid.New(), changes)
	assert.NoError(t, err)
	mockRepo.AssertExpectations(t)
	mockNotifier.AssertExpectations(t)
}

// Заказчик не уведомляется об изменении приоритета и срока — только статус и комментарии.
func TestNotificationService_TicketUpdated_PriorityDueDateChange_OwnerNotNotified(t *testing.T) {
	mockRepo, mockNotifier, svc := notificationServiceFixtures()

	ownerID := uuid.New()
	ticket := &models.Ticket{
		ID:       uuid.New(),
		Title:    "Test",
		Owner:    &models.UserShort{ID: ownerID},
		Category: &models.CategoryShort{ID: uuid.New()},
	}

	changes := []*models.FieldChange{
		{Tag: models.ActionPriorityChanged, OldVal: "low", NewVal: "urgent"},
		{Tag: models.ActionDueDateChanged, OldVal: "none", NewVal: "2026-09-02T12:00:00Z"},
	}

	err := svc.TicketUpdated(context.Background(), ticket, uuid.New(), changes)
	assert.NoError(t, err)
	mockRepo.AssertNotCalled(t, "Create", mock.Anything, mock.Anything, mock.Anything)
	mockNotifier.AssertNotCalled(t, "Notify", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
}

func TestNotificationService_TicketDeleted_Success(t *testing.T) {
	mockRepo, mockNotifier, svc := notificationServiceFixtures()

	managerID := uuid.New()
	categoryID := uuid.New()
	ticket := &models.Ticket{
		ID:       uuid.New(),
		Title:    "Deleted Ticket",
		Manager:  &models.UserShort{ID: managerID},
		Category: &models.CategoryShort{ID: categoryID},
	}

	mockRepo.On("GetResponsibleByCategory", mock.Anything, categoryID).Return([]uuid.UUID{}, nil)
	expectDeliverAndPersist(mockRepo, mockNotifier, managerID)

	err := svc.TicketDeleted(context.Background(), ticket)
	assert.NoError(t, err)
	mockRepo.AssertExpectations(t)
	mockNotifier.AssertExpectations(t)
}

func TestNotificationService_TicketDeleted_NoManager(t *testing.T) {
	mockRepo, mockNotifier, svc := notificationServiceFixtures()

	categoryID := uuid.New()
	respID := uuid.New()
	ticket := &models.Ticket{
		ID:       uuid.New(),
		Title:    "Deleted Ticket",
		Category: &models.CategoryShort{ID: categoryID},
	}

	mockRepo.On("GetResponsibleByCategory", mock.Anything, categoryID).Return([]uuid.UUID{respID}, nil)
	expectDeliverAndPersist(mockRepo, mockNotifier, respID)

	err := svc.TicketDeleted(context.Background(), ticket)
	assert.NoError(t, err)
	mockRepo.AssertExpectations(t)
	mockNotifier.AssertExpectations(t)
}

func TestNotificationService_TicketCommented_NotifiesAssignee(t *testing.T) {
	mockRepo, mockNotifier, svc := notificationServiceFixtures()

	assigneeID := uuid.New()
	actorID := uuid.New()
	ticket := &models.Ticket{
		ID:       uuid.New(),
		Title:    "Comment Ticket",
		Assignee: &models.UserShort{ID: assigneeID},
		Category: &models.CategoryShort{ID: uuid.New()},
	}

	expectDeliverAndPersist(mockRepo, mockNotifier, assigneeID)

	err := svc.TicketCommented(context.Background(), &models.NotificationCommentDTO{
		Ticket:      ticket,
		ActorID:     actorID,
		CommentText: "уточните сроки",
		AuthorLabel: "Петров Иван",
	})
	assert.NoError(t, err)
	mockRepo.AssertExpectations(t)
	mockNotifier.AssertExpectations(t)
}

func TestNotificationService_TicketCommented_ActorExcluded(t *testing.T) {
	mockRepo, mockNotifier, svc := notificationServiceFixtures()

	actorID := uuid.New()
	ticket := &models.Ticket{
		ID:       uuid.New(),
		Title:    "Comment Ticket",
		Assignee: &models.UserShort{ID: actorID},
		Category: &models.CategoryShort{ID: uuid.New()},
	}

	err := svc.TicketCommented(context.Background(), &models.NotificationCommentDTO{
		Ticket:      ticket,
		ActorID:     actorID,
		CommentText: "уточните сроки",
		AuthorLabel: "Петров Иван",
	})
	assert.NoError(t, err)
	mockRepo.AssertNotCalled(t, "Create", mock.Anything, mock.Anything, mock.Anything)
	mockNotifier.AssertNotCalled(t, "Notify", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
}

func TestNotificationService_AttachmentAdded_NotifiesAssignee(t *testing.T) {
	mockRepo, mockNotifier, svc := notificationServiceFixtures()

	assigneeID := uuid.New()
	actorID := uuid.New()
	ticket := &models.Ticket{
		ID:       uuid.New(),
		Title:    "Attachment Ticket",
		Assignee: &models.UserShort{ID: assigneeID},
		Category: &models.CategoryShort{ID: uuid.New()},
	}

	expectDeliverAndPersist(mockRepo, mockNotifier, assigneeID)

	err := svc.AttachmentAdded(context.Background(), ticket, actorID)
	assert.NoError(t, err)
	mockRepo.AssertExpectations(t)
	mockNotifier.AssertExpectations(t)
}

// overdueTestRule — правило просрочки для тестов NotifyOverdue.
func overdueTestRule() *models.OverdueReminderRule {
	return &models.OverdueReminderRule{
		Priority: models.PriorityHigh,
		Interval: 3 * time.Hour,
		Title:    "Напоминание о просроченной задаче",
	}
}

func TestNotificationService_NotifyOverdue_ManagerExcludedByDefault(t *testing.T) {
	mockRepo, mockNotifier, svc := notificationServiceFixtures()

	assigneeID := uuid.New()
	managerID := uuid.New()
	ticket := &models.Ticket{
		ID:       uuid.New(),
		Title:    "Overdue Ticket",
		Assignee: &models.UserShort{ID: assigneeID},
		Manager:  &models.UserShort{ID: managerID},
		Category: nil,
		Group:    nil,
		RealmID:  nil,
	}

	mockRepo.On("CanSendReminder", mock.Anything, ticket.ID, models.EventOverdue, reminderDedupInterval(3*time.Hour)).Return(true, nil).Once()
	mockRepo.On("LatestNotificationAt", mock.Anything, ticket.ID, string(models.NotificationTicketOverdue)).Return((*time.Time)(nil), nil).Once()
	expectDeliverAndPersist(mockRepo, mockNotifier, assigneeID)
	mockNotifier.AssertNotCalled(t, "Notify", mock.Anything, managerID, mock.Anything, mock.Anything)

	err := svc.NotifyOverdue(context.Background(), ticket, overdueTestRule())
	assert.NoError(t, err)
	mockRepo.AssertExpectations(t)
	mockNotifier.AssertExpectations(t)
}

// Менеджер получает напоминание о просрочке, если сам включил overdue по категории.
func TestNotificationService_NotifyOverdue_ManagerOptedIn_Notified(t *testing.T) {
	assigneeID := uuid.New()
	managerID := uuid.New()
	categoryID := uuid.New()
	mockRepo, mockNotifier, svc := notificationServiceFixtures(notificationFixtureSubs{eventSubs: []uuid.UUID{managerID}})

	ticket := &models.Ticket{
		ID:       uuid.New(),
		Title:    "Overdue Ticket",
		Assignee: &models.UserShort{ID: assigneeID},
		Manager:  &models.UserShort{ID: managerID},
		Category: &models.CategoryShort{ID: categoryID},
	}

	mockRepo.On("CanSendReminder", mock.Anything, ticket.ID, models.EventOverdue, reminderDedupInterval(3*time.Hour)).Return(true, nil).Once()
	mockRepo.On("LatestNotificationAt", mock.Anything, ticket.ID, string(models.NotificationTicketOverdue)).Return((*time.Time)(nil), nil).Once()
	expectDeliverAndPersist(mockRepo, mockNotifier, assigneeID, managerID)

	err := svc.NotifyOverdue(context.Background(), ticket, overdueTestRule())
	require.NoError(t, err)
	mockRepo.AssertExpectations(t)
	mockNotifier.AssertExpectations(t)
}

// Повторная отправка (тикет уже оповещали): получатели — подписчики
// overdueRepeat, а не разового overdue; исполнитель присутствует всегда.
func TestNotificationService_NotifyOverdue_RepeatPhase_RepeatSubscribersOnly(t *testing.T) {
	assigneeID := uuid.New()
	repeatSubID := uuid.New()
	onceOnlyID := uuid.New()
	categoryID := uuid.New()
	// eventSubs фикстуры отдаются для любого поля события; onceOnlyID сюда не кладём —
	// проверяем именно вызов с полем overdueRepeat и состав получателей.
	mockRepo, mockNotifier, svc := notificationServiceFixtures(notificationFixtureSubs{eventSubs: []uuid.UUID{repeatSubID}})

	ticket := &models.Ticket{
		ID:       uuid.New(),
		Title:    "Overdue Ticket",
		Assignee: &models.UserShort{ID: assigneeID},
		Category: &models.CategoryShort{ID: categoryID},
	}

	mockRepo.On("CanSendReminder", mock.Anything, ticket.ID, models.EventOverdue, reminderDedupInterval(3*time.Hour)).Return(true, nil).Once()
	latestAt := time.Now()
	mockRepo.On("LatestNotificationAt", mock.Anything, ticket.ID, string(models.NotificationTicketOverdue)).Return(&latestAt, nil).Once()
	expectDeliverAndPersist(mockRepo, mockNotifier, assigneeID, repeatSubID)
	mockNotifier.AssertNotCalled(t, "Notify", mock.Anything, onceOnlyID, mock.Anything, mock.Anything)

	err := svc.NotifyOverdue(context.Background(), ticket, overdueTestRule())

	require.NoError(t, err)
	mockSubs := svc.subscriptions.(*mocks.MockTicketSubscriptionOps)
	mockSubs.AssertCalled(t, "GetSubscribersByEvent", mock.Anything, ticket.ID, categoryID, models.EventFieldName(models.EventOverdueRepeat))
	mockRepo.AssertExpectations(t)
	mockNotifier.AssertExpectations(t)
}

// Дайджест: у исполнителя больше порога готовых тикетов за тик — одно DM
// списком (data.digest) вместо потока по одному; журнал пишется по каждому тикету.
func TestNotificationService_NotifyOverdueBatch_DigestAboveThreshold(t *testing.T) {
	mockRepo, mockNotifier, svc := notificationServiceFixtures()

	assigneeID := uuid.New()
	tickets := make([]*models.Ticket, 0, 4)
	for i := 0; i < 4; i++ {
		tickets = append(tickets, &models.Ticket{
			ID:       uuid.New(),
			Title:    "Overdue Ticket",
			Assignee: &models.UserShort{ID: assigneeID},
		})
	}

	mockRepo.On("CanSendReminder", mock.Anything, mock.Anything, models.EventOverdue, reminderDedupInterval(3*time.Hour)).Return(true, nil)
	mockRepo.On("LatestNotificationAt", mock.Anything, mock.Anything, string(models.NotificationTicketOverdue)).Return((*time.Time)(nil), nil)
	mockNotifier.On("Notify", mock.Anything, assigneeID, mock.MatchedBy(func(dto *models.CreateNotificationDTO) bool {
		return strings.Contains(string(dto.Data), `"digest"`)
	}), mock.Anything).Return(true, nil).Once()
	mockRepo.On("Create", mock.Anything, nil, mock.MatchedBy(func(dto *models.CreateNotificationDTO) bool {
		return dto.UserID == assigneeID
	})).Return(nil).Times(4)

	err := svc.NotifyOverdueBatch(context.Background(), tickets, overdueTestRule())

	require.NoError(t, err)
	mockRepo.AssertExpectations(t)
	mockNotifier.AssertExpectations(t)
}

// Ниже порога — индивидуальные DM по каждому тикету, без дайджеста.
func TestNotificationService_NotifyOverdueBatch_IndividualBelowThreshold(t *testing.T) {
	mockRepo, mockNotifier, svc := notificationServiceFixtures()

	assigneeID := uuid.New()
	tickets := []*models.Ticket{
		{ID: uuid.New(), Title: "Overdue One", Assignee: &models.UserShort{ID: assigneeID}},
		{ID: uuid.New(), Title: "Overdue Two", Assignee: &models.UserShort{ID: assigneeID}},
	}

	mockRepo.On("CanSendReminder", mock.Anything, mock.Anything, models.EventOverdue, reminderDedupInterval(3*time.Hour)).Return(true, nil)
	mockRepo.On("LatestNotificationAt", mock.Anything, mock.Anything, string(models.NotificationTicketOverdue)).Return((*time.Time)(nil), nil)
	mockNotifier.On("Notify", mock.Anything, assigneeID, mock.MatchedBy(func(dto *models.CreateNotificationDTO) bool {
		return !strings.Contains(string(dto.Data), `"digest"`)
	}), mock.Anything).Return(true, nil).Times(2)
	mockRepo.On("Create", mock.Anything, nil, mock.MatchedBy(func(dto *models.CreateNotificationDTO) bool {
		return dto.UserID == assigneeID
	})).Return(nil).Times(2)

	err := svc.NotifyOverdueBatch(context.Background(), tickets, overdueTestRule())

	require.NoError(t, err)
	mockRepo.AssertExpectations(t)
	mockNotifier.AssertExpectations(t)
}

// Эскалация: просрочка старше порога — менеджер с opt-in overdue (разовое
// событие) получает дополнительное DM, хотя в повторной фазе его нет среди
// получателей; исполнитель при этом продолжает получать свои повторы.
func TestNotificationService_NotifyOverdue_EscalatesToOptedInManager(t *testing.T) {
	assigneeID := uuid.New()
	managerID := uuid.New()
	categoryID := uuid.New()

	mockRepo := new(mocks.MockNotificationsRepo)
	mockSubs := new(mocks.MockTicketSubscriptionOps)
	mockNotifier := new(mocks.MockNotifier)
	mockNotifier.On("Name").Return("mock").Maybe()
	svc := &NotificationService{
		repo:          mockRepo,
		subscriptions: mockSubs,
		txManager:     &mocks.MockTransactionManager{},
		channels:      []Notifier{mockNotifier},
	}

	due := time.Now().Add(-10 * 24 * time.Hour)
	ticket := &models.Ticket{
		ID:       uuid.New(),
		Title:    "Overdue Ticket",
		Assignee: &models.UserShort{ID: assigneeID},
		Manager:  &models.UserShort{ID: managerID},
		Category: &models.CategoryShort{ID: categoryID},
		DueDate:  &due,
	}
	rule := &models.OverdueReminderRule{
		Priority: models.PriorityHigh, Interval: 3 * time.Hour,
		Title: models.OverdueReminderDefaultTitle, EscalationAfterDays: 7, EscalationDays: 2,
	}

	// Разовое событие: менеджер подписан; повторное: пусто.
	mockSubs.On("GetSubscribersByEvent", mock.Anything, ticket.ID, categoryID, models.EventFieldName(models.EventOverdue)).Return([]uuid.UUID{managerID}, nil)
	mockSubs.On("GetSubscribersByEvent", mock.Anything, ticket.ID, categoryID, models.EventFieldName(models.EventOverdueRepeat)).Return([]uuid.UUID{}, nil)
	mockRepo.On("GetCategoryEventSubscribers", mock.Anything, categoryID, mock.Anything).Return([]uuid.UUID{}, nil)
	mockRepo.On("GetGroupEventSubscribers", mock.Anything, mock.Anything, mock.Anything).Return([]uuid.UUID{}, nil).Maybe()

	mockRepo.On("CanSendReminder", mock.Anything, ticket.ID, models.EventOverdue, reminderDedupInterval(3*time.Hour)).Return(true, nil).Once()
	mockRepo.On("CanSendReminder", mock.Anything, ticket.ID, models.EventOverdueEscalation, reminderDedupInterval(48*time.Hour)).Return(true, nil).Once()
	// Журнал уже есть — фаза повторная: обычный флоу идёт подписчикам overdueRepeat (пусто) + исполнителю.
	latestAt := time.Now()
	mockRepo.On("LatestNotificationAt", mock.Anything, ticket.ID, string(models.NotificationTicketOverdue)).Return(&latestAt, nil).Once()
	mockNotifier.On("Notify", mock.Anything, assigneeID, mock.Anything, mock.Anything).Return(true, nil).Once()
	mockNotifier.On("Notify", mock.Anything, managerID, mock.Anything, mock.Anything).Return(true, nil).Once()
	mockRepo.On("Create", mock.Anything, nil, mock.Anything).Return(nil).Times(2)

	err := svc.NotifyOverdueBatch(context.Background(), []*models.Ticket{ticket}, rule)

	require.NoError(t, err)
	mockRepo.AssertExpectations(t)
	mockNotifier.AssertExpectations(t)
	mockSubs.AssertExpectations(t)
}

// Без opt-in overdue у менеджера эскалации нет: только обычный флоу исполнителя.
func TestNotificationService_NotifyOverdue_NoEscalationWithoutOptIn(t *testing.T) {
	mockRepo, mockNotifier, svc := notificationServiceFixtures()

	assigneeID := uuid.New()
	managerID := uuid.New()
	due := time.Now().Add(-10 * 24 * time.Hour)
	ticket := &models.Ticket{
		ID:       uuid.New(),
		Title:    "Overdue Ticket",
		Assignee: &models.UserShort{ID: assigneeID},
		Manager:  &models.UserShort{ID: managerID},
		Category: &models.CategoryShort{ID: uuid.New()},
		DueDate:  &due,
	}
	rule := &models.OverdueReminderRule{
		Priority: models.PriorityHigh, Interval: 3 * time.Hour,
		Title: models.OverdueReminderDefaultTitle, EscalationAfterDays: 7, EscalationDays: 2,
	}

	mockRepo.On("CanSendReminder", mock.Anything, ticket.ID, models.EventOverdue, reminderDedupInterval(3*time.Hour)).Return(true, nil).Once()
	mockRepo.On("LatestNotificationAt", mock.Anything, ticket.ID, string(models.NotificationTicketOverdue)).Return((*time.Time)(nil), nil).Once()
	expectDeliverAndPersist(mockRepo, mockNotifier, assigneeID)
	mockNotifier.AssertNotCalled(t, "Notify", mock.Anything, managerID, mock.Anything, mock.Anything)
	// Слот эскалации берётся первым (атомарно между репликами); без opt-in он откатывается.
	mockRepo.On("CanSendReminder", mock.Anything, ticket.ID, models.EventOverdueEscalation, reminderDedupInterval(48*time.Hour)).Return(true, nil).Once()
	mockRepo.On("ReleaseReminderSlot", mock.Anything, ticket.ID, models.EventOverdueEscalation).Return(nil).Once()

	err := svc.NotifyOverdueBatch(context.Background(), []*models.Ticket{ticket}, rule)

	require.NoError(t, err)
	mockRepo.AssertExpectations(t)
	mockNotifier.AssertExpectations(t)
}

// Порог эскалации уже превышен всеми тикетами (например, только что снижен):
// менеджер получает один дайджест, а не пачку DM по числу тикетов.
func TestNotificationService_NotifyOverdue_EscalationDigestAfterThresholdLowered(t *testing.T) {
	managerID := uuid.New()
	categoryID := uuid.New()

	mockRepo := new(mocks.MockNotificationsRepo)
	mockSubs := new(mocks.MockTicketSubscriptionOps)
	mockNotifier := new(mocks.MockNotifier)
	mockNotifier.On("Name").Return("mock").Maybe()
	svc := &NotificationService{
		repo:          mockRepo,
		subscriptions: mockSubs,
		txManager:     &mocks.MockTransactionManager{},
		channels:      []Notifier{mockNotifier},
	}

	due := time.Now().Add(-10 * 24 * time.Hour)
	tickets := make([]*models.Ticket, 0, 4)
	for i := 0; i < 4; i++ {
		tickets = append(tickets, &models.Ticket{
			ID:       uuid.New(),
			Title:    "Overdue Ticket",
			Assignee: &models.UserShort{ID: uuid.New()},
			Manager:  &models.UserShort{ID: managerID},
			Category: &models.CategoryShort{ID: categoryID},
			DueDate:  &due,
		})
	}
	rule := &models.OverdueReminderRule{
		Priority: models.PriorityHigh, Interval: 3 * time.Hour,
		Title: models.OverdueReminderDefaultTitle, EscalationAfterDays: 7, EscalationDays: 2,
	}

	mockSubs.On("GetSubscribersByEvent", mock.Anything, mock.Anything, categoryID, models.EventFieldName(models.EventOverdue)).Return([]uuid.UUID{managerID}, nil)
	mockSubs.On("GetSubscribersByEvent", mock.Anything, mock.Anything, categoryID, models.EventFieldName(models.EventOverdueRepeat)).Return([]uuid.UUID{}, nil)
	mockRepo.On("GetCategoryEventSubscribers", mock.Anything, categoryID, mock.Anything).Return([]uuid.UUID{}, nil)
	mockRepo.On("CanSendReminder", mock.Anything, mock.Anything, models.EventOverdue, reminderDedupInterval(3*time.Hour)).Return(true, nil)
	mockRepo.On("CanSendReminder", mock.Anything, mock.Anything, models.EventOverdueEscalation, reminderDedupInterval(48*time.Hour)).Return(true, nil)
	digestLatest := due.Add(24 * time.Hour)
	mockRepo.On("LatestNotificationAt", mock.Anything, mock.Anything, string(models.NotificationTicketOverdue)).Return(&digestLatest, nil)
	// Исполнители — по одному индивидуальному DM; менеджер — один дайджест.
	mockNotifier.On("Notify", mock.Anything, mock.Anything, mock.MatchedBy(func(dto *models.CreateNotificationDTO) bool {
		return !strings.Contains(string(dto.Data), `"digest"`)
	}), mock.Anything).Return(true, nil).Times(4)
	mockNotifier.On("Notify", mock.Anything, managerID, mock.MatchedBy(func(dto *models.CreateNotificationDTO) bool {
		return strings.Contains(string(dto.Data), `"digest"`)
	}), mock.Anything).Return(true, nil).Once()
	// Журнал: 4 строки исполнителей + 4 строки менеджера по дайджесту.
	mockRepo.On("Create", mock.Anything, nil, mock.Anything).Return(nil).Times(8)

	err := svc.NotifyOverdueBatch(context.Background(), tickets, rule)

	require.NoError(t, err)
	mockRepo.AssertExpectations(t)
	mockNotifier.AssertExpectations(t)
	mockSubs.AssertExpectations(t)
}

// Срок перенесён вперёд и тикет просрочился снова: уведомления до текущего
// срока не засчитываются — фаза первого цикла (подписчики overdue), а не повтора.
func TestNotificationService_NotifyOverdue_PhaseResetByNewDueDate(t *testing.T) {
	assigneeID := uuid.New()
	managerID := uuid.New()
	categoryID := uuid.New()

	mockRepo := new(mocks.MockNotificationsRepo)
	mockSubs := new(mocks.MockTicketSubscriptionOps)
	mockNotifier := new(mocks.MockNotifier)
	mockNotifier.On("Name").Return("mock").Maybe()
	svc := &NotificationService{
		repo:          mockRepo,
		subscriptions: mockSubs,
		txManager:     &mocks.MockTransactionManager{},
		channels:      []Notifier{mockNotifier},
	}

	due := time.Now().Add(-time.Hour)
	ticket := &models.Ticket{
		ID:       uuid.New(),
		Title:    "Overdue Ticket",
		Assignee: &models.UserShort{ID: assigneeID},
		Manager:  &models.UserShort{ID: managerID},
		Category: &models.CategoryShort{ID: categoryID},
		DueDate:  &due,
	}
	rule := &models.OverdueReminderRule{
		Priority: models.PriorityHigh, Interval: 3 * time.Hour,
		Title: models.OverdueReminderDefaultTitle, EscalationAfterDays: 7, EscalationDays: 2,
	}

	mockSubs.On("GetSubscribersByEvent", mock.Anything, ticket.ID, categoryID, models.EventFieldName(models.EventOverdue)).Return([]uuid.UUID{managerID}, nil)
	mockRepo.On("GetCategoryEventSubscribers", mock.Anything, categoryID, mock.Anything).Return([]uuid.UUID{}, nil)
	mockRepo.On("CanSendReminder", mock.Anything, ticket.ID, models.EventOverdue, reminderDedupInterval(3*time.Hour)).Return(true, nil).Once()
	// Журнал есть, но до текущего срока; срок после этого двигали в будущее —
	// начался новый цикл, фаза первого уведомления.
	latestAt := due.Add(-time.Hour)
	mockRepo.On("LatestNotificationAt", mock.Anything, ticket.ID, string(models.NotificationTicketOverdue)).Return(&latestAt, nil).Once()
	mockRepo.On("HasFutureDueDateChange", mock.Anything, ticket.ID,
		mock.MatchedBy(func(after time.Time) bool { return after.Equal(latestAt) })).Return(true, nil).Once()
	mockNotifier.On("Notify", mock.Anything, assigneeID, mock.Anything, mock.Anything).Return(true, nil).Once()
	mockNotifier.On("Notify", mock.Anything, managerID, mock.Anything, mock.Anything).Return(true, nil).Once()
	mockRepo.On("Create", mock.Anything, nil, mock.Anything).Return(nil).Times(2)

	err := svc.NotifyOverdueBatch(context.Background(), []*models.Ticket{ticket}, rule)

	require.NoError(t, err)
	mockSubs.AssertCalled(t, "GetSubscribersByEvent", mock.Anything, ticket.ID, categoryID, models.EventFieldName(models.EventOverdue))
	mockRepo.AssertExpectations(t)
	mockNotifier.AssertExpectations(t)
	mockSubs.AssertExpectations(t)
}

// Дайджест активных напоминаний: у исполнителя больше порога готовых тикетов
// за тик — одно DM списком (data.digest), журнал пишется по каждому тикету.
func TestNotificationService_NotifyPriorityReminderBatch_DigestAboveThreshold(t *testing.T) {
	mockRepo, mockNotifier, svc := notificationServiceFixtures()

	assigneeID := uuid.New()
	tickets := make([]*models.Ticket, 0, 4)
	for i := 0; i < 4; i++ {
		tickets = append(tickets, &models.Ticket{
			ID:       uuid.New(),
			Title:    "High priority task",
			Priority: models.PriorityHigh,
			Assignee: &models.UserShort{ID: assigneeID},
		})
	}
	rule := &models.PriorityReminderRule{Priority: models.PriorityHigh, Interval: 3 * time.Hour, Title: "Важная задача"}

	mockRepo.On("CanSendReminder", mock.Anything, mock.Anything, models.EventReminderHigh, reminderDedupInterval(3*time.Hour)).Return(true, nil)
	mockNotifier.On("Notify", mock.Anything, assigneeID, mock.MatchedBy(func(dto *models.CreateNotificationDTO) bool {
		return strings.Contains(string(dto.Data), `"digest"`) && dto.Type == string(models.NotificationTicketReminderHigh)
	}), mock.Anything).Return(true, nil).Once()
	mockRepo.On("Create", mock.Anything, nil, mock.MatchedBy(func(dto *models.CreateNotificationDTO) bool {
		return dto.UserID == assigneeID
	})).Return(nil).Times(4)

	err := svc.NotifyPriorityReminderBatch(context.Background(), tickets, rule)

	require.NoError(t, err)
	mockRepo.AssertExpectations(t)
	mockNotifier.AssertExpectations(t)
}

// Ниже порога — индивидуальные DM по каждому тикету, без дайджеста.
func TestNotificationService_NotifyPriorityReminderBatch_IndividualBelowThreshold(t *testing.T) {
	mockRepo, mockNotifier, svc := notificationServiceFixtures()

	assigneeID := uuid.New()
	tickets := []*models.Ticket{
		{ID: uuid.New(), Title: "High One", Priority: models.PriorityHigh, Assignee: &models.UserShort{ID: assigneeID}},
		{ID: uuid.New(), Title: "High Two", Priority: models.PriorityHigh, Assignee: &models.UserShort{ID: assigneeID}},
	}
	rule := &models.PriorityReminderRule{Priority: models.PriorityHigh, Interval: 3 * time.Hour, Title: "Важная задача"}

	mockRepo.On("CanSendReminder", mock.Anything, mock.Anything, models.EventReminderHigh, reminderDedupInterval(3*time.Hour)).Return(true, nil)
	mockNotifier.On("Notify", mock.Anything, assigneeID, mock.MatchedBy(func(dto *models.CreateNotificationDTO) bool {
		return !strings.Contains(string(dto.Data), `"digest"`)
	}), mock.Anything).Return(true, nil).Times(2)
	mockRepo.On("Create", mock.Anything, nil, mock.MatchedBy(func(dto *models.CreateNotificationDTO) bool {
		return dto.UserID == assigneeID
	})).Return(nil).Times(2)

	err := svc.NotifyPriorityReminderBatch(context.Background(), tickets, rule)

	require.NoError(t, err)
	mockRepo.AssertExpectations(t)
	mockNotifier.AssertExpectations(t)
}

func TestNotificationService_NotifyOverdue_DedupNotYet(t *testing.T) {
	mockRepo, mockNotifier, svc := notificationServiceFixtures()

	assigneeID := uuid.New()
	ticket := &models.Ticket{
		ID:       uuid.New(),
		Title:    "Overdue Ticket",
		Assignee: &models.UserShort{ID: assigneeID},
	}

	mockRepo.On("CanSendReminder", mock.Anything, ticket.ID, models.EventOverdue, reminderDedupInterval(3*time.Hour)).Return(false, nil).Once()

	err := svc.NotifyOverdue(context.Background(), ticket, overdueTestRule())
	assert.NoError(t, err)
	mockRepo.AssertNotCalled(t, "Create", mock.Anything, mock.Anything, mock.Anything)
	mockNotifier.AssertNotCalled(t, "Notify", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
}

func TestNotificationService_NotifyOverdue_PartialDeliver_PersistsOnlyDelivered(t *testing.T) {
	assigneeID := uuid.New()
	managerID := uuid.New()
	mockRepo, mockNotifier, svc := notificationServiceFixtures(notificationFixtureSubs{eventSubs: []uuid.UUID{managerID}})

	ticket := &models.Ticket{
		ID:       uuid.New(),
		Title:    "Overdue Ticket",
		Assignee: &models.UserShort{ID: assigneeID},
		Manager:  &models.UserShort{ID: managerID},
		Category: &models.CategoryShort{ID: uuid.New()},
	}

	mockRepo.On("CanSendReminder", mock.Anything, ticket.ID, models.EventOverdue, reminderDedupInterval(3*time.Hour)).Return(true, nil).Once()
	mockRepo.On("LatestNotificationAt", mock.Anything, ticket.ID, string(models.NotificationTicketOverdue)).Return((*time.Time)(nil), nil).Once()
	mockNotifier.On("Notify", mock.Anything, assigneeID, mock.Anything, mock.Anything).Return(true, nil).Once()
	mockNotifier.On("Notify", mock.Anything, managerID, mock.Anything, mock.Anything).Return(false, nil).Once()
	mockRepo.On("Create", mock.Anything, nil, mock.MatchedBy(func(dto *models.CreateNotificationDTO) bool {
		return dto.UserID == assigneeID
	})).Return(nil).Once()

	err := svc.NotifyOverdue(context.Background(), ticket, overdueTestRule())
	assert.NoError(t, err)
	mockRepo.AssertExpectations(t)
	mockNotifier.AssertExpectations(t)
}

func TestNotificationService_NotifyDeadlineSoon_FiresReachedThresholds(t *testing.T) {
	mockRepo, mockNotifier, svc := notificationServiceFixtures()

	assigneeID := uuid.New()
	due := time.Now().Add(30 * time.Minute)
	ticket := &models.Ticket{
		ID:       uuid.New(),
		Title:    "Soon Ticket",
		Assignee: &models.UserShort{ID: assigneeID},
		DueDate:  &due,
	}
	settingsRaw, err := json.Marshal(&models.NotificationSettingsPayload{
		Enabled:           true,
		Categories:        []models.CategoryNotificationSetting{},
		Groups:            []models.GroupNotificationSetting{},
		DeadlineReminders: []int{60, 30, 15},
	})
	require.NoError(t, err)
	mockRepo.On("GetSettings", mock.Anything, assigneeID).Return(&models.NotificationSettings{UserID: assigneeID, Settings: settingsRaw}, nil)
	mockRepo.On("HasDeadlineReminder", mock.Anything, assigneeID, ticket.ID, 60).Return(false, nil).Once()
	mockRepo.On("HasDeadlineReminder", mock.Anything, assigneeID, ticket.ID, 30).Return(false, nil).Once()
	mockNotifier.On("Notify", mock.Anything, assigneeID, mock.Anything, mock.Anything).Return(true, nil).Once()
	mockRepo.On("Create", mock.Anything, nil, mock.MatchedBy(func(dto *models.CreateNotificationDTO) bool {
		return dto.Type == string(models.NotificationDeadlineSoon)
	})).Return(nil).Once()

	err = svc.NotifyDeadlineSoon(context.Background(), ticket)
	assert.NoError(t, err)
	mockRepo.AssertNotCalled(t, "HasDeadlineReminder", mock.Anything, assigneeID, ticket.ID, 15)
	mockNotifier.AssertExpectations(t)
	mockRepo.AssertExpectations(t)
}

func TestNotificationService_NotifyDeadlineSoon_SingleNotificationWhenSeveralThresholdsReached(t *testing.T) {
	mockRepo, mockNotifier, svc := notificationServiceFixtures()

	assigneeID := uuid.New()
	due := time.Now().Add(20 * time.Hour)
	ticket := &models.Ticket{
		ID:       uuid.New(),
		Title:    "Soon Ticket",
		Assignee: &models.UserShort{ID: assigneeID},
		DueDate:  &due,
	}
	settingsRaw, err := json.Marshal(&models.NotificationSettingsPayload{
		Enabled:           true,
		Categories:        []models.CategoryNotificationSetting{},
		Groups:            []models.GroupNotificationSetting{},
		DeadlineReminders: []int{2880, 1440, 360},
	})
	require.NoError(t, err)
	mockRepo.On("GetSettings", mock.Anything, assigneeID).Return(&models.NotificationSettings{UserID: assigneeID, Settings: settingsRaw}, nil)
	// Дедлайн в 20h (1200 мин) попадает одновременно в пороги 2880 («за 2 дня») и 1440
	// («за 1 день») — должно уйти только одно уведомление, по ближайшему (самому тесному) порогу.
	mockRepo.On("HasDeadlineReminder", mock.Anything, assigneeID, ticket.ID, 2880).Return(false, nil).Once()
	mockRepo.On("HasDeadlineReminder", mock.Anything, assigneeID, ticket.ID, 1440).Return(false, nil).Once()

	expectDeliverAndPersist(mockRepo, mockNotifier, assigneeID)

	err = svc.NotifyDeadlineSoon(context.Background(), ticket)
	assert.NoError(t, err)
	mockRepo.AssertNotCalled(t, "HasDeadlineReminder", mock.Anything, assigneeID, ticket.ID, 360)
	mockNotifier.AssertNumberOfCalls(t, "Notify", 1)
	mockRepo.AssertExpectations(t)
	mockNotifier.AssertExpectations(t)
}

func TestNotificationService_NotifyDeadlineSoon_NoAssignee(t *testing.T) {
	mockRepo, mockNotifier, svc := notificationServiceFixtures()

	due := time.Now().Add(time.Hour)
	ticket := &models.Ticket{ID: uuid.New(), Title: "No Assignee", DueDate: &due}

	err := svc.NotifyDeadlineSoon(context.Background(), ticket)
	assert.NoError(t, err)
	mockRepo.AssertNotCalled(t, "Create", mock.Anything, mock.Anything, mock.Anything)
	mockNotifier.AssertNotCalled(t, "Notify", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
}

func TestNotificationService_NotifyDeadlineSoon_NoDueDate(t *testing.T) {
	mockRepo, mockNotifier, svc := notificationServiceFixtures()

	assigneeID := uuid.New()
	ticket := &models.Ticket{ID: uuid.New(), Title: "No Due", Assignee: &models.UserShort{ID: assigneeID}}

	err := svc.NotifyDeadlineSoon(context.Background(), ticket)
	assert.NoError(t, err)
	mockRepo.AssertNotCalled(t, "Create", mock.Anything, mock.Anything, mock.Anything)
	mockNotifier.AssertNotCalled(t, "Notify", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
}

func TestNotificationService_NotifyDeadlineSoon_AlreadySent(t *testing.T) {
	mockRepo, mockNotifier, svc := notificationServiceFixtures()

	assigneeID := uuid.New()
	due := time.Now()
	ticket := &models.Ticket{
		ID:       uuid.New(),
		Title:    "Seen",
		Assignee: &models.UserShort{ID: assigneeID},
		DueDate:  &due,
	}
	settingsRaw, err := json.Marshal(&models.NotificationSettingsPayload{
		Enabled:           true,
		Categories:        []models.CategoryNotificationSetting{},
		Groups:            []models.GroupNotificationSetting{},
		DeadlineReminders: []int{30},
	})
	require.NoError(t, err)
	mockRepo.On("GetSettings", mock.Anything, assigneeID).Return(&models.NotificationSettings{UserID: assigneeID, Settings: settingsRaw}, nil)
	mockRepo.On("HasDeadlineReminder", mock.Anything, assigneeID, ticket.ID, 30).Return(true, nil).Once()

	err = svc.NotifyDeadlineSoon(context.Background(), ticket)
	assert.NoError(t, err)
	mockRepo.AssertNotCalled(t, "Create", mock.Anything, mock.Anything, mock.Anything)
	mockNotifier.AssertNotCalled(t, "Notify", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
}

func TestNotificationService_GetDeadlineReminders_DeniedForNonMember(t *testing.T) {
	_, _, svc := notificationServiceFixtures()

	userID := uuid.New()
	realmID := uuid.New()
	svc.groups = mockGroupsForMembership(t, userID, realmID, []uuid.UUID{})

	reminders, err := svc.GetDeadlineReminders(context.Background(), userID, realmID)
	assert.ErrorIs(t, err, models.ErrPermissionDenied)
	assert.Nil(t, reminders)
}

func TestNotificationService_GetDeadlineReminders_MemberReturnsDefaults(t *testing.T) {
	mockRepo, _, svc := notificationServiceFixtures()

	userID := uuid.New()
	realmID := uuid.New()
	svc.groups = mockGroupsForMembership(t, userID, realmID, []uuid.UUID{uuid.New()})
	mockRepo.On("GetSettings", mock.Anything, userID).Return(&models.NotificationSettings{UserID: userID}, nil)

	reminders, err := svc.GetDeadlineReminders(context.Background(), userID, realmID)
	assert.NoError(t, err)
	assert.Equal(t, []int{2880, 1440, 360}, reminders)
}

func TestNotificationService_SaveDeadlineReminders_SanitizesAndPreserves(t *testing.T) {
	mockRepo, _, svc := notificationServiceFixtures()

	userID := uuid.New()
	realmID := uuid.New()
	svc.groups = mockGroupsForMembership(t, userID, realmID, []uuid.UUID{uuid.New()})
	settingsRaw := []byte(`{"enabled":false,"categories":[{"id":"category-1","newTask":true}],"groups":[]}`)
	mockRepo.On("GetSettings", mock.Anything, userID).Return(&models.NotificationSettings{UserID: userID, Settings: settingsRaw}, nil)
	mockRepo.On("SaveSettings", mock.Anything, nil, userID, mock.MatchedBy(func(raw json.RawMessage) bool {
		var payload struct {
			Enabled           bool            `json:"enabled"`
			Categories        json.RawMessage `json:"categories"`
			DeadlineReminders []int           `json:"deadlineReminders"`
		}
		assert.NoError(t, json.Unmarshal(raw, &payload))
		return payload.Enabled == false &&
			len(payload.Categories) > 0 &&
			assert.Equal(t, []int{2880}, payload.DeadlineReminders)
	})).Return(nil).Once()

	err := svc.SaveDeadlineReminders(context.Background(), userID, realmID, []int{2880, 0, -5, 2880})
	assert.NoError(t, err)
	mockRepo.AssertExpectations(t)
}

func TestNotificationService_SaveDeadlineReminders_DeniedForNonMember(t *testing.T) {
	_, mockRepo, svc := notificationServiceFixtures()

	userID := uuid.New()
	realmID := uuid.New()
	svc.groups = mockGroupsForMembership(t, userID, realmID, []uuid.UUID{})

	err := svc.SaveDeadlineReminders(context.Background(), userID, realmID, []int{60})
	assert.ErrorIs(t, err, models.ErrPermissionDenied)
	mockRepo.AssertNotCalled(t, "SaveSettings", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
}

func TestNotificationService_SaveSettingsPayload_PreservesDeadlineReminders(t *testing.T) {
	mockRepo, _, svc := notificationServiceFixtures()

	userID := uuid.New()
	settingsRaw, err := json.Marshal(&models.NotificationSettingsPayload{
		Enabled:           true,
		Categories:        []models.CategoryNotificationSetting{},
		Groups:            []models.GroupNotificationSetting{},
		DeadlineReminders: []int{60, 120},
	})
	require.NoError(t, err)
	mockRepo.On("GetSettings", mock.Anything, userID).Return(&models.NotificationSettings{UserID: userID, Settings: settingsRaw}, nil)
	mockRepo.On("SaveSettings", mock.Anything, nil, userID, mock.MatchedBy(func(raw json.RawMessage) bool {
		var payload models.NotificationSettingsPayload
		assert.NoError(t, json.Unmarshal(raw, &payload))
		return assert.Equal(t, []int{60, 120}, payload.DeadlineReminders) && payload.Enabled == true
	})).Return(nil).Once()

	payload := &models.NotificationSettingsPayload{
		Enabled:    true,
		Categories: []models.CategoryNotificationSetting{},
		Groups:     []models.GroupNotificationSetting{},
	}
	err = svc.SaveSettingsPayload(context.Background(), userID, payload)
	assert.NoError(t, err)
	mockRepo.AssertExpectations(t)
}

func mockGroupsForMembership(t *testing.T, userID, realmID uuid.UUID, groupIDs []uuid.UUID) *mocks.MockGroupsRepo {
	t.Helper()
	mockGroups := new(mocks.MockGroupsRepo)
	mockGroups.On("GetByID", mock.Anything, mock.Anything).Return(&models.Group{}, nil).Maybe()
	mockGroups.On("GetMemberGroups", mock.Anything, userID, &realmID).Return(groupIDs, nil).Once()
	return mockGroups
}

func TestNotificationService_NotifyReminderHigh_Success(t *testing.T) {
	mockRepo, mockNotifier, svc := notificationServiceFixtures()

	assigneeID := uuid.New()
	managerID := uuid.New()
	ticket := &models.Ticket{
		ID:       uuid.New(),
		Title:    "High priority task",
		Assignee: &models.UserShort{ID: assigneeID},
		Manager:  &models.UserShort{ID: managerID},
	}

	mockRepo.On("CanSendReminder", mock.Anything, ticket.ID, models.EventReminderHigh, reminderDedupInterval(3*time.Hour)).Return(true, nil).Once()
	expectDeliverAndPersist(mockRepo, mockNotifier, assigneeID)
	mockNotifier.AssertNotCalled(t, "Notify", mock.Anything, managerID, mock.Anything, mock.Anything)

	err := svc.NotifyReminderHigh(context.Background(), ticket, 3*time.Hour)

	require.NoError(t, err)
	mockRepo.AssertExpectations(t)
	mockNotifier.AssertExpectations(t)
}

func TestNotificationService_NotifyReminderHigh_AutoSubscribedManagerExcluded(t *testing.T) {
	assigneeID := uuid.New()
	managerID := uuid.New()
	// Менеджера авто-подписали на тикет при создании, но он не включал напоминания в настройках.
	mockRepo, mockNotifier, svc := notificationServiceFixtures(notificationFixtureSubs{ticketSubs: []uuid.UUID{managerID}})
	ticket := &models.Ticket{
		ID:       uuid.New(),
		Title:    "High priority task",
		Assignee: &models.UserShort{ID: assigneeID},
		Manager:  &models.UserShort{ID: managerID},
	}

	mockRepo.On("CanSendReminder", mock.Anything, ticket.ID, models.EventReminderHigh, reminderDedupInterval(3*time.Hour)).Return(true, nil).Once()
	expectDeliverAndPersist(mockRepo, mockNotifier, assigneeID)
	mockNotifier.AssertNotCalled(t, "Notify", mock.Anything, managerID, mock.Anything, mock.Anything)

	err := svc.NotifyReminderHigh(context.Background(), ticket, 3*time.Hour)

	require.NoError(t, err)
	// Напоминания не должны падать на общий GetByTicket: автоподписка не равна opt-in.
	mockSubs := svc.subscriptions.(*mocks.MockTicketSubscriptionOps)
	mockSubs.AssertNotCalled(t, "GetByTicket", mock.Anything, ticket.ID)
	mockRepo.AssertExpectations(t)
	mockNotifier.AssertExpectations(t)
}

func TestNotificationService_NotifyReminderHigh_ManagerOptedIn_Notified(t *testing.T) {
	assigneeID := uuid.New()
	managerID := uuid.New()
	categoryID := uuid.New()
	// Менеджер сам включил reminderHigh в матрице «категория × событие».
	mockRepo, mockNotifier, svc := notificationServiceFixtures(notificationFixtureSubs{eventSubs: []uuid.UUID{managerID}})
	ticket := &models.Ticket{
		ID:       uuid.New(),
		Title:    "High priority task",
		Assignee: &models.UserShort{ID: assigneeID},
		Manager:  &models.UserShort{ID: managerID},
		Category: &models.CategoryShort{ID: categoryID},
	}

	mockRepo.On("CanSendReminder", mock.Anything, ticket.ID, models.EventReminderHigh, reminderDedupInterval(3*time.Hour)).Return(true, nil).Once()
	expectDeliverAndPersist(mockRepo, mockNotifier, assigneeID, managerID)

	err := svc.NotifyReminderHigh(context.Background(), ticket, 3*time.Hour)

	require.NoError(t, err)
	mockSubs := svc.subscriptions.(*mocks.MockTicketSubscriptionOps)
	mockSubs.AssertCalled(t, "GetSubscribersByEvent", mock.Anything, ticket.ID, categoryID, models.EventFieldName(models.EventReminderHigh))
	mockRepo.AssertExpectations(t)
	mockNotifier.AssertExpectations(t)
}

func TestNotificationService_NotifyReminderHigh_CategorySubscribedManager_Notified(t *testing.T) {
	assigneeID := uuid.New()
	managerID := uuid.New()
	otherID := uuid.New()
	categoryID := uuid.New()
	// Подписка на саму категорию — тоже осознанный opt-in, менеджер получает напоминание.
	mockRepo, mockNotifier, svc := notificationServiceFixtures(notificationFixtureSubs{categorySubs: []uuid.UUID{managerID, otherID}})
	ticket := &models.Ticket{
		ID:       uuid.New(),
		Title:    "High priority task",
		Assignee: &models.UserShort{ID: assigneeID},
		Manager:  &models.UserShort{ID: managerID},
		Category: &models.CategoryShort{ID: categoryID},
	}

	mockRepo.On("CanSendReminder", mock.Anything, ticket.ID, models.EventReminderHigh, reminderDedupInterval(3*time.Hour)).Return(true, nil).Once()
	expectDeliverAndPersist(mockRepo, mockNotifier, assigneeID, managerID, otherID)

	err := svc.NotifyReminderHigh(context.Background(), ticket, 3*time.Hour)

	require.NoError(t, err)
	mockRepo.AssertCalled(t, "GetCategoryEventSubscribers", mock.Anything, categoryID, models.EventFieldName(models.EventReminderHigh))
	mockRepo.AssertExpectations(t)
	mockNotifier.AssertExpectations(t)
}

func TestNotificationService_NotifyReminderHigh_ManagerIsAssignee_Notified(t *testing.T) {
	mockRepo, mockNotifier, svc := notificationServiceFixtures()

	userID := uuid.New()
	ticket := &models.Ticket{
		ID:       uuid.New(),
		Title:    "High priority task",
		Assignee: &models.UserShort{ID: userID},
		Manager:  &models.UserShort{ID: userID},
	}

	mockRepo.On("CanSendReminder", mock.Anything, ticket.ID, models.EventReminderHigh, reminderDedupInterval(3*time.Hour)).Return(true, nil).Once()
	expectDeliverAndPersist(mockRepo, mockNotifier, userID)

	err := svc.NotifyReminderHigh(context.Background(), ticket, 3*time.Hour)

	require.NoError(t, err)
	mockRepo.AssertExpectations(t)
	mockNotifier.AssertExpectations(t)
}

func TestNotificationService_NotifyReminderHigh_NotYetTime(t *testing.T) {
	mockRepo, mockNotifier, svc := notificationServiceFixtures()

	ticket := &models.Ticket{
		ID:       uuid.New(),
		Title:    "High priority task",
		Assignee: &models.UserShort{ID: uuid.New()},
	}

	mockRepo.On("CanSendReminder", mock.Anything, ticket.ID, models.EventReminderHigh, reminderDedupInterval(3*time.Hour)).Return(false, nil).Once()

	err := svc.NotifyReminderHigh(context.Background(), ticket, 3*time.Hour)

	require.NoError(t, err)
	mockRepo.AssertNotCalled(t, "Create", mock.Anything, mock.Anything, mock.Anything)
	mockNotifier.AssertNotCalled(t, "Notify", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
}

func TestNotificationService_NotifyReminderUrgent_Success(t *testing.T) {
	mockRepo, mockNotifier, svc := notificationServiceFixtures()

	assigneeID := uuid.New()
	managerID := uuid.New()
	ticket := &models.Ticket{
		ID:       uuid.New(),
		Title:    "Urgent task",
		Assignee: &models.UserShort{ID: assigneeID},
		Manager:  &models.UserShort{ID: managerID},
	}

	mockRepo.On("CanSendReminder", mock.Anything, ticket.ID, models.EventReminderUrgent, reminderDedupInterval(time.Hour)).Return(true, nil).Once()
	expectDeliverAndPersist(mockRepo, mockNotifier, assigneeID)
	mockNotifier.AssertNotCalled(t, "Notify", mock.Anything, managerID, mock.Anything, mock.Anything)

	err := svc.NotifyReminderUrgent(context.Background(), ticket, time.Hour)

	require.NoError(t, err)
	mockRepo.AssertExpectations(t)
	mockNotifier.AssertExpectations(t)
}

func TestNotificationService_TicketCreated_NotifiesOwnerAndNotifiers(t *testing.T) {
	mockRepo, mockNotifier, svc := notificationServiceFixtures()

	actorID := uuid.New()
	ownerID := uuid.New()
	notifierID := uuid.New()
	ticket := &models.Ticket{
		ID:        uuid.New(),
		Title:     "Created ticket",
		Owner:     &models.UserShort{ID: ownerID},
		Notifiers: []models.UserShort{{ID: notifierID}},
	}

	expectDeliverAndPersist(mockRepo, mockNotifier, ownerID, notifierID)

	err := svc.TicketCreated(context.Background(), ticket, actorID)
	require.NoError(t, err)
	mockRepo.AssertExpectations(t)
	mockNotifier.AssertExpectations(t)
}

func TestNotificationService_TicketCreated_ActorExcludedFromOwnerAndNotifiers(t *testing.T) {
	mockRepo, mockNotifier, svc := notificationServiceFixtures()

	actorID := uuid.New()
	otherNotifierID := uuid.New()
	ticket := &models.Ticket{
		ID:        uuid.New(),
		Title:     "Created ticket",
		Owner:     &models.UserShort{ID: actorID},
		Notifiers: []models.UserShort{{ID: actorID}, {ID: otherNotifierID}},
	}

	expectDeliverAndPersist(mockRepo, mockNotifier, otherNotifierID)

	err := svc.TicketCreated(context.Background(), ticket, actorID)
	require.NoError(t, err)
	mockRepo.AssertExpectations(t)
	mockNotifier.AssertExpectations(t)
}

func TestNotificationService_TicketUpdated_StatusChange_NotifiesOwnerAndNotifiers(t *testing.T) {
	mockRepo, mockNotifier, svc := notificationServiceFixtures()

	actorID := uuid.New()
	ownerID := uuid.New()
	notifierID := uuid.New()
	ticket := &models.Ticket{
		ID:        uuid.New(),
		Title:     "Updated ticket",
		Owner:     &models.UserShort{ID: ownerID},
		Notifiers: []models.UserShort{{ID: notifierID}},
	}
	changes := []*models.FieldChange{{Tag: models.ActionStatusChanged, OldVal: "open", NewVal: "in_progress"}}

	expectDeliverAndPersist(mockRepo, mockNotifier, ownerID, notifierID)

	err := svc.TicketUpdated(context.Background(), ticket, actorID, changes)
	require.NoError(t, err)
	mockRepo.AssertExpectations(t)
	mockNotifier.AssertExpectations(t)
}

func TestNotificationService_TicketCommented_NotifiesOwnerAndNotifiers(t *testing.T) {
	mockRepo, mockNotifier, svc := notificationServiceFixtures()

	actorID := uuid.New()
	ownerID := uuid.New()
	notifierID := uuid.New()
	ticket := &models.Ticket{
		ID:        uuid.New(),
		Title:     "Comment ticket",
		Owner:     &models.UserShort{ID: ownerID},
		Notifiers: []models.UserShort{{ID: notifierID}},
	}

	expectDeliverAndPersist(mockRepo, mockNotifier, ownerID, notifierID)

	err := svc.TicketCommented(context.Background(), &models.NotificationCommentDTO{
		Ticket:      ticket,
		ActorID:     actorID,
		CommentText: "текст",
		AuthorLabel: "Автор",
	})
	require.NoError(t, err)
	mockRepo.AssertExpectations(t)
	mockNotifier.AssertExpectations(t)
}

func TestNotificationService_TicketCommented_InternalComment_NotifiesAssigneeOnly(t *testing.T) {
	mockRepo, mockNotifier, svc := notificationServiceFixtures()

	assigneeID := uuid.New()
	managerID := uuid.New()
	ticket := &models.Ticket{
		ID:        uuid.New(),
		Title:     "Internal comment ticket",
		Assignee:  &models.UserShort{ID: assigneeID},
		Owner:     &models.UserShort{ID: uuid.New()},
		Notifiers: []models.UserShort{{ID: uuid.New()}},
	}

	// Внутренний комментарий команда видит (исполняющий), заказчик и наблюдатели — нет.
	expectDeliverAndPersist(mockRepo, mockNotifier, assigneeID)

	err := svc.TicketCommented(context.Background(), &models.NotificationCommentDTO{
		Ticket:      ticket,
		ActorID:     managerID,
		CommentText: "внутренняя заметка",
		AuthorLabel: "Менеджер",
		IsInternal:  true,
	})
	require.NoError(t, err)
	mockRepo.AssertExpectations(t)
	mockNotifier.AssertExpectations(t)
}

func TestNotificationService_AttachmentAdded_NotifiesOwnerAndNotifiers(t *testing.T) {
	mockRepo, mockNotifier, svc := notificationServiceFixtures()

	actorID := uuid.New()
	ownerID := uuid.New()
	notifierID := uuid.New()
	ticket := &models.Ticket{
		ID:        uuid.New(),
		Title:     "Attachment ticket",
		Owner:     &models.UserShort{ID: ownerID},
		Notifiers: []models.UserShort{{ID: notifierID}},
	}

	expectDeliverAndPersist(mockRepo, mockNotifier, ownerID, notifierID)

	err := svc.AttachmentAdded(context.Background(), ticket, actorID)
	require.NoError(t, err)
	mockRepo.AssertExpectations(t)
	mockNotifier.AssertExpectations(t)
}

func TestNotificationService_TicketDeleted_NotifiesOwnerAndNotifiers(t *testing.T) {
	mockRepo, mockNotifier, svc := notificationServiceFixtures()

	ownerID := uuid.New()
	notifierID := uuid.New()
	categoryID := uuid.New()
	ticket := &models.Ticket{
		ID:        uuid.New(),
		Title:     "Deleted ticket",
		Owner:     &models.UserShort{ID: ownerID},
		Notifiers: []models.UserShort{{ID: notifierID}},
		Category:  &models.CategoryShort{ID: categoryID},
	}

	mockRepo.On("GetResponsibleByCategory", mock.Anything, categoryID).Return([]uuid.UUID{}, nil)
	expectDeliverAndPersist(mockRepo, mockNotifier, ownerID, notifierID)

	err := svc.TicketDeleted(context.Background(), ticket)
	require.NoError(t, err)
	mockRepo.AssertExpectations(t)
	mockNotifier.AssertExpectations(t)
}

func TestNotificationService_NotifyOverdue_DoesNotNotifyNotifiers(t *testing.T) {
	mockRepo, mockNotifier, svc := notificationServiceFixtures()

	assigneeID := uuid.New()
	notifierID := uuid.New()
	ticket := &models.Ticket{
		ID:        uuid.New(),
		Title:     "Overdue task",
		Assignee:  &models.UserShort{ID: assigneeID},
		Notifiers: []models.UserShort{{ID: notifierID}},
	}

	mockRepo.On("CanSendReminder", mock.Anything, ticket.ID, models.EventOverdue, reminderDedupInterval(3*time.Hour)).Return(true, nil).Once()
	mockRepo.On("LatestNotificationAt", mock.Anything, ticket.ID, string(models.NotificationTicketOverdue)).Return((*time.Time)(nil), nil).Once()
	expectDeliverAndPersist(mockRepo, mockNotifier, assigneeID)

	err := svc.NotifyOverdue(context.Background(), ticket, overdueTestRule())
	require.NoError(t, err)
	mockRepo.AssertExpectations(t)
	mockNotifier.AssertExpectations(t)
}

func TestNotificationService_NotifyReminderHigh_DoesNotNotifyNotifiers(t *testing.T) {
	mockRepo, mockNotifier, svc := notificationServiceFixtures()

	assigneeID := uuid.New()
	notifierID := uuid.New()
	ticket := &models.Ticket{
		ID:        uuid.New(),
		Title:     "High priority task",
		Assignee:  &models.UserShort{ID: assigneeID},
		Notifiers: []models.UserShort{{ID: notifierID}},
	}

	mockRepo.On("CanSendReminder", mock.Anything, ticket.ID, models.EventReminderHigh, reminderDedupInterval(3*time.Hour)).Return(true, nil).Once()
	expectDeliverAndPersist(mockRepo, mockNotifier, assigneeID)

	err := svc.NotifyReminderHigh(context.Background(), ticket, 3*time.Hour)
	require.NoError(t, err)
	mockRepo.AssertExpectations(t)
	mockNotifier.AssertExpectations(t)
}

// ticketRef уже печатает «№N»: DM собирает фразу целиком, поэтому в Body уходит
// только основная заявка — без повторного «№» и без стрелки «дубль → основная».
func TestNotificationService_NotifyDuplicate_Wording(t *testing.T) {
	tests := []struct {
		name      string
		linked    bool
		wantType  string
		wantTitle string
	}{
		{"связывание", true, string(models.NotificationDuplicateLinked), "Заявка №123 отмечена дублем заявки №456"},
		{"отвязка", false, string(models.NotificationDuplicateUnlinked), "Заявка №123 больше не дубль заявки №456"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockRepo, mockNotifier, svc := notificationServiceFixtures()

			dupNumber, primaryNumber := 123, 456
			actorID, recipient := uuid.New(), uuid.New()
			ticket := &models.Ticket{
				ID: uuid.New(), TicketNumber: &dupNumber, Title: "Дубль",
				Creator: models.UserShort{ID: actorID},
			}
			primary := &models.Ticket{
				ID: uuid.New(), TicketNumber: &primaryNumber, Title: "Основная",
				Creator: models.UserShort{ID: recipient},
			}

			var got *models.CreateNotificationDTO
			mockNotifier.On("Notify", mock.Anything, recipient, mock.Anything, mock.Anything).
				Run(func(args mock.Arguments) {
					dto := *args.Get(2).(*models.CreateNotificationDTO)
					got = &dto
				}).Return(true, nil).Once()
			mockRepo.On("Create", mock.Anything, nil, mock.Anything).Return(nil).Once()

			require.NoError(t, svc.NotifyDuplicate(context.Background(), ticket, primary, actorID, tt.linked))
			require.NotNil(t, got)
			require.Equal(t, tt.wantType, got.Type)
			require.Equal(t, tt.wantTitle, got.Title)
			require.Equal(t, "№456", got.Body)
			mockRepo.AssertExpectations(t)
			mockNotifier.AssertExpectations(t)
		})
	}
}

// Наблюдатели дубля получают событие связывания/отвязки наравне с автором и
// заказчиком. Актор уведомление о своём действии не получает, повторный id в
// списке не даёт повторной доставки.
func TestNotificationService_NotifyDuplicate_WatchersAreRecipients(t *testing.T) {
	for _, linked := range []bool{true, false} {
		name := "связывание"
		if !linked {
			name = "отвязка"
		}
		t.Run(name, func(t *testing.T) {
			mockRepo, mockNotifier, svc := notificationServiceFixtures()

			actorID, dupCreator, watcher, primaryCreator := uuid.New(), uuid.New(), uuid.New(), uuid.New()
			ticket := &models.Ticket{
				ID:        uuid.New(),
				Title:     "Дубль",
				Creator:   models.UserShort{ID: dupCreator},
				Notifiers: []models.UserShort{{ID: watcher}, {ID: dupCreator}},
			}
			primary := &models.Ticket{
				ID:      uuid.New(),
				Title:   "Основная",
				Creator: models.UserShort{ID: primaryCreator},
			}

			expectDeliverAndPersist(mockRepo, mockNotifier, dupCreator, watcher, primaryCreator)

			require.NoError(t, svc.NotifyDuplicate(context.Background(), ticket, primary, actorID, linked))
			mockNotifier.AssertNotCalled(t, "Notify", mock.Anything, actorID, mock.Anything, mock.Anything)
			mockRepo.AssertExpectations(t)
			mockNotifier.AssertExpectations(t)
		})
	}
}
