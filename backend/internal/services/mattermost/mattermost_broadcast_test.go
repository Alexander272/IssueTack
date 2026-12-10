package mattermost

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/services/mocks"
	"github.com/Alexander272/IssueTrack/backend/pkg/mattermost"
	json "github.com/goccy/go-json"
	"github.com/google/uuid"
	"github.com/mattermost/mattermost/server/public/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// broadcastCapture собирает обращения бота к Mattermost при рассылке.
type broadcastCapture struct {
	botID         string
	posts         []capturedBroadcastPost
	uploads       []capturedBroadcastUpload
	directTargets []string
	failFiles     bool
	failPosts     bool
	// missingUsers — id, которых на сервере Mattermost уже нет (жёстко удалены).
	missingUsers map[string]bool
	// disabledUsers — id деактивированных пользователей (DeleteAt != 0).
	disabledUsers map[string]bool
	// failDirect — id, с которыми не удаётся открыть личный диалог.
	failDirect map[string]bool
}

type capturedBroadcastPost struct {
	channelID string
	message   string
	fileIDs   []string
}

type capturedBroadcastUpload struct {
	channelID string
	filename  string
	size      int
}

func broadcastServer(t *testing.T, capture *broadcastCapture) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		switch {
		case r.URL.Path == "/api/v4/users/me":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(fmt.Sprintf(`{"id":%q,"username":"issuetrack-bot"}`, capture.botID)))

		case r.URL.Path == "/api/v4/users/ids":
			// Пакетная проверка получателей: удалённых id в ответе нет.
			var ids []string
			require.NoError(t, json.NewDecoder(r.Body).Decode(&ids))
			users := make([]*model.User, 0, len(ids))
			for _, id := range ids {
				if capture.missingUsers[id] {
					continue
				}
				user := &model.User{Id: id}
				if capture.disabledUsers[id] {
					user.DeleteAt = 1
				}
				users = append(users, user)
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(mustJSON(t, users)))

		case r.URL.Path == "/api/v4/channels/direct":
			var members []string
			require.NoError(t, json.NewDecoder(r.Body).Decode(&members))
			target := ""
			if len(members) > 1 {
				target = members[1]
			}
			capture.directTargets = append(capture.directTargets, target)
			if capture.failDirect[target] {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"id":"api.context.invalid_parameter","message":"boom"}`))
				return
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(fmt.Sprintf(`{"id":"dm-%s"}`, target)))

		case r.URL.Path == "/api/v4/files":
			if capture.failFiles {
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(`{"id":"api.file.upload_file.app_error","message":"boom"}`))
				return
			}
			require.NoError(t, r.ParseMultipartForm(1<<20))
			upload := capturedBroadcastUpload{channelID: r.FormValue("channel_id")}
			if headers := r.MultipartForm.File["files"]; len(headers) > 0 {
				upload.filename = headers[0].Filename
				upload.size = int(headers[0].Size)
			}
			capture.uploads = append(capture.uploads, upload)
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(fmt.Sprintf(`{"file_infos":[{"id":"f%d","name":%q}]}`,
				len(capture.uploads), upload.filename)))

		case r.URL.Path == "/api/v4/posts":
			if capture.failPosts {
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(`{"id":"api.post.create_post.app_error","message":"boom"}`))
				return
			}
			var sent model.Post
			require.NoError(t, json.NewDecoder(r.Body).Decode(&sent))
			capture.posts = append(capture.posts, capturedBroadcastPost{
				channelID: sent.ChannelId,
				message:   sent.Message,
				fileIDs:   sent.FileIds,
			})
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(fmt.Sprintf(`{"id":"p%d","channel_id":%q}`, len(capture.posts), sent.ChannelId)))

		default:
			require.Failf(t, "unexpected mattermost call", "%s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

type broadcastFixture struct {
	svc     *MattermostService
	repo    *mocks.MockMattermostRepo
	users   *mocks.MockUserService
	access  *mocks.MockTicketAccessChecker
	capture *broadcastCapture
	realmID uuid.UUID
	actor   *models.Actor
}

type broadcastOpts struct {
	realmUsers    []*models.UserData
	usersErr      error
	isActive      bool
	botToken      string
	isSupervisor  bool
	maxFileSize   int64
	failFiles     bool
	failPosts     bool
	missingUsers  map[string]bool
	disabledUsers map[string]bool
	failDirect    map[string]bool
}

func broadcastService(t *testing.T, opts broadcastOpts) *broadcastFixture {
	t.Helper()

	realmID := uuid.New()
	actor := &models.Actor{ID: uuid.New(), Name: "admin"}

	repo := new(mocks.MockMattermostRepo)
	users := new(mocks.MockUserService)
	access := new(mocks.MockTicketAccessChecker)

	repo.On("GetByRealm", mock.Anything, realmID).Return(&models.RealmMattermost{
		RealmID:   realmID,
		BotToken:  opts.botToken,
		BotUserID: "bot1",
		IsActive:  opts.isActive,
	}, nil)
	users.On("GetAll", mock.Anything, mock.Anything).Return(opts.realmUsers, opts.usersErr)
	access.On("IsRealmSupervisor", mock.Anything, actor.ID, realmID.String()).
		Return(opts.isSupervisor, nil)

	capture := &broadcastCapture{
		botID:         "bot1",
		failFiles:     opts.failFiles,
		failPosts:     opts.failPosts,
		missingUsers:  opts.missingUsers,
		disabledUsers: opts.disabledUsers,
		failDirect:    opts.failDirect,
	}
	srv := broadcastServer(t, capture)

	svc := NewMattermostService(&MattermostDeps{
		Repo:        repo,
		Users:       users,
		Access:      access,
		Most:        mattermost.NewMost(mattermost.MostConfig{ServerURL: srv.URL, BaseURL: testBaseURL}),
		BaseURL:     testBaseURL,
		MaxFileSize: opts.maxFileSize,
	})

	return &broadcastFixture{svc: svc, repo: repo, users: users, access: access,
		capture: capture, realmID: realmID, actor: actor}
}

func broadcastUser(username, firstName, lastName string, mmID *string) *models.UserData {
	return &models.UserData{ID: uuid.New(), Username: username, FirstName: firstName, LastName: lastName, MattermostID: mmID}
}

// waitBroadcastJob дожидается завершения фоновой рассылки и возвращает итоговый
// отчёт: BroadcastMessage отвечает, пока горутина ещё отправляет сообщения.
func waitBroadcastJob(t *testing.T, f *broadcastFixture, job *models.BroadcastJob) models.BroadcastJob {
	t.Helper()

	var done models.BroadcastJob
	require.Eventually(t, func() bool {
		got, err := f.svc.GetBroadcastJob(context.Background(), f.realmID, job.ID, f.actor)
		if err != nil || got.Status != models.BroadcastJobDone {
			return false
		}
		done = *got
		return true
	}, 2*time.Second, 10*time.Millisecond)
	return done
}

func stringPtr(v string) *string { return &v }

func TestBroadcastMessage_PermissionDenied(t *testing.T) {
	f := broadcastService(t, broadcastOpts{isActive: true, botToken: "tok", isSupervisor: false})

	result, err := f.svc.BroadcastMessage(context.Background(), &models.BroadcastMessageDTO{
		RealmID: f.realmID, Actor: f.actor, Text: "hi", All: true,
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, models.ErrPermissionDenied)
	assert.Nil(t, result)
	f.repo.AssertNotCalled(t, "GetByRealm", mock.Anything, mock.Anything)
}

func TestBroadcastMessage_NilActor_Denied(t *testing.T) {
	f := broadcastService(t, broadcastOpts{isActive: true, botToken: "tok", isSupervisor: true})

	result, err := f.svc.BroadcastMessage(context.Background(), &models.BroadcastMessageDTO{
		RealmID: f.realmID, Text: "hi", All: true,
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, models.ErrPermissionDenied)
	assert.Nil(t, result)
}

func TestBroadcastMessage_InactiveIntegration_Denied(t *testing.T) {
	f := broadcastService(t, broadcastOpts{isActive: false, botToken: "tok", isSupervisor: true})

	result, err := f.svc.BroadcastMessage(context.Background(), &models.BroadcastMessageDTO{
		RealmID: f.realmID, Actor: f.actor, Text: "hi", All: true,
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, models.ErrInvalidInput)
	assert.Nil(t, result)
}

func TestBroadcastMessage_Validation(t *testing.T) {
	f := broadcastService(t, broadcastOpts{isActive: true, botToken: "tok", isSupervisor: true, maxFileSize: 4})
	file := models.BroadcastMessageFile{Name: "a.txt", Data: []byte("hello")}

	for _, tt := range []struct {
		name string
		dto  models.BroadcastMessageDTO
		want error
	}{
		{name: "пустой текст", dto: models.BroadcastMessageDTO{All: true}, want: models.ErrInvalidInput},
		{name: "нет получателей", dto: models.BroadcastMessageDTO{Text: "hi"}, want: models.ErrInvalidInput},
		{name: "слишком большое вложение", dto: models.BroadcastMessageDTO{Text: "hi", All: true,
			Files: []models.BroadcastMessageFile{file}}, want: models.ErrFileTooLarge},
		{name: "пустое вложение", dto: models.BroadcastMessageDTO{Text: "hi", All: true,
			Files: []models.BroadcastMessageFile{{Name: ""}}}, want: models.ErrInvalidInput},
		{name: "слишком много получателей", dto: models.BroadcastMessageDTO{Text: "hi",
			Recipients: make([]uuid.UUID, BroadcastMaxRecipients+1)}, want: models.ErrInvalidInput},
		{name: "слишком много вложений", dto: models.BroadcastMessageDTO{Text: "hi", All: true,
			Files: make([]models.BroadcastMessageFile, BroadcastMaxFiles+1)}, want: models.ErrInvalidInput},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tt.dto.RealmID = f.realmID
			tt.dto.Actor = f.actor
			result, err := f.svc.BroadcastMessage(context.Background(), &tt.dto)
			require.Error(t, err)
			assert.ErrorIs(t, err, tt.want)
			assert.Nil(t, result)
		})
	}
}

func TestBroadcastMessage_All_SkipsUsersWithoutMattermost(t *testing.T) {
	u1 := broadcastUser("ivanov", "Иван", "Иванов", stringPtr("mm1"))
	u2 := broadcastUser("petrov", "Пётр", "Петров", nil)
	u3 := broadcastUser("sidorova", "Анна", "Сидорова", stringPtr("mm3"))
	f := broadcastService(t, broadcastOpts{
		realmUsers: []*models.UserData{u1, u2, u3}, isActive: true, botToken: "tok", isSupervisor: true,
	})

	job, err := f.svc.BroadcastMessage(context.Background(), &models.BroadcastMessageDTO{
		RealmID: f.realmID, Actor: f.actor, Text: "  Всем привет  ", All: true,
		Files: []models.BroadcastMessageFile{
			{Name: "a.txt", Data: []byte("a")},
			{Name: "b.txt", Data: []byte("b")},
		},
	})
	require.NoError(t, err)
	require.NotNil(t, job)
	assert.Equal(t, models.BroadcastJobRunning, job.Status)

	result := waitBroadcastJob(t, f, job)
	assert.Equal(t, 3, result.Total)
	assert.Equal(t, 3, result.Processed)
	assert.Equal(t, 2, result.Sent)
	assert.Equal(t, 1, result.Failed)
	require.Len(t, result.Failures, 1)
	assert.Equal(t, u2.ID, result.Failures[0].UserID)
	assert.Equal(t, "Петров Пётр", result.Failures[0].Name)
	assert.Equal(t, broadcastReasonNoAccount, result.Failures[0].Reason)

	assert.Equal(t, []string{"mm1", "mm3"}, f.capture.directTargets, "личный диалог открыт только с получателями")
	require.Len(t, f.capture.posts, 2)
	assert.Equal(t, "dm-mm1", f.capture.posts[0].channelID)
	assert.Equal(t, "Всем привет", f.capture.posts[0].message)
	assert.Equal(t, []string{"f1", "f2"}, f.capture.posts[0].fileIDs, "вложения загружены в диалог первого получателя")
	assert.Equal(t, []string{"f3", "f4"}, f.capture.posts[1].fileIDs, "во второй диалог — своя загрузка")
	assert.Len(t, f.capture.uploads, 4)
	assert.Equal(t, "a.txt", f.capture.uploads[0].filename)
	assert.Equal(t, 1, f.capture.uploads[0].size)
}

func TestBroadcastMessage_ReportsMissingAndDisabledAccounts(t *testing.T) {
	u1 := broadcastUser("ivanov", "Иван", "Иванов", stringPtr("mm1"))
	uDeleted := broadcastUser("gone", "Глеб", "Удалённый", stringPtr("mm-gone"))
	uDisabled := broadcastUser("off", "Олег", "Отключённый", stringPtr("mm-off"))
	f := broadcastService(t, broadcastOpts{
		realmUsers:    []*models.UserData{u1, uDeleted, uDisabled},
		isActive:      true,
		botToken:      "tok",
		isSupervisor:  true,
		missingUsers:  map[string]bool{"mm-gone": true},
		disabledUsers: map[string]bool{"mm-off": true},
	})

	job, err := f.svc.BroadcastMessage(context.Background(), &models.BroadcastMessageDTO{
		RealmID: f.realmID, Actor: f.actor, Text: "hi", All: true,
	})
	require.NoError(t, err)

	result := waitBroadcastJob(t, f, job)
	assert.Equal(t, 3, result.Total)
	assert.Equal(t, 1, result.Sent)
	assert.Equal(t, 2, result.Failed)

	reasons := map[string]string{}
	for _, failure := range result.Failures {
		reasons[failure.Name] = failure.Reason
	}
	assert.Equal(t, broadcastReasonAccountDeleted, reasons["Удалённый Глеб"])
	assert.Equal(t, broadcastReasonAccountDisabled, reasons["Отключённый Олег"])
	require.Len(t, f.capture.posts, 1, "удалённым и отключённым сообщение не шлётся")
}

func TestBroadcastMessage_Selected_UnknownAndWithoutMattermost(t *testing.T) {
	u1 := broadcastUser("ivanov", "Иван", "Иванов", stringPtr("mm1"))
	u2 := broadcastUser("petrov", "Пётр", "Петров", nil)
	unknown := uuid.New()
	f := broadcastService(t, broadcastOpts{
		realmUsers: []*models.UserData{u1, u2}, isActive: true, botToken: "tok", isSupervisor: true,
	})

	job, err := f.svc.BroadcastMessage(context.Background(), &models.BroadcastMessageDTO{
		RealmID:    f.realmID,
		Actor:      f.actor,
		Text:       "hello",
		Recipients: []uuid.UUID{u1.ID, unknown, u2.ID},
	})
	require.NoError(t, err)
	require.NotNil(t, job)

	result := waitBroadcastJob(t, f, job)
	assert.Equal(t, 1, result.Sent)
	assert.Equal(t, 2, result.Failed)
	assert.Equal(t, 3, result.Total)

	reasons := map[uuid.UUID]string{}
	for _, failure := range result.Failures {
		reasons[failure.UserID] = failure.Reason
	}
	assert.Equal(t, broadcastReasonUserGone, reasons[unknown])
	assert.Equal(t, broadcastReasonNoAccount, reasons[u2.ID])
	require.Len(t, f.capture.posts, 1)
	assert.Equal(t, "dm-mm1", f.capture.posts[0].channelID)
}

func TestBroadcastMessage_UploadFailure_NoPost(t *testing.T) {
	u1 := broadcastUser("ivanov", "Иван", "Иванов", stringPtr("mm1"))
	f := broadcastService(t, broadcastOpts{
		realmUsers: []*models.UserData{u1}, isActive: true, botToken: "tok", isSupervisor: true, failFiles: true,
	})

	job, err := f.svc.BroadcastMessage(context.Background(), &models.BroadcastMessageDTO{
		RealmID: f.realmID, Actor: f.actor, Text: "hi", All: true,
		Files: []models.BroadcastMessageFile{{Name: "a.txt", Data: []byte("a")}},
	})
	require.NoError(t, err)
	require.NotNil(t, job)

	result := waitBroadcastJob(t, f, job)
	assert.Equal(t, 0, result.Sent)
	assert.Equal(t, 1, result.Failed)
	require.Len(t, result.Failures, 1)
	assert.Equal(t, broadcastReasonUpload, result.Failures[0].Reason)
	assert.Empty(t, f.capture.posts, "без вложения сообщение не отправляется")
}

func TestBroadcastMessage_UsersError(t *testing.T) {
	f := broadcastService(t, broadcastOpts{
		usersErr: errors.New("db is down"), isActive: true, botToken: "tok", isSupervisor: true,
	})

	result, err := f.svc.BroadcastMessage(context.Background(), &models.BroadcastMessageDTO{
		RealmID: f.realmID, Actor: f.actor, Text: "hi", All: true,
	})
	require.Error(t, err)
	assert.Nil(t, result)
	assert.Contains(t, err.Error(), "failed to get realm users")
}

func TestListMessageRecipients(t *testing.T) {
	u1 := broadcastUser("ivanov", "Иван", "Иванов", stringPtr("mm1"))
	u2 := broadcastUser("petrov", "Пётр", "Петров", nil)

	t.Run("без прав", func(t *testing.T) {
		f := broadcastService(t, broadcastOpts{realmUsers: []*models.UserData{u1}, isSupervisor: false})
		data, err := f.svc.ListMessageRecipients(context.Background(), f.realmID, f.actor)
		require.Error(t, err)
		assert.ErrorIs(t, err, models.ErrPermissionDenied)
		assert.Nil(t, data)
	})

	t.Run("только с Mattermost", func(t *testing.T) {
		f := broadcastService(t, broadcastOpts{realmUsers: []*models.UserData{u1, u2}, isSupervisor: true})
		data, err := f.svc.ListMessageRecipients(context.Background(), f.realmID, f.actor)
		require.NoError(t, err)
		require.Len(t, data, 1)
		assert.Equal(t, u1.ID, data[0].ID)
		assert.Equal(t, "Иванов Иван", data[0].Name)
		assert.Equal(t, "ivanov", data[0].Username)
		assert.False(t, strings.HasPrefix(data[0].Name, "("))
	})

	t.Run("пустой список — массив", func(t *testing.T) {
		f := broadcastService(t, broadcastOpts{realmUsers: []*models.UserData{}, isSupervisor: true})
		data, err := f.svc.ListMessageRecipients(context.Background(), f.realmID, f.actor)
		require.NoError(t, err)
		assert.NotNil(t, data)
		assert.Empty(t, data)
	})
}
