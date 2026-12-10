package mattermost

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Alexander272/IssueTrack/backend/pkg/logger"
	"github.com/goccy/go-json"
	"github.com/mattermost/mattermost/server/public/model"
)

type Client struct {
	serverURL  string
	httpClient *http.Client
}

func NewClient(serverURL string) *Client {
	return &Client{
		serverURL: strings.TrimRight(serverURL, "/"),
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

func (c *Client) URL() string {
	return c.serverURL
}

func (c *Client) newAPI(botToken string) *model.Client4 {
	api := model.NewAPIv4Client(c.serverURL)
	api.SetToken(botToken)
	api.HTTPClient = c.httpClient
	return api
}

func (c *Client) OpenDialog(botToken string, req *model.OpenDialogRequest) error {
	api := c.newAPI(botToken)
	_, err := api.OpenInteractiveDialog(context.Background(), *req)
	if err != nil {
		logger.Error("mattermost open dialog failed",
			logger.StringAttr("callback_id", req.Dialog.CallbackId),
			logger.ErrAttr(err),
		)
		return fmt.Errorf("open interactive dialog: %w", err)
	}
	return nil
}

func (c *Client) CreatePost(botToken string, post *model.Post) (*model.Post, error) {
	api := c.newAPI(botToken)
	var (
		created *model.Post
		err     error
		resp    *model.Response
	)
	// Mattermost ограничивает частоту постов и отвечает 429. Список «Мои заявки»
	// разбит на несколько сообщений, поэтому вместо молчаливой потери части
	// списка ждём указанный сервером интервал и повторяем попытку.
	for attempt := 1; attempt <= createPostAttempts; attempt++ {
		created, resp, err = api.CreatePost(context.Background(), post)
		if err == nil {
			return created, nil
		}
		if !rateLimited(resp) {
			break
		}
		delay := createPostRetryDelay * time.Duration(attempt)
		if wait := retryAfter(resp); wait > delay {
			delay = wait
		}
		logger.Warn("mattermost post rate limited, retrying",
			logger.IntAttr("attempt", attempt),
			logger.StringAttr("channel_id", post.ChannelId),
		)
		time.Sleep(delay)
	}
	logger.Error("mattermost create post failed",
		logger.StringAttr("channel_id", post.ChannelId),
		logger.ErrAttr(err),
	)
	return nil, fmt.Errorf("create post: %w", err)
}

const (
	// createPostAttempts — сколько раз пробуем создать пост при 429.
	createPostAttempts = 3
	// createPostRetryDelay — базовая пауза между попытками, растёт с номером.
	createPostRetryDelay = 300 * time.Millisecond
	// createPostMaxRetryAfter — потолок паузы из Retry-After, чтобы серверный
	// заголовок не увел нас в бесконечный сон внутри HTTP-запроса.
	createPostMaxRetryAfter = 3 * time.Second
)

func rateLimited(resp *model.Response) bool {
	return resp != nil && resp.StatusCode == http.StatusTooManyRequests
}

func retryAfter(resp *model.Response) time.Duration {
	if resp == nil {
		return 0
	}
	raw := resp.Header.Get("Retry-After")
	if raw == "" {
		return 0
	}
	secs, err := strconv.Atoi(raw)
	if err != nil || secs <= 0 {
		return 0
	}
	wait := time.Duration(secs) * time.Second
	if wait > createPostMaxRetryAfter {
		return createPostMaxRetryAfter
	}
	return wait
}

func (c *Client) UpdatePost(botToken, postID string, patch *model.PostPatch) error {
	api := c.newAPI(botToken)
	_, _, err := api.PatchPost(context.Background(), postID, patch)
	if err != nil {
		logger.Error("mattermost update post failed",
			logger.StringAttr("post_id", postID),
			logger.ErrAttr(err),
		)
		return fmt.Errorf("patch post: %w", err)
	}
	return nil
}

func (c *Client) DeletePost(botToken, postID string) error {
	api := c.newAPI(botToken)
	_, err := api.DeletePost(context.Background(), postID)
	if err != nil {
		logger.Error("mattermost delete post failed",
			logger.StringAttr("post_id", postID),
			logger.ErrAttr(err),
		)
		return fmt.Errorf("delete post: %w", err)
	}
	return nil
}

func (c *Client) GetDMChannel(botToken, botUserID, targetUserID string) (string, error) {
	api := c.newAPI(botToken)
	channel, _, err := api.CreateDirectChannel(context.Background(), botUserID, targetUserID)
	if err != nil {
		return "", fmt.Errorf("create direct channel: %w", err)
	}
	return channel.Id, nil
}

func (c *Client) SendDM(botToken, botUserID, targetUserID, message string) (*model.Post, error) {
	channelID, err := c.GetDMChannel(botToken, botUserID, targetUserID)
	if err != nil {
		return nil, fmt.Errorf("get DM channel: %w", err)
	}

	api := c.newAPI(botToken)
	created, _, err := api.CreatePost(context.Background(), &model.Post{
		ChannelId: channelID,
		Message:   message,
	})
	if err != nil {
		return nil, fmt.Errorf("create DM post: %w", err)
	}

	return created, nil
}

func (c *Client) UploadFile(botToken, channelID string, fileData []byte, filename string) (*model.FileInfo, error) {
	api := c.newAPI(botToken)
	resp, _, err := api.UploadFile(context.Background(), fileData, channelID, filename)
	if err != nil {
		return nil, fmt.Errorf("upload file: %w", err)
	}
	if len(resp.FileInfos) == 0 {
		return nil, fmt.Errorf("no file info returned")
	}
	return resp.FileInfos[0], nil
}

func (c *Client) GetFileInfo(botToken, fileID string) (*model.FileInfo, error) {
	api := c.newAPI(botToken)
	info, _, err := api.GetFileInfo(context.Background(), fileID)
	if err != nil {
		return nil, fmt.Errorf("get file info: %w", err)
	}
	return info, nil
}

func (c *Client) GetPostFileIDs(botToken, postID string) ([]string, error) {
	api := c.newAPI(botToken)
	fileInfos, _, err := api.GetFileInfosForPost(context.Background(), postID, "")
	if err != nil {
		return nil, fmt.Errorf("get file infos for post: %w", err)
	}
	ids := make([]string, len(fileInfos))
	for i, fi := range fileInfos {
		ids[i] = fi.Id
	}
	return ids, nil
}

type UserInfo struct {
	ID       string `json:"id"`
	Username string `json:"username"`
}

// GetChannelMemberIDs возвращает id пользователей из userIDs, которые состоят в
// канале. Используется read-only (endpoint members/ids только читает состав
// участников), чтобы подтвердить, что канал — именно диалог бота с заявителем.
// В отличие от GetDMChannel, ничего не создаёт.
func (c *Client) GetChannelMemberIDs(botToken, channelID string, userIDs ...string) ([]string, error) {
	api := c.newAPI(botToken)
	members, _, err := api.GetChannelMembersByIds(context.Background(), channelID, userIDs)
	if err != nil {
		return nil, fmt.Errorf("get channel members: %w", err)
	}
	ids := make([]string, 0, len(members))
	for _, m := range members {
		ids = append(ids, m.UserId)
	}
	return ids, nil
}

func (c *Client) GetMe(botToken string) (*UserInfo, error) {
	api := c.newAPI(botToken)
	user, _, err := api.GetMe(context.Background(), "")
	if err != nil {
		return nil, fmt.Errorf("get me: %w", err)
	}
	return &UserInfo{
		ID:       user.Id,
		Username: user.Username,
	}, nil
}

func (c *Client) GetUser(botToken, userID string) (*model.User, error) {
	api := c.newAPI(botToken)
	user, _, err := api.GetUser(context.Background(), userID, "")
	if err != nil {
		return nil, fmt.Errorf("get user: %w", err)
	}
	return user, nil
}

// syncFilter отбирает пользователей, которых нужно импортировать в систему, и
// считает, что именно пропущено. Боты и деактивированные (удалённые) Mattermost
// в синк не попадают: иначе уволенный сотрудник заводился бы как активный и
// всплывал в выборе исполнителя. Счётчики нужны для лога — по нему видно, что
// фильтр действительно отработал, не полагаясь на догадки.
type syncFilter struct {
	bots        int
	deactivated int
}

// skip сообщает, что пользователя нужно пропустить, и учитывает причину.
func (f *syncFilter) skip(u *model.User) bool {
	switch {
	case u == nil:
		return true
	case u.IsBot:
		f.bots++
		return true
	case u.DeleteAt != 0:
		f.deactivated++
		return true
	}
	return false
}

// log пишет в лог число пропущенных пользователей (только если были пропуски).
func (f *syncFilter) log(scope string) {
	if f.bots == 0 && f.deactivated == 0 {
		return
	}
	logger.Info("mattermost users skipped on sync",
		logger.StringAttr("scope", scope),
		logger.Int32Attr("bots", int32(f.bots)),
		logger.Int32Attr("deactivated", int32(f.deactivated)),
	)
}

func (c *Client) GetUsersInTeam(botToken, teamID string) ([]*model.User, error) {
	api := c.newAPI(botToken)
	var allUsers []*model.User
	var filter syncFilter
	page := 0
	const perPage = 100
	for {
		users, _, err := api.GetUsersInTeam(context.Background(), teamID, page, perPage, "")
		if err != nil {
			return nil, fmt.Errorf("failed to get users in team page %d: %w", page, err)
		}
		for _, u := range users {
			if !filter.skip(u) {
				allUsers = append(allUsers, u)
			}
		}
		if len(users) < perPage {
			break
		}
		page++
	}
	filter.log("team")
	return allUsers, nil
}

func (c *Client) GetTeamByName(botToken, teamName string) (*model.Team, error) {
	api := c.newAPI(botToken)
	team, _, err := api.GetTeamByName(context.Background(), teamName, "")
	if err != nil {
		return nil, fmt.Errorf("get team by name: %w", err)
	}
	return team, nil
}

func (c *Client) DownloadFile(botToken, fileID string) ([]byte, error) {
	api := c.newAPI(botToken)
	data, _, err := api.DownloadFile(context.Background(), fileID, true)
	if err != nil {
		return nil, fmt.Errorf("download file: %w", err)
	}
	return data, nil
}

func UnmarshalSubmission(data []byte, s *model.SubmitDialogRequest) error {
	return json.Unmarshal(data, s)
}

// getUsersPages читает постранично /users с заданным фильтром (active=true
// либо inactive=true). GetUsers из SDK не умеет такой фильтр, поэтому запрос
// идёт через DoAPIGet. Боты и деактивированные пользователи здесь не отсекаются
// намеренно: для активного списка это делает syncFilter в GetAllUsers, а
// неактивный список нужен именно для деактивации локальных учётных записей.
func (c *Client) getUsersPages(botToken, filterQuery string) ([]*model.User, error) {
	api := c.newAPI(botToken)
	var all []*model.User
	page := 0
	const perPage = 100
	for {
		url := fmt.Sprintf("/users?%s&page=%d&per_page=%d", filterQuery, page, perPage)
		resp, err := api.DoAPIGet(context.Background(), url, "")
		if err != nil {
			return nil, fmt.Errorf("failed to get users page %d: %w", page, err)
		}

		var users []*model.User
		decodeErr := json.NewDecoder(resp.Body).Decode(&users)
		resp.Body.Close()
		if decodeErr != nil {
			return nil, fmt.Errorf("failed to decode users page %d: %w", page, decodeErr)
		}

		all = append(all, users...)
		if len(users) < perPage {
			break
		}
		page++
	}
	return all, nil
}

// GetAllUsers возвращает активных пользователей Mattermost для импорта.
func (c *Client) GetAllUsers(botToken string) ([]*model.User, error) {
	raw, err := c.getUsersPages(botToken, "active=true")
	if err != nil {
		return nil, err
	}

	var filter syncFilter
	allUsers := make([]*model.User, 0, len(raw))
	for _, u := range raw {
		if !filter.skip(u) {
			allUsers = append(allUsers, u)
		}
	}
	filter.log("all")
	return allUsers, nil
}

// GetInactiveUsers возвращает деактивированных пользователей Mattermost.
// Нужен синку, чтобы локальные учётные записи с source=mattermost тоже переводились
// в неактивные и не попадали в селекты заказчика/исполнителя.
func (c *Client) GetInactiveUsers(botToken string) ([]*model.User, error) {
	return c.getUsersPages(botToken, "inactive=true")
}

// GetUsersByIDs возвращает пользователей по их id. Несуществующие id в ответ
// не попадают (Mattermost не считает это ошибкой) — по этой разнице рассылка и
// понимает, что учётная запись удалена. Деактивированные приходят с DeleteAt.
func (c *Client) GetUsersByIDs(botToken string, userIDs []string) ([]*model.User, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}

	api := c.newAPI(botToken)
	users, _, err := api.GetUsersByIds(context.Background(), userIDs)
	if err != nil {
		return nil, fmt.Errorf("get users by ids: %w", err)
	}
	return users, nil
}
