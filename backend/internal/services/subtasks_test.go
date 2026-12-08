package services

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/Alexander272/IssueTrack/backend/internal/access"
	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/services/mocks"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

func subtaskServiceFixtures() (*mocks.MockSubtasksRepo, *mocks.MockActivityLogService, *mocks.MockTicketAccessChecker, *SubtaskService) {
	mockRepo := new(mocks.MockSubtasksRepo)
	mockLogs := new(mocks.MockActivityLogService)
	mockAccess := new(mocks.MockTicketAccessChecker)

	svc := &SubtaskService{
		repo:         mockRepo,
		logs:         mockLogs,
		ticketAccess: mockAccess,
	}
	return mockRepo, mockLogs, mockAccess, svc
}

func TestSubtaskService_GetByTicketID_Success(t *testing.T) {
	mockRepo, _, mockAccess, svc := subtaskServiceFixtures()

	ticketID := uuid.New()
	actorID := uuid.New()
	expected := []*models.Subtask{
		{ID: uuid.New(), Title: "Subtask 1", TicketID: ticketID},
	}

	mockAccess.On("CheckAccess", mock.Anything, &models.AccessCheckDTO{TicketID: ticketID, UserID: actorID, Action: string(access.Read)}).Return(nil)
	mockRepo.On("GetByTicketID", mock.Anything, ticketID).Return(expected, nil)

	got, err := svc.GetByTicketID(context.Background(), ticketID, actorID)
	assert.NoError(t, err)
	assert.Equal(t, expected, got)
	mockAccess.AssertExpectations(t)
	mockRepo.AssertExpectations(t)
}

func TestSubtaskService_GetByTicketID_NoAccess(t *testing.T) {
	mockRepo, _, _, svc := subtaskServiceFixtures()
	svc.ticketAccess = nil

	_, err := svc.GetByTicketID(context.Background(), uuid.New(), uuid.New())
	assert.ErrorIs(t, err, models.ErrPermissionDenied)
	mockRepo.AssertNotCalled(t, "GetByTicketID")
}

func TestSubtaskService_GetByTicketID_AccessDenied(t *testing.T) {
	mockRepo, _, mockAccess, svc := subtaskServiceFixtures()

	ticketID := uuid.New()
	actorID := uuid.New()
	mockAccess.On("CheckAccess", mock.Anything, &models.AccessCheckDTO{TicketID: ticketID, UserID: actorID, Action: string(access.Read)}).Return(models.ErrPermissionDenied)

	_, err := svc.GetByTicketID(context.Background(), ticketID, actorID)
	assert.ErrorIs(t, err, models.ErrPermissionDenied)
	mockRepo.AssertNotCalled(t, "GetByTicketID")
}

func TestSubtaskService_GetByID_Success(t *testing.T) {
	mockRepo, _, mockAccess, svc := subtaskServiceFixtures()

	subtaskID := uuid.New()
	ticketID := uuid.New()
	actorID := uuid.New()
	req := &models.GetSubtaskDTO{ID: subtaskID}
	expected := &models.Subtask{ID: subtaskID, Title: "Subtask", TicketID: ticketID}

	mockRepo.On("GetByID", mock.Anything, req).Return(expected, nil)
	mockAccess.On("CheckAccess", mock.Anything, &models.AccessCheckDTO{TicketID: ticketID, UserID: actorID, Action: string(access.Read)}).Return(nil)

	got, err := svc.GetByID(context.Background(), req, actorID)
	assert.NoError(t, err)
	assert.Equal(t, expected, got)
}

func TestSubtaskService_GetByID_NoAccess(t *testing.T) {
	mockRepo, _, _, svc := subtaskServiceFixtures()
	svc.ticketAccess = nil

	subtaskID := uuid.New()
	mockRepo.On("GetByID", mock.Anything, &models.GetSubtaskDTO{ID: subtaskID}).Return(&models.Subtask{}, nil)

	_, err := svc.GetByID(context.Background(), &models.GetSubtaskDTO{ID: subtaskID}, uuid.New())
	assert.ErrorIs(t, err, models.ErrPermissionDenied)
}

