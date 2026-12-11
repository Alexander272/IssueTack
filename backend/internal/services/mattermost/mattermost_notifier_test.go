package mattermost

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/services/mocks"
	json "github.com/goccy/go-json"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

func mattermostNotifierServiceFixtures() (*mocks.MockMattermostRepo, *mocks.MockUserService, *mocks.MockMMSender, *mattermostNotifier) {
	return mattermostNotifierFixturesWithPolicy(true, nil)
}

// mattermostNotifierFixturesWithPolicy собирает нотификатор с заданным ответом
// Enforce на coarse ticket:read, которым решается показ веб-ссылки в DM.
func mattermostNotifierFixturesWithPolicy(allowed bool, enforceErr error) (*mocks.MockMattermostRepo, *mocks.MockUserService, *mocks.MockMMSender, *mattermostNotifier) {
	mockMMRepo := new(mocks.MockMattermostRepo)
	mockUsers := new(mocks.MockUserService)
	mockSender := new(mocks.MockMMSender)
	mockPolicies := new(mocks.MockAccessPolicies)
	mockPolicies.On("Enforce", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(allowed, enforceErr)

	svc := NewMattermostNotifier(mockMMRepo, mockUsers, mockSender, mockPolicies, "http://localhost:9000")
	return mockMMRepo, mockUsers, mockSender, svc
}

func mmTicket() *models.Ticket {
	realmID := uuid.New()
	num := 12
	return &models.Ticket{
		ID:           uuid.New(),
		Title:        "Тестовая заявка",
		TicketNumber: &num,
		RealmID:      &realmID,
	}
}

func TestMattermostNotifier_NoRealm_NoSend(t *testing.T) {
	_, _, mockSender, svc := mattermostNotifierServiceFixtures()

	ticket := &models.Ticket{ID: uuid.New(), Title: "Без реалма"}
	dto := &models.CreateNotificationDTO{Type: string(models.NotificationTicketCreated), Title: "Новая задача", Body: "Без реалма"}

	delivered, err := svc.Notify(context.Background(), uuid.New(), dto, ticket)
	assert.NoError(t, err)
	assert.False(t, delivered)
	mockSender.AssertNotCalled(t, "Send", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
}

func TestMattermostNotifier_InactiveRealm_NoSend(t *testing.T) {
	mockMMRepo, _, mockSender, svc := mattermostNotifierServiceFixtures()

	ticket := mmTicket()
	realmID := *ticket.RealmID
	mockMMRepo.On("GetByRealm", mock.Anything, realmID).Return(&models.RealmMattermost{RealmID: realmID, IsActive: false}, nil)

	delivered, err := svc.Notify(context.Background(), uuid.New(), &models.CreateNotificationDTO{}, ticket)
	assert.NoError(t, err)
	assert.False(t, delivered)
	mockSender.AssertNotCalled(t, "Send", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
}

func TestMattermostNotifier_NoMattermostUser_NoSend(t *testing.T) {
	mockMMRepo, mockUsers, mockSender, svc := mattermostNotifierServiceFixtures()

	userID := uuid.New()
	ticket := mmTicket()
	realmID := *ticket.RealmID
	mockMMRepo.On("GetByRealm", mock.Anything, realmID).Return(&models.RealmMattermost{RealmID: realmID, BotToken: "bt", BotUserID: "bb", IsActive: true}, nil)
	mockUsers.On("GetByID", mock.Anything, userID).Return(&models.UserData{ID: userID, MattermostID: nil}, nil)

	delivered, err := svc.Notify(context.Background(), userID, &models.CreateNotificationDTO{}, ticket)
	assert.NoError(t, err)
	assert.False(t, delivered)
	mockSender.AssertNotCalled(t, "Send", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
}

func TestMattermostNotifier_SendsCreatedDM(t *testing.T) {
	mockMMRepo, mockUsers, mockSender, svc := mattermostNotifierServiceFixtures()

	userID := uuid.New()
	mmID := "mm-user-1"
	ticket := mmTicket()
	realmID := *ticket.RealmID
	dto := &models.CreateNotificationDTO{
		Type:  string(models.NotificationTicketCreated),
		Title: "Новая задача",
		Body:  "Тестовая заявка",
	}

	mockMMRepo.On("GetByRealm", mock.Anything, realmID).Return(&models.RealmMattermost{RealmID: realmID, BotToken: "bt", BotUserID: "bb", IsActive: true}, nil)
	mockUsers.On("GetByID", mock.Anything, userID).Return(&models.UserData{ID: userID, MattermostID: &mmID}, nil)
	mockSender.On("Send", "bt", "bb", mmID, mock.MatchedBy(func(msg string) bool {
		return assert.Contains(t, msg, "**Новая задача №12: Тестовая заявка**") &&
			assert.Contains(t, msg, "http://localhost:9000/tasks/"+ticket.ID.String()) &&
			assert.Contains(t, msg, "[Открыть](/plug/issuetrack/ticket/"+ticket.ID.String()+")")
	})).Return(nil).Once()

	delivered, err := svc.Notify(context.Background(), userID, dto, ticket)
	assert.NoError(t, err)
	assert.True(t, delivered)
	mockSender.AssertExpectations(t)
}

// Напоминания по приоритету набраны в две строки: жирный заголовок отдельной
// строкой, номер и тема заявки — под ним (без ведущего пробела у номера).
func TestMattermostNotifier_SendsReminderDM_HeaderOnOwnLine(t *testing.T) {
	cases := []struct {
		name   string
		ntype  models.NotificationType
		header string
		title  string
	}{
		{"high", models.NotificationTicketReminderHigh, "**Важная задача**", "Важная задача"},
		{"urgent", models.NotificationTicketReminderUrgent, "**Срочная задача!**", "Срочная задача!"},
		{"custom title", models.NotificationTicketReminderHigh, "**Своё напоминание**", "Своё напоминание"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mockMMRepo, mockUsers, mockSender, svc := mattermostNotifierServiceFixtures()

			userID := uuid.New()
			mmID := "mm-user-reminders"
			ticket := mmTicket()
			realmID := *ticket.RealmID
			dto := &models.CreateNotificationDTO{
				Type:  string(tc.ntype),
				Title: tc.title,
				Body:  "Тестовая заявка",
			}

			mockMMRepo.On("GetByRealm", mock.Anything, realmID).Return(&models.RealmMattermost{RealmID: realmID, BotToken: "bt", BotUserID: "bb", IsActive: true}, nil)
			mockUsers.On("GetByID", mock.Anything, userID).Return(&models.UserData{ID: userID, MattermostID: &mmID}, nil)
			mockSender.On("Send", "bt", "bb", mmID, mock.MatchedBy(func(msg string) bool {
				return assert.Contains(t, msg, tc.header+"\n№12: Тестовая заявка") &&
					assert.NotContains(t, msg, tc.header+" №12") &&
					assert.Contains(t, msg, "[Открыть](/plug/issuetrack/ticket/"+ticket.ID.String()+")")
			})).Return(nil).Once()

			delivered, err := svc.Notify(context.Background(), userID, dto, ticket)
			assert.NoError(t, err)
			assert.True(t, delivered)
			mockSender.AssertExpectations(t)
		})
	}
}

// Фраза о дубле самодостаточна: номер основной заявки идёт сразу после действия,
// без двоеточия и без старой стрелки «№N → №M».
func TestMattermostNotifier_SendsDuplicateDM_Wording(t *testing.T) {
	tests := []struct {
		name  string
		ntype models.NotificationType
		want  string
	}{
		{"связывание", models.NotificationDuplicateLinked, "**Заявка №12 отмечена дублем заявки №456**"},
		{"отвязка", models.NotificationDuplicateUnlinked, "**Заявка №12 больше не дубль заявки №456**"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockMMRepo, mockUsers, mockSender, svc := mattermostNotifierServiceFixtures()

			userID := uuid.New()
			mmID := "mm-user-duplicate"
			ticket := mmTicket()
			realmID := *ticket.RealmID
			dto := &models.CreateNotificationDTO{
				Type:  string(tt.ntype),
				Title: tt.want,
				Body:  "№456",
			}

			mockMMRepo.On("GetByRealm", mock.Anything, realmID).Return(&models.RealmMattermost{RealmID: realmID, BotToken: "bt", BotUserID: "bb", IsActive: true}, nil)
			mockUsers.On("GetByID", mock.Anything, userID).Return(&models.UserData{ID: userID, MattermostID: &mmID}, nil)
			var sent string
			mockSender.On("Send", "bt", "bb", mmID, mock.Anything).Run(func(args mock.Arguments) {
				sent = args.String(3)
			}).Return(nil).Once()

			delivered, err := svc.Notify(context.Background(), userID, dto, ticket)
			assert.NoError(t, err)
			assert.True(t, delivered)
			assert.Contains(t, sent, tt.want)
			assert.NotContains(t, sent, "→")
			assert.Contains(t, sent, "[Открыть](/plug/issuetrack/ticket/"+ticket.ID.String()+")")
			mockSender.AssertExpectations(t)
		})
	}
}

func TestMattermostNotifier_UpdatedDM_TakenFromFormerAssignee(t *testing.T) {
	mockMMRepo, mockUsers, mockSender, svc := mattermostNotifierServiceFixtures()

	formerAssigneeID := uuid.New()
	newAssigneeID := uuid.New()
	mmID := "mm-former"
	ticket := mmTicket()
	ticket.Assignee = &models.UserShort{ID: newAssigneeID, LastName: "Сидоров", FirstName: "Пётр"}
	realmID := *ticket.RealmID

	changesData, err := json.Marshal([]*models.FieldChange{
		{Tag: models.ActionStatusChanged, OldVal: "open", NewVal: "in_progress"},
		{Tag: models.ActionAssignChanged, OldVal: formerAssigneeID.String(), NewVal: newAssigneeID.String()},
	})
	assert.NoError(t, err)
	data, err := json.Marshal(map[string]any{
		"ticket_id": ticket.ID.String(),
		"title":     ticket.Title,
		"changes":   string(changesData),
	})
	assert.NoError(t, err)
	dto := &models.CreateNotificationDTO{
		Type:  string(models.NotificationTicketUpdated),
		Title: "Задача обновлена",
		Body:  "Тестовая заявка",
		Data:  data,
	}

	mockMMRepo.On("GetByRealm", mock.Anything, realmID).Return(&models.RealmMattermost{RealmID: realmID, BotToken: "bt", BotUserID: "bb", IsActive: true}, nil)
	mockUsers.On("GetByID", mock.Anything, formerAssigneeID).Return(&models.UserData{ID: formerAssigneeID, MattermostID: &mmID}, nil)
	mockUsers.On("GetByID", mock.Anything, newAssigneeID).Return(&models.UserData{ID: newAssigneeID, LastName: "Сидоров", FirstName: "Пётр", Username: "sidorov"}, nil)

	var sent string
	mockSender.On("Send", "bt", "bb", mmID, mock.Anything).Run(func(args mock.Arguments) {
		sent = args.String(3)
	}).Return(nil).Once()

	delivered, err := svc.Notify(context.Background(), formerAssigneeID, dto, ticket)
	assert.NoError(t, err)
	assert.True(t, delivered)
	assert.Contains(t, sent, "Сидоров Пётр забрал(а) в работу вашу задачу «№12 Тестовая заявка».")
	assert.NotContains(t, sent, "**Задача №12 обновлена")
	assert.Contains(t, sent, "[Открыть](/plug/issuetrack/ticket/"+ticket.ID.String()+")")
	mockSender.AssertExpectations(t)
}

func TestMattermostNotifier_UpdatedDM_ReassignedFromFormerAssignee_WithoutTake(t *testing.T) {
	mockMMRepo, mockUsers, mockSender, svc := mattermostNotifierServiceFixtures()

	formerAssigneeID := uuid.New()
	newAssigneeID := uuid.New()
	mmID := "mm-former2"
	ticket := mmTicket()
	ticket.Assignee = &models.UserShort{ID: newAssigneeID, LastName: "Иванов", FirstName: "Иван"}
	realmID := *ticket.RealmID

	changesData, err := json.Marshal([]*models.FieldChange{
		{Tag: models.ActionAssignChanged, OldVal: formerAssigneeID.String(), NewVal: newAssigneeID.String()},
	})
	assert.NoError(t, err)
	data, err := json.Marshal(map[string]any{
		"ticket_id": ticket.ID.String(),
		"title":     ticket.Title,
		"changes":   string(changesData),
	})
	assert.NoError(t, err)
	dto := &models.CreateNotificationDTO{
		Type:  string(models.NotificationTicketUpdated),
		Title: "Задача обновлена",
		Body:  "Тестовая заявка",
		Data:  data,
	}

	mockMMRepo.On("GetByRealm", mock.Anything, realmID).Return(&models.RealmMattermost{RealmID: realmID, BotToken: "bt", BotUserID: "bb", IsActive: true}, nil)
	mockUsers.On("GetByID", mock.Anything, formerAssigneeID).Return(&models.UserData{ID: formerAssigneeID, MattermostID: &mmID}, nil)
	mockUsers.On("GetByID", mock.Anything, newAssigneeID).Return(&models.UserData{ID: newAssigneeID, LastName: "Иванов", FirstName: "Иван", Username: "ivanov"}, nil)

	var sent string
	mockSender.On("Send", "bt", "bb", mmID, mock.Anything).Run(func(args mock.Arguments) {
		sent = args.String(3)
	}).Return(nil).Once()

	delivered, err := svc.Notify(context.Background(), formerAssigneeID, dto, ticket)
	assert.NoError(t, err)
	assert.True(t, delivered)
	assert.Contains(t, sent, "Иванов Иван стал(а) исполнителем по вашей задаче «№12 Тестовая заявка».")
	assert.NotContains(t, sent, "забрал(а) в работу")
	mockSender.AssertExpectations(t)
}

func TestMattermostNotifier_SendsUpdatedDMWithChanges(t *testing.T) {
	mockMMRepo, mockUsers, mockSender, svc := mattermostNotifierServiceFixtures()

	userID := uuid.New()
	mmID := "mm-user-2"
	ticket := mmTicket()
	realmID := *ticket.RealmID
	changesData, err := json.Marshal([]*models.FieldChange{
		{Tag: models.ActionStatusChanged, OldVal: "open", NewVal: "in_progress"},
		{Tag: models.ActionPriorityChanged, OldVal: "none", NewVal: "high"},
	})
	assert.NoError(t, err)
	data, err := json.Marshal(map[string]any{
		"ticket_id": ticket.ID.String(),
		"title":     ticket.Title,
		"changes":   string(changesData),
	})
	assert.NoError(t, err)
	dto := &models.CreateNotificationDTO{
		Type:  string(models.NotificationTicketUpdated),
		Title: "Задача обновлена",
		Body:  "Тестовая заявка",
		Data:  data,
	}

	mockMMRepo.On("GetByRealm", mock.Anything, realmID).Return(&models.RealmMattermost{RealmID: realmID, BotToken: "bt", BotUserID: "bb", IsActive: true}, nil)
	mockUsers.On("GetByID", mock.Anything, userID).Return(&models.UserData{ID: userID, MattermostID: &mmID}, nil)
	mockSender.On("Send", "bt", "bb", mmID, mock.MatchedBy(func(msg string) bool {
		return assert.Contains(t, msg, "**Задача №12 обновлена: Тестовая заявка**") &&
			assert.Contains(t, msg, "• Статус: Новая → В работе") &&
			assert.Contains(t, msg, "• Приоритет: — → Высокий") &&
			// Ветка format с action != "" тоже содержит обе ссылки.
			assert.Contains(t, msg, "[Открыть](/plug/issuetrack/ticket/"+ticket.ID.String()+")")
	})).Return(nil).Once()

	delivered, err := svc.Notify(context.Background(), userID, dto, ticket)
	assert.NoError(t, err)
	assert.True(t, delivered)
	mockSender.AssertExpectations(t)
}

func TestMattermostNotifier_SendsOverdueDMWithDeadline(t *testing.T) {
	mockMMRepo, mockUsers, mockSender, svc := mattermostNotifierServiceFixtures()

	userID := uuid.New()
	mmID := "mm-user-overdue"
	dueDate := time.Date(2026, 9, 2, 12, 0, 0, 0, time.UTC)
	ticket := mmTicket()
	ticket.DueDate = &dueDate
	realmID := *ticket.RealmID
	dto := &models.CreateNotificationDTO{
		Type:  string(models.NotificationTicketOverdue),
		Title: models.OverdueReminderDefaultTitle,
		Body:  "Тестовая заявка",
	}

	mockMMRepo.On("GetByRealm", mock.Anything, realmID).Return(&models.RealmMattermost{RealmID: realmID, BotToken: "bt", BotUserID: "bb", IsActive: true}, nil)
	mockUsers.On("GetByID", mock.Anything, userID).Return(&models.UserData{ID: userID, MattermostID: &mmID}, nil)
	mockSender.On("Send", "bt", "bb", mmID, mock.MatchedBy(func(msg string) bool {
		return assert.Contains(t, msg, "**Напоминание о просроченной задаче**\n№12: Тестовая заявка") &&
			assert.NotContains(t, msg, "**Задача №12 просрочена") &&
			assert.Contains(t, msg, "Дедлайн: 02.09.2026 12:00 (просрочена на ") &&
			assert.Contains(t, msg, "http://localhost:9000/tasks/"+ticket.ID.String())
	})).Return(nil).Once()

	delivered, err := svc.Notify(context.Background(), userID, dto, ticket)
	assert.NoError(t, err)
	assert.True(t, delivered)
	mockSender.AssertExpectations(t)
}

func TestMattermostNotifier_SendsOverdueDigestDM(t *testing.T) {
	mockMMRepo, mockUsers, mockSender, svc := mattermostNotifierServiceFixtures()

	userID := uuid.New()
	mmID := "mm-user-digest"
	ticket := mmTicket()
	realmID := *ticket.RealmID
	due := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	num := 12
	digestData := fmt.Sprintf(`{"digest":[{"ticket_id":%q,"number":%d,"title":"Первая задача","due_date":%q},{"ticket_id":%q,"title":"Вторая задача","due_date":%q}],"count":5}`,
		ticket.ID.String(), num, due.Format(time.RFC3339), ticket.ID.String(), due.Format(time.RFC3339))
	dto := &models.CreateNotificationDTO{
		Type:  string(models.NotificationTicketOverdue),
		Title: models.OverdueReminderDefaultTitle,
		Data:  json.RawMessage(digestData),
	}

	mockMMRepo.On("GetByRealm", mock.Anything, realmID).Return(&models.RealmMattermost{RealmID: realmID, BotToken: "bt", BotUserID: "bb", IsActive: true}, nil)
	mockUsers.On("GetByID", mock.Anything, userID).Return(&models.UserData{ID: userID, MattermostID: &mmID}, nil)
	mockSender.On("Send", "bt", "bb", mmID, mock.MatchedBy(func(msg string) bool {
		return assert.Contains(t, msg, "**Напоминание о просроченной задаче**\nПросрочено задач: 5\n") &&
			assert.Contains(t, msg, "- [№12](/plug/issuetrack/ticket/"+ticket.ID.String()+"): Первая задача (просрочена на ") &&
			assert.Contains(t, msg, "Вторая задача") &&
			assert.Contains(t, msg, "…и ещё 3")
	})).Return(nil).Once()

	delivered, err := svc.Notify(context.Background(), userID, dto, ticket)
	assert.NoError(t, err)
	assert.True(t, delivered)
	mockSender.AssertExpectations(t)
}

func TestMattermostNotifier_SendsActiveReminderDigestDM(t *testing.T) {
	mockMMRepo, mockUsers, mockSender, svc := mattermostNotifierServiceFixtures()

	userID := uuid.New()
	mmID := "mm-user-active-digest"
	ticket := mmTicket()
	realmID := *ticket.RealmID
	due := time.Now().Add(26 * time.Hour)
	num := 12
	digestData := fmt.Sprintf(`{"digest":[{"ticket_id":%q,"number":%d,"title":"Первая задача","due_date":%q},{"ticket_id":%q,"title":"Вторая задача"}],"count":4}`,
		ticket.ID.String(), num, due.Format(time.RFC3339), ticket.ID.String())
	dto := &models.CreateNotificationDTO{
		Type:  string(models.NotificationTicketReminderUrgent),
		Title: models.PriorityReminderTitle(models.PriorityUrgent),
		Data:  json.RawMessage(digestData),
	}

	mockMMRepo.On("GetByRealm", mock.Anything, realmID).Return(&models.RealmMattermost{RealmID: realmID, BotToken: "bt", BotUserID: "bb", IsActive: true}, nil)
	mockUsers.On("GetByID", mock.Anything, userID).Return(&models.UserData{ID: userID, MattermostID: &mmID}, nil)
	mockSender.On("Send", "bt", "bb", mmID, mock.MatchedBy(func(msg string) bool {
		return assert.Contains(t, msg, "**Срочная задача!**\nСрочных задач: 4\n") &&
			assert.Contains(t, msg, "- [№12](/plug/issuetrack/ticket/"+ticket.ID.String()+"): Первая задача (срок: ") &&
			assert.Contains(t, msg, "Вторая задача") &&
			assert.Contains(t, msg, "…и ещё 2")
	})).Return(nil).Once()

	delivered, err := svc.Notify(context.Background(), userID, dto, ticket)
	assert.NoError(t, err)
	assert.True(t, delivered)
	mockSender.AssertExpectations(t)
}

func TestMattermostNotifier_SendsDeadlineSoonDMWithDeadline(t *testing.T) {
	mockMMRepo, mockUsers, mockSender, svc := mattermostNotifierServiceFixtures()

	userID := uuid.New()
	mmID := "mm-user-soon"
	dueDate := time.Date(2026, 9, 5, 18, 0, 0, 0, time.UTC)
	ticket := mmTicket()
	ticket.DueDate = &dueDate
	realmID := *ticket.RealmID
	dto := &models.CreateNotificationDTO{
		Type:  string(models.NotificationDeadlineSoon),
		Title: "Скоро срок",
		Body:  "Тестовая заявка",
	}

	mockMMRepo.On("GetByRealm", mock.Anything, realmID).Return(&models.RealmMattermost{RealmID: realmID, BotToken: "bt", BotUserID: "bb", IsActive: true}, nil)
	mockUsers.On("GetByID", mock.Anything, userID).Return(&models.UserData{ID: userID, MattermostID: &mmID}, nil)
	mockSender.On("Send", "bt", "bb", mmID, mock.MatchedBy(func(msg string) bool {
		return assert.Contains(t, msg, "**Скоро срок №12: Тестовая заявка**") &&
			assert.Contains(t, msg, "Дедлайн: 05.09.2026 18:00") &&
			assert.Contains(t, msg, "http://localhost:9000/tasks/"+ticket.ID.String())
	})).Return(nil).Once()

	delivered, err := svc.Notify(context.Background(), userID, dto, ticket)
	assert.NoError(t, err)
	assert.True(t, delivered)
	mockSender.AssertExpectations(t)
}

func TestMattermostNotifier_SendError_Returned(t *testing.T) {
	mockMMRepo, mockUsers, mockSender, svc := mattermostNotifierServiceFixtures()

	userID := uuid.New()
	mmID := "mm-user-3"
	ticket := mmTicket()
	realmID := *ticket.RealmID

	mockMMRepo.On("GetByRealm", mock.Anything, realmID).Return(&models.RealmMattermost{RealmID: realmID, BotToken: "bt", BotUserID: "bb", IsActive: true}, nil)
	mockUsers.On("GetByID", mock.Anything, userID).Return(&models.UserData{ID: userID, MattermostID: &mmID}, nil)
	mockSender.On("Send", "bt", "bb", mmID, mock.Anything).Return(assert.AnError).Once()

	delivered, err := svc.Notify(context.Background(), userID, &models.CreateNotificationDTO{}, ticket)
	assert.Error(t, err)
	assert.False(t, delivered)
	mockSender.AssertExpectations(t)
}

func TestMattermostNotifier_Name(t *testing.T) {
	_, _, _, svc := mattermostNotifierServiceFixtures()
	assert.Equal(t, "mattermost", svc.Name())
}

// Проверка гейта веб-ссылки: маршрут /tasks/:id закрыт Casbin-мидлваром
// ticket:read, поэтому ссылка на веб включается только получателю с этим правом.
// Plugin-ссылка не гейтится — её маршрут закрыт SourceGuard/PluginTokenGuard,
// а доступ к заявке решается на уровне сервиса по атрибутам.
func TestMattermostNotifier_Links_WebLinkGatedByTicketRead(t *testing.T) {
	tests := []struct {
		name        string
		allowed     bool
		enforceErr  error
		wantWebLink bool
	}{
		{"есть ticket:read — веб-ссылка есть", true, nil, true},
		{"нет ticket:read — только ссылка плагина", false, nil, false},
		{"ошибка проверки — только ссылка плагина, DM доставлен", false, assert.AnError, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockMMRepo, mockUsers, mockSender, svc := mattermostNotifierFixturesWithPolicy(tt.allowed, tt.enforceErr)

			userID := uuid.New()
			mmID := "mm-user-links"
			ticket := mmTicket()
			realmID := *ticket.RealmID
			dto := &models.CreateNotificationDTO{
				Type:  string(models.NotificationTicketCreated),
				Title: "Новая задача",
				Body:  "Тестовая заявка",
			}

			mockMMRepo.On("GetByRealm", mock.Anything, realmID).Return(&models.RealmMattermost{RealmID: realmID, BotToken: "bt", BotUserID: "bb", IsActive: true}, nil)
			mockUsers.On("GetByID", mock.Anything, userID).Return(&models.UserData{ID: userID, MattermostID: &mmID}, nil)

			var sent string
			mockSender.On("Send", "bt", "bb", mmID, mock.Anything).Run(func(args mock.Arguments) {
				sent = args.String(3)
			}).Return(nil).Once()

			delivered, err := svc.Notify(context.Background(), userID, dto, ticket)
			assert.NoError(t, err)
			assert.True(t, delivered)

			webLink := "Открыть в браузере: http://localhost:9000/tasks/" + ticket.ID.String()
			pluginLink := "[Открыть](/plug/issuetrack/ticket/" + ticket.ID.String() + ")"
			if tt.wantWebLink {
				assert.Contains(t, sent, webLink)
			} else {
				assert.NotContains(t, sent, "Открыть в браузере")
				assert.NotContains(t, sent, "http://localhost:9000/tasks/")
			}
			assert.Contains(t, sent, pluginLink)
			mockSender.AssertExpectations(t)
		})
	}
}

// Ветка события с действием («Задача … обновлена») использует тот же блок
// ссылок, что и обычные уведомления, — правило гейта проверяется и на ней.
func TestMattermostNotifier_Links_WebLinkGatedOnUpdatedEvent(t *testing.T) {
	mockMMRepo, mockUsers, mockSender, svc := mattermostNotifierFixturesWithPolicy(false, nil)

	userID := uuid.New()
	mmID := "mm-user-links-updated"
	ticket := mmTicket()
	realmID := *ticket.RealmID
	dto := &models.CreateNotificationDTO{
		Type:  string(models.NotificationTicketUpdated),
		Title: "Задача обновлена",
		Body:  "Тестовая заявка",
	}

	mockMMRepo.On("GetByRealm", mock.Anything, realmID).Return(&models.RealmMattermost{RealmID: realmID, BotToken: "bt", BotUserID: "bb", IsActive: true}, nil)
	mockUsers.On("GetByID", mock.Anything, userID).Return(&models.UserData{ID: userID, MattermostID: &mmID}, nil)

	var sent string
	mockSender.On("Send", "bt", "bb", mmID, mock.Anything).Run(func(args mock.Arguments) {
		sent = args.String(3)
	}).Return(nil).Once()

	delivered, err := svc.Notify(context.Background(), userID, dto, ticket)
	assert.NoError(t, err)
	assert.True(t, delivered)
	assert.Contains(t, sent, "**Задача №12 обновлена: Тестовая заявка**")
	assert.NotContains(t, sent, "Открыть в браузере")
	assert.Contains(t, sent, "[Открыть](/plug/issuetrack/ticket/"+ticket.ID.String()+")")
	mockSender.AssertExpectations(t)
}

// Домен проверки — realm тикета, а не realm из заголовка запроса: тикет грузится
// по id без realm-фильтра, поэтому сверять Enforce надо именно с ticket.RealmID.
func TestMattermostNotifier_Links_EnforceUsesTicketRealm(t *testing.T) {
	mockMMRepo, mockUsers, mockSender := new(mocks.MockMattermostRepo), new(mocks.MockUserService), new(mocks.MockMMSender)
	mockPolicies := new(mocks.MockAccessPolicies)
	svc := NewMattermostNotifier(mockMMRepo, mockUsers, mockSender, mockPolicies, "http://localhost:9000")

	userID := uuid.New()
	mmID := "mm-user-realm"
	ticket := mmTicket()
	realmID := *ticket.RealmID

	mockPolicies.On("Enforce", userID.String(), realmID.String(), "ticket", "read").Return(true, nil).Once()
	mockMMRepo.On("GetByRealm", mock.Anything, realmID).Return(&models.RealmMattermost{RealmID: realmID, BotToken: "bt", BotUserID: "bb", IsActive: true}, nil)
	mockUsers.On("GetByID", mock.Anything, userID).Return(&models.UserData{ID: userID, MattermostID: &mmID}, nil)

	var sent string
	mockSender.On("Send", "bt", "bb", mmID, mock.Anything).Run(func(args mock.Arguments) {
		sent = args.String(3)
	}).Return(nil).Once()

	delivered, err := svc.Notify(context.Background(), userID, &models.CreateNotificationDTO{
		Type: string(models.NotificationTicketCreated), Body: "Тестовая заявка",
	}, ticket)
	assert.NoError(t, err)
	assert.True(t, delivered)
	assert.Contains(t, sent, "Открыть в браузере: http://localhost:9000/tasks/"+ticket.ID.String())
	mockPolicies.AssertExpectations(t)
	mockSender.AssertExpectations(t)
}

// Без собранного AccessPolicies (nil) веб-ссылка не печатается, но DM всё
// равно доставляется — гейт не должен ломать доставку уведомления.
func TestMattermostNotifier_Links_NilPolicies_StillDelivers(t *testing.T) {
	mockMMRepo := new(mocks.MockMattermostRepo)
	mockUsers := new(mocks.MockUserService)
	mockSender := new(mocks.MockMMSender)
	svc := NewMattermostNotifier(mockMMRepo, mockUsers, mockSender, nil, "http://localhost:9000")

	userID := uuid.New()
	mmID := "mm-user-nil"
	ticket := mmTicket()
	realmID := *ticket.RealmID

	mockMMRepo.On("GetByRealm", mock.Anything, realmID).Return(&models.RealmMattermost{RealmID: realmID, BotToken: "bt", BotUserID: "bb", IsActive: true}, nil)
	mockUsers.On("GetByID", mock.Anything, userID).Return(&models.UserData{ID: userID, MattermostID: &mmID}, nil)

	var sent string
	mockSender.On("Send", "bt", "bb", mmID, mock.Anything).Run(func(args mock.Arguments) {
		sent = args.String(3)
	}).Return(nil).Once()

	delivered, err := svc.Notify(context.Background(), userID, &models.CreateNotificationDTO{
		Type: string(models.NotificationTicketCreated), Body: "Тестовая заявка",
	}, ticket)
	assert.NoError(t, err)
	assert.True(t, delivered)
	assert.NotContains(t, sent, "Открыть в браузере")
	assert.Contains(t, sent, "[Открыть](/plug/issuetrack/ticket/"+ticket.ID.String()+")")
	mockSender.AssertExpectations(t)
}

// Пользователю из Mattermost веб-ссылка не показывается даже при наличии
// coarse-права: учётной записи в Keycloak у него нет, в веб он не входит.
func TestMattermostNotifier_Links_MattermostSource_NoWebLink(t *testing.T) {
	mockMMRepo, mockUsers, mockSender := new(mocks.MockMattermostRepo), new(mocks.MockUserService), new(mocks.MockMMSender)
	mockPolicies := new(mocks.MockAccessPolicies)
	svc := NewMattermostNotifier(mockMMRepo, mockUsers, mockSender, mockPolicies, "http://localhost:9000")

	userID := uuid.New()
	mmID := "mm-user-src"
	ticket := mmTicket()
	realmID := *ticket.RealmID

	mockMMRepo.On("GetByRealm", mock.Anything, realmID).Return(&models.RealmMattermost{RealmID: realmID, BotToken: "bt", BotUserID: "bb", IsActive: true}, nil)
	mockUsers.On("GetByID", mock.Anything, userID).Return(&models.UserData{
		ID: userID, MattermostID: &mmID, Source: models.UserSourceMattermost,
	}, nil)

	var sent string
	mockSender.On("Send", "bt", "bb", mmID, mock.Anything).Run(func(args mock.Arguments) {
		sent = args.String(3)
	}).Return(nil).Once()

	delivered, err := svc.Notify(context.Background(), userID, &models.CreateNotificationDTO{
		Type: string(models.NotificationTicketCreated), Body: "Тестовая заявка",
	}, ticket)
	assert.NoError(t, err)
	assert.True(t, delivered)
	assert.NotContains(t, sent, "Открыть в браузере")
	assert.Contains(t, sent, "[Открыть](/plug/issuetrack/ticket/"+ticket.ID.String()+")")
	mockPolicies.AssertNotCalled(t, "Enforce", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	mockSender.AssertExpectations(t)
}

// При создании заявки DM дополняется строкой «Заказчик: <ФИО>» для того,
// кому задача предназначена.
func TestMattermostNotifier_SendsCreatedDM_WithOwner(t *testing.T) {
	mockMMRepo, mockUsers, mockSender, svc := mattermostNotifierServiceFixtures()

	userID := uuid.New()
	mmID := "mm-user-owner"
	ticket := mmTicket()
	ticket.Owner = &models.UserShort{LastName: "Петров", FirstName: "Иван", Username: "ivan"}
	realmID := *ticket.RealmID
	dto := &models.CreateNotificationDTO{
		Type:  string(models.NotificationTicketCreated),
		Title: "Новая задача",
		Body:  "Тестовая заявка",
	}

	mockMMRepo.On("GetByRealm", mock.Anything, realmID).Return(&models.RealmMattermost{RealmID: realmID, BotToken: "bt", BotUserID: "bb", IsActive: true}, nil)
	mockUsers.On("GetByID", mock.Anything, userID).Return(&models.UserData{ID: userID, MattermostID: &mmID}, nil)
	mockSender.On("Send", "bt", "bb", mmID, mock.MatchedBy(func(msg string) bool {
		return assert.Contains(t, msg, "**Новая задача №12: Тестовая заявка**") &&
			assert.Contains(t, msg, "Заказчик: Петров Иван")
	})).Return(nil).Once()

	delivered, err := svc.Notify(context.Background(), userID, dto, ticket)
	assert.NoError(t, err)
	assert.True(t, delivered)
	mockSender.AssertExpectations(t)
}

// Смена статуса + ожидаемый получатель MakeDM: только статус, только русские значения
func TestMattermostNotifier_SendsUpdatedDM_StatusRussianValues(t *testing.T) {
	mockMMRepo, mockUsers, mockSender, svc := mattermostNotifierServiceFixtures()

	userID := uuid.New()
	mmID := "mm-user-ru"
	ticket := mmTicket()
	realmID := *ticket.RealmID
	changesData, err := json.Marshal([]*models.FieldChange{
		{Tag: models.ActionStatusChanged, OldVal: "in_progress", NewVal: "resolved"},
		{Tag: models.ActionPriorityChanged, OldVal: "medium", NewVal: "urgent"},
	})
	assert.NoError(t, err)
	data, err := json.Marshal(map[string]any{
		"ticket_id": ticket.ID.String(),
		"title":     ticket.Title,
		"changes":   string(changesData),
	})
	assert.NoError(t, err)
	dto := &models.CreateNotificationDTO{
		Type: string(models.NotificationTicketUpdated),
		Body: "Тестовая заявка",
		Data: data,
	}

	mockMMRepo.On("GetByRealm", mock.Anything, realmID).Return(&models.RealmMattermost{RealmID: realmID, BotToken: "bt", BotUserID: "bb", IsActive: true}, nil)
	mockUsers.On("GetByID", mock.Anything, userID).Return(&models.UserData{ID: userID, MattermostID: &mmID}, nil)
	mockSender.On("Send", "bt", "bb", mmID, mock.MatchedBy(func(msg string) bool {
		return assert.Contains(t, msg, "• Статус: В работе → Решена") &&
			assert.Contains(t, msg, "• Приоритет: Средний → Срочный") &&
			assert.NotContains(t, msg, "in_progress") &&
			assert.NotContains(t, msg, "status_changed")
	})).Return(nil).Once()

	delivered, err := svc.Notify(context.Background(), userID, dto, ticket)
	assert.NoError(t, err)
	assert.True(t, delivered)
	mockSender.AssertExpectations(t)
}

// Передача заявки самому исполнителю: «Вам назначена задача.» без id исполнителей.
func TestMattermostNotifier_SendsUpdatedDM_AssignedToRecipient(t *testing.T) {
	mockMMRepo, mockUsers, mockSender, svc := mattermostNotifierServiceFixtures()

	userID := uuid.New()
	mmID := "mm-user-assigned"
	ticket := mmTicket()
	realmID := *ticket.RealmID
	changesData, err := json.Marshal([]*models.FieldChange{
		{Tag: models.ActionAssigned, OldVal: "none", NewVal: userID.String()},
	})
	assert.NoError(t, err)
	data, err := json.Marshal(map[string]any{
		"ticket_id": ticket.ID.String(),
		"title":     ticket.Title,
		"changes":   string(changesData),
	})
	assert.NoError(t, err)
	dto := &models.CreateNotificationDTO{
		Type: string(models.NotificationTicketUpdated),
		Body: "Тестовая заявка",
		Data: data,
	}

	mockMMRepo.On("GetByRealm", mock.Anything, realmID).Return(&models.RealmMattermost{RealmID: realmID, BotToken: "bt", BotUserID: "bb", IsActive: true}, nil)
	mockUsers.On("GetByID", mock.Anything, userID).Return(&models.UserData{ID: userID, MattermostID: &mmID}, nil)
	mockSender.On("Send", "bt", "bb", mmID, mock.MatchedBy(func(msg string) bool {
		return assert.Contains(t, msg, "Вам назначена задача.") &&
			assert.NotContains(t, msg, userID.String()) &&
			assert.NotContains(t, msg, "assigned")
	})).Return(nil).Once()

	delivered, err := svc.Notify(context.Background(), userID, dto, ticket)
	assert.NoError(t, err)
	assert.True(t, delivered)
	mockSender.AssertExpectations(t)
}

// Тот же DM остальным получателям (менеджер/подписчики): имя исполнителя без сырых id.
func TestMattermostNotifier_SendsUpdatedDM_AssignedOtherRecipient(t *testing.T) {
	mockMMRepo, mockUsers, mockSender, svc := mattermostNotifierServiceFixtures()

	userID := uuid.New()
	assigneeID := uuid.New()
	mmID := "mm-user-not-assigned"
	ticket := mmTicket()
	realmID := *ticket.RealmID
	changesData, err := json.Marshal([]*models.FieldChange{
		{Tag: models.ActionAssignChanged, OldVal: uuid.New().String(), NewVal: assigneeID.String()},
	})
	assert.NoError(t, err)
	data, err := json.Marshal(map[string]any{
		"ticket_id": ticket.ID.String(),
		"title":     ticket.Title,
		"changes":   string(changesData),
	})
	assert.NoError(t, err)
	dto := &models.CreateNotificationDTO{
		Type: string(models.NotificationTicketUpdated),
		Body: "Тестовая заявка",
		Data: data,
	}

	mockMMRepo.On("GetByRealm", mock.Anything, realmID).Return(&models.RealmMattermost{RealmID: realmID, BotToken: "bt", BotUserID: "bb", IsActive: true}, nil)
	mockUsers.On("GetByID", mock.Anything, userID).Return(&models.UserData{ID: userID, MattermostID: &mmID}, nil)
	mockUsers.On("GetByID", mock.Anything, assigneeID).Return(&models.UserData{ID: assigneeID, FirstName: "Пётр", LastName: "Сидоров", Username: "sidorov"}, nil)
	mockSender.On("Send", "bt", "bb", mmID, mock.MatchedBy(func(msg string) bool {
		return assert.Contains(t, msg, "Исполнитель: Сидоров Пётр") &&
			assert.NotContains(t, msg, assigneeID.String()) &&
			assert.NotContains(t, msg, userID.String()) &&
			assert.NotContains(t, msg, "Вам назначена")
	})).Return(nil).Once()

	delivered, err := svc.Notify(context.Background(), userID, dto, ticket)
	assert.NoError(t, err)
	assert.True(t, delivered)
	mockSender.AssertExpectations(t)
}

// Прочие id-поля (заказчик/начальник/группа/категория/площадка) и срок выводятся
// без сырых uuid: подпись по-русски, срок — в формате «2 сентября 2026 12:00»
// (значение в журнале — RFC3339, сырой Go-формат приведён к нему бэкфиллом).
func TestMattermostNotifier_SendsUpdatedDM_NoRawIDs(t *testing.T) {
	mockMMRepo, mockUsers, mockSender, svc := mattermostNotifierServiceFixtures()

	userID := uuid.New()
	mmID := "mm-user-noids"
	ticket := mmTicket()
	realmID := *ticket.RealmID
	changesData, err := json.Marshal([]*models.FieldChange{
		{Tag: models.ActionOwnerChanged, OldVal: uuid.New().String(), NewVal: uuid.New().String()},
		{Tag: models.ActionManagerChanged, OldVal: "none", NewVal: uuid.New().String()},
		{Tag: models.ActionGroupChanged, OldVal: uuid.New().String(), NewVal: "none"},
		{Tag: models.ActionSiteChanged, OldVal: uuid.New().String(), NewVal: uuid.New().String()},
		{Tag: models.ActionCategoryChanged, OldVal: "none", NewVal: uuid.New().String()},
		{Tag: models.ActionDueDateChanged, OldVal: "2026-09-02T12:00:00Z", NewVal: "none"},
	})
	assert.NoError(t, err)
	data, err := json.Marshal(map[string]any{
		"ticket_id": ticket.ID.String(),
		"title":     ticket.Title,
		"changes":   string(changesData),
	})
	assert.NoError(t, err)
	dto := &models.CreateNotificationDTO{
		Type: string(models.NotificationTicketUpdated),
		Body: "Тестовая заявка",
		Data: data,
	}

	mockMMRepo.On("GetByRealm", mock.Anything, realmID).Return(&models.RealmMattermost{RealmID: realmID, BotToken: "bt", BotUserID: "bb", IsActive: true}, nil)
	mockUsers.On("GetByID", mock.Anything, userID).Return(&models.UserData{ID: userID, MattermostID: &mmID}, nil)
	var sent string
	mockSender.On("Send", "bt", "bb", mmID, mock.Anything).Run(func(args mock.Arguments) {
		sent = args.String(3)
	}).Return(nil).Once()

	delivered, err := svc.Notify(context.Background(), userID, dto, ticket)
	assert.NoError(t, err)
	assert.True(t, delivered)
	assert.Contains(t, sent, "Заказчик: изменён")
	assert.Contains(t, sent, "Начальник: изменён")
	assert.Contains(t, sent, "Группа: изменена")
	assert.Contains(t, sent, "Площадка: изменена")
	assert.Contains(t, sent, "Категория: изменена")
	assert.Contains(t, sent, "• Срок: 2 сентября 2026 12:00 → —")
	assert.NotContains(t, sent, "uuid")
	mockSender.AssertExpectations(t)
}

// DM канала «Новый комментарий» (исполнителю/подписчикам): после шапки идёт
// «Комментарий пользователя <ФИО>:» и текст комментария. Без автора — только текст.
func TestMattermostNotifier_SendsCommentedDM_WithAuthorAndText(t *testing.T) {
	tests := []struct {
		name   string
		author string
		want   []string
	}{
		{
			name:   "автор известен — «Комментарий пользователя …:» + текст",
			author: "Петров Иван",
			want:   []string{"Комментарий пользователя Петров Иван:", "уточните сроки"},
		},
		{
			name: "автор не определён — только текст",
			want: []string{"уточните сроки"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockMMRepo, mockUsers, mockSender, svc := mattermostNotifierServiceFixtures()

			userID := uuid.New()
			mmID := "mm-user-comment"
			ticket := mmTicket()
			realmID := *ticket.RealmID
			data, err := json.Marshal(map[string]any{
				"ticket_id": ticket.ID.String(),
				"title":     ticket.Title,
				"comment": map[string]string{
					"text":   "уточните сроки",
					"author": tt.author,
				},
			})
			assert.NoError(t, err)
			dto := &models.CreateNotificationDTO{
				Type: string(models.NotificationTicketComment),
				Body: "Тестовая заявка",
				Data: data,
			}

			mockMMRepo.On("GetByRealm", mock.Anything, realmID).Return(&models.RealmMattermost{RealmID: realmID, BotToken: "bt", BotUserID: "bb", IsActive: true}, nil)
			mockUsers.On("GetByID", mock.Anything, userID).Return(&models.UserData{ID: userID, MattermostID: &mmID}, nil)

			var sent string
			mockSender.On("Send", "bt", "bb", mmID, mock.Anything).Run(func(args mock.Arguments) {
				sent = args.String(3)
			}).Return(nil).Once()

			delivered, err := svc.Notify(context.Background(), userID, dto, ticket)
			assert.NoError(t, err)
			assert.True(t, delivered)
			assert.Contains(t, sent, "**Новый комментарий №12: Тестовая заявка**")
			for _, want := range tt.want {
				assert.Contains(t, sent, want)
			}
			if tt.author == "" {
				assert.NotContains(t, sent, "Комментарий пользователя")
			}
			mockSender.AssertExpectations(t)
		})
	}
}

// TestMattermostNotifier_ResolveUserName фиксирует подпись исполнителя в DM:
// формат «Фамилия Имя» без скобок, fallback на username, пустая строка при
// ошибке/nil/отсутствии сервиса пользователей. В UserShort копируются только
// имя, фамилия и логин.
func TestMattermostNotifier_ResolveUserName(t *testing.T) {
	userID := uuid.New()

	t.Run("полные данные", func(t *testing.T) {
		_, mockUsers, _, svc := mattermostNotifierServiceFixtures()
		mockUsers.On("GetByID", mock.Anything, userID).
			Return(&models.UserData{ID: userID, LastName: "Иванов", FirstName: "Иван", Username: "iivanov"}, nil).Once()
		assert.Equal(t, "Иванов Иван", svc.resolveUserName(context.Background(), userID))
		mockUsers.AssertExpectations(t)
	})

	t.Run("только логин", func(t *testing.T) {
		_, mockUsers, _, svc := mattermostNotifierServiceFixtures()
		mockUsers.On("GetByID", mock.Anything, userID).
			Return(&models.UserData{ID: userID, Username: "iivanov"}, nil).Once()
		assert.Equal(t, "iivanov", svc.resolveUserName(context.Background(), userID))
		mockUsers.AssertExpectations(t)
	})

	t.Run("ошибка загрузки", func(t *testing.T) {
		_, mockUsers, _, svc := mattermostNotifierServiceFixtures()
		mockUsers.On("GetByID", mock.Anything, userID).Return(nil, models.ErrNotFound).Once()
		assert.Equal(t, "", svc.resolveUserName(context.Background(), userID))
		mockUsers.AssertExpectations(t)
	})

	t.Run("пользователь не найден", func(t *testing.T) {
		_, mockUsers, _, svc := mattermostNotifierServiceFixtures()
		mockUsers.On("GetByID", mock.Anything, userID).Return(nil, nil).Once()
		assert.Equal(t, "", svc.resolveUserName(context.Background(), userID))
		mockUsers.AssertExpectations(t)
	})

	t.Run("нулевой id — без запроса", func(t *testing.T) {
		_, mockUsers, _, svc := mattermostNotifierServiceFixtures()
		assert.Equal(t, "", svc.resolveUserName(context.Background(), uuid.Nil))
		mockUsers.AssertNotCalled(t, "GetByID", mock.Anything, mock.Anything)
	})

	t.Run("сервис пользователей не задан", func(t *testing.T) {
		svc := NewMattermostNotifier(nil, nil, nil, nil, "")
		assert.Equal(t, "", svc.resolveUserName(context.Background(), userID))
	})
}