func TestSubtaskService_Create_Success(t *testing.T) {
	mockRepo, mockLogs, mockAccess, svc := subtaskServiceFixtures()

	ticketID := uuid.New()
	actorID := uuid.New()
	dto := &models.SubtaskDTO{
		ID:       uuid.New(),
		TicketID: ticketID,
		Title:    "New Subtask",
		Actor:    &models.Actor{ID: actorID, Name: "test"},
	}

	mockAccess.On("CanCreateSubtask", mock.Anything, actorID, ticketID).Return(true, nil)
	mockRepo.On("Create", mock.Anything, nil, dto).Return(nil)
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil)

	err := svc.Create(context.Background(), nil, dto)
	assert.NoError(t, err)
	mockLogs.AssertExpectations(t)
}

func TestSubtaskService_Create_NoAccess(t *testing.T) {
	_, _, _, svc := subtaskServiceFixtures()
	svc.ticketAccess = nil

	err := svc.Create(context.Background(), nil, &models.SubtaskDTO{})
	assert.ErrorIs(t, err, models.ErrPermissionDenied)
}

func TestSubtaskService_CreateSeveral_Success(t *testing.T) {
	mockRepo, mockLogs, mockAccess, svc := subtaskServiceFixtures()

	ticketID := uuid.New()
	actorID := uuid.New()
	dtos := []*models.SubtaskDTO{
		{ID: uuid.New(), TicketID: ticketID, Title: "S1", Actor: &models.Actor{ID: actorID, Name: "test"}},
		{ID: uuid.New(), TicketID: ticketID, Title: "S2", Actor: &models.Actor{ID: actorID, Name: "test"}},
	}

	mockAccess.On("CanCreateSubtask", mock.Anything, actorID, ticketID).Return(true, nil)
	mockRepo.On("CreateSeveral", mock.Anything, nil, dtos).Return(nil)
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil)

	err := svc.CreateSeveral(context.Background(), nil, dtos)
	assert.NoError(t, err)
}

func TestSubtaskService_CreateSeveral_NoAccess(t *testing.T) {
	_, _, _, svc := subtaskServiceFixtures()
	svc.ticketAccess = nil

	err := svc.CreateSeveral(context.Background(), nil, []*models.SubtaskDTO{{}})
	assert.ErrorIs(t, err, models.ErrPermissionDenied)
}

func TestSubtaskService_CreateSeveral_EmptyList(t *testing.T) {
	mockRepo, mockLogs, mockAccess, svc := subtaskServiceFixtures()

	mockRepo.On("CreateSeveral", mock.Anything, nil, []*models.SubtaskDTO{}).Return(nil)
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil)

	err := svc.CreateSeveral(context.Background(), nil, []*models.SubtaskDTO{})
	assert.NoError(t, err)
	mockAccess.AssertNotCalled(t, "CheckWorkAccess")
}

func TestSubtaskService_Update_Success(t *testing.T) {
	mockRepo, mockLogs, mockAccess, svc := subtaskServiceFixtures()

	subtaskID := uuid.New()
	ticketID := uuid.New()
	actorID := uuid.New()
	dto := &models.SubtaskDTO{
		ID:       subtaskID,
		TicketID: ticketID,
		Title:    "Updated",
		Status:   "done",
		Actor:    &models.Actor{ID: actorID, Name: "test"},
		Provided: map[string]bool{"title": true, "status": true},
	}
	old := &models.Subtask{
		ID: subtaskID, TicketID: ticketID, Title: "Original", Status: "open",
	}

	mockRepo.On("GetByID", mock.Anything, &models.GetSubtaskDTO{ID: subtaskID}).Return(old, nil)
	mockAccess.On("CheckWorkAccess", mock.Anything, &models.AccessCheckDTO{TicketID: ticketID, UserID: actorID}).Return(nil)
	mockAccess.On("CanEditSubtask", mock.Anything, actorID, old).Return(true, nil)
	mockRepo.On("Update", mock.Anything, nil, dto).Return(nil)
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil)

	err := svc.Update(context.Background(), nil, dto)

	assert.NoError(t, err)
	mockAccess.AssertExpectations(t)
	mockRepo.AssertExpectations(t)
	mockLogs.AssertExpectations(t)
}

func TestSubtaskService_Update_NoChanges(t *testing.T) {
	mockRepo, mockLogs, mockAccess, svc := subtaskServiceFixtures()

	subtaskID := uuid.New()
	ticketID := uuid.New()
	actorID := uuid.New()
	dto := &models.SubtaskDTO{
		ID:       subtaskID,
		TicketID: ticketID,
		Title:    "Same",
		Status:   "open",
		Actor:    &models.Actor{ID: actorID, Name: "test"},
		Provided: map[string]bool{"title": true, "status": true},
	}
	old := &models.Subtask{
		ID: subtaskID, TicketID: ticketID, Title: "Same", Status: "open",
	}

	mockRepo.On("GetByID", mock.Anything, &models.GetSubtaskDTO{ID: subtaskID}).Return(old, nil)
	mockAccess.On("CheckWorkAccess", mock.Anything, &models.AccessCheckDTO{TicketID: ticketID, UserID: actorID}).Return(nil)
	mockAccess.On("CanEditSubtask", mock.Anything, actorID, old).Return(true, nil)
	mockRepo.On("Update", mock.Anything, nil, dto).Return(nil)

	err := svc.Update(context.Background(), nil, dto)

	assert.NoError(t, err)
	mockLogs.AssertNotCalled(t, "Create")
	mockRepo.AssertNotCalled(t, "Update")
}

func TestSubtaskService_Delete_Success(t *testing.T) {
	mockRepo, mockLogs, mockAccess, svc := subtaskServiceFixtures()

	subtaskID := uuid.New()
	ticketID := uuid.New()
	actorID := uuid.New()
	dto := &models.DelSubtaskDTO{ID: subtaskID, Actor: &models.Actor{ID: actorID, Name: "test"}}
	old := &models.Subtask{
		ID: subtaskID, TicketID: ticketID, Title: "To Delete", Status: "open", Priority: models.PriorityMedium,
	}

	mockRepo.On("GetByID", mock.Anything, &models.GetSubtaskDTO{ID: subtaskID}).Return(old, nil)
	mockAccess.On("CheckWorkAccess", mock.Anything, &models.AccessCheckDTO{TicketID: ticketID, UserID: actorID}).Return(nil)
	mockAccess.On("CheckAccess", mock.Anything, &models.AccessCheckDTO{TicketID: ticketID, UserID: actorID, Action: string(access.Delete)}).Return(nil)
	mockRepo.On("Delete", mock.Anything, nil, dto).Return(nil)
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil)

	err := svc.Delete(context.Background(), nil, dto)
	assert.NoError(t, err)
	mockAccess.AssertExpectations(t)
	mockRepo.AssertExpectations(t)
}

func TestSubtaskService_CreateManyOnCreate_Defaults(t *testing.T) {
	mockRepo, mockLogs, _, svc := subtaskServiceFixtures()

	actor := &models.Actor{ID: uuid.New(), Name: "test"}
	ticketID := uuid.New()
	dto := []*models.SubtaskDTO{
		{TicketID: ticketID, Title: "S1", Actor: actor},
		{TicketID: ticketID, Title: "S2", SortOrder: 5, Actor: actor},
	}

	mockRepo.On("CreateSeveral", mock.Anything, nil, mock.Anything).Return(nil)
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil)

	err := svc.CreateManyOnCreate(context.Background(), nil, dto)

	assert.NoError(t, err)
	assert.Equal(t, models.StatusOpen, dto[0].Status)
	assert.Equal(t, models.PriorityMedium, dto[0].Priority)
	assert.Equal(t, 0, dto[0].SortOrder)
	assert.Equal(t, models.PriorityMedium, dto[1].Priority)
	assert.Equal(t, 5, dto[1].SortOrder)
	mockRepo.AssertCalled(t, "CreateSeveral", mock.Anything, nil, mock.Anything)
	mockLogs.AssertCalled(t, "Create", mock.Anything, nil, mock.Anything)
}

func TestSubtaskService_CreateManyOnCreate_Empty(t *testing.T) {
	mockRepo, mockLogs, _, svc := subtaskServiceFixtures()

	err := svc.CreateManyOnCreate(context.Background(), nil, nil)

	assert.NoError(t, err)
	mockRepo.AssertNotCalled(t, "CreateSeveral", mock.Anything, mock.Anything, mock.Anything)
	mockLogs.AssertNotCalled(t, "Create", mock.Anything, mock.Anything, mock.Anything)
}

// TestSubtaskService_Update_LogValues_AssigneeName — снапшот журнала подзадачи
// пишет ФИО исполнителя (старого и нового) вместо id.
func TestSubtaskService_Update_LogValues_AssigneeName(t *testing.T) {
	mockRepo, mockLogs, mockAccess, svc := subtaskServiceFixtures()
	mockUsers := new(mocks.MockUserService)
	svc.users = mockUsers

	subtaskID := uuid.New()
	ticketID := uuid.New()
	actorID := uuid.New()
	oldAssigneeID := uuid.New()
	newAssigneeID := uuid.New()
	dto := &models.SubtaskDTO{
		ID:         subtaskID,
		TicketID:   ticketID,
		Title:      "Subtask",
		AssigneeID: &newAssigneeID,
		Actor:      &models.Actor{ID: actorID, Name: "test"},
		Provided:   map[string]bool{"assigneeId": true},
	}
	old := &models.Subtask{
		ID:       subtaskID,
		TicketID: ticketID,
		Title:    "Subtask",
		Assignee: &models.UserShort{ID: oldAssigneeID, FirstName: "Иван", LastName: "Иванов", Username: "iivanov"},
	}

	mockRepo.On("GetByID", mock.Anything, &models.GetSubtaskDTO{ID: subtaskID}).Return(old, nil)
	mockAccess.On("CheckWorkAccess", mock.Anything, &models.AccessCheckDTO{TicketID: ticketID, UserID: actorID}).Return(nil)
	mockAccess.On("CanEditSubtask", mock.Anything, actorID, old).Return(true, nil)
	mockUsers.On("GetByID", mock.Anything, newAssigneeID).
		Return(&models.UserData{ID: newAssigneeID, FirstName: "Пётр", LastName: "Петров", Username: "ppetrov"}, nil)
	mockRepo.On("Update", mock.Anything, nil, dto).Return(nil)
	mockLogs.On("Create", mock.Anything, nil, mock.Anything).Return(nil).Run(func(args mock.Arguments) {
		logs := args.Get(2).([]*models.ActivityLogDTO)
		if assert.Len(t, logs, 1) {
			var oldVals, newVals map[string]string
			if assert.NoError(t, json.Unmarshal(*logs[0].OldValues, &oldVals)) &&
				assert.NoError(t, json.Unmarshal(*logs[0].NewValues, &newVals)) {
				assert.Equal(t, "Иванов Иван (iivanov)", oldVals["assigned"], "старый исполнитель подзадачи — ФИО")
				assert.Equal(t, "Петров Пётр (ppetrov)", newVals["assigned"], "новый исполнитель подзадачи — ФИО")
			}
		}
	})

	err := svc.Update(context.Background(), nil, dto)
	assert.NoError(t, err)
	mockRepo.AssertExpectations(t)
	mockLogs.AssertExpectations(t)
}
