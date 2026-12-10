package mattermost

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
)

const (
	// BroadcastMaxFiles — сколько вложений можно приложить к одному сообщению.
	BroadcastMaxFiles = 5
	// BroadcastMaxRecipients — предохранитель от случайной рассылки на весь реалм:
	// для отбора есть режим «всем», отдельный лимит на выбор не нужен.
	BroadcastMaxRecipients = 500
)

// CheckBroadcastAccess — рассылку от бота делает начальник области. Отдельный
// метод нужен обработчику: тело multipart читается только после проверки прав.
func (s *MattermostService) CheckBroadcastAccess(ctx context.Context, realmID uuid.UUID, actor *models.Actor) error {
	if actor == nil || !s.isRealmSupervisor(ctx, actor.ID, realmID) {
		return models.ErrPermissionDenied
	}
	return nil
}

// ListMessageRecipients возвращает активных пользователей области, которым можно
// отправить произвольное сообщение от бота: без учётной записи Mattermost
// получателя нет, поэтому такие пользователи в список не попадают.
func (s *MattermostService) ListMessageRecipients(ctx context.Context, realmID uuid.UUID, actor *models.Actor) ([]*models.BroadcastRecipient, error) {
	if err := s.CheckBroadcastAccess(ctx, realmID, actor); err != nil {
		return nil, err
	}

	realmUsers, err := s.users.GetAll(ctx, &realmID)
	if err != nil {
		return nil, fmt.Errorf("failed to get realm users: %w", err)
	}

	recipients := make([]*models.BroadcastRecipient, 0, len(realmUsers))
	for _, user := range realmUsers {
		if !hasMattermostID(user) {
			continue
		}
		recipients = append(recipients, &models.BroadcastRecipient{
			ID:       user.ID,
			Name:     broadcastUserName(user),
			Username: user.Username,
		})
	}
	return recipients, nil
}

// BroadcastMessage запускает фоновую рассылку произвольного сообщения от бота
// в личные диалоги выбранных пользователей или всех активных пользователей
// области. Файл в Mattermost привязан к каналу, поэтому при рассылке по N
// диалогам каждое вложение загружается в каждый DM. Частичный сбой не отменяет
// остальные доставки: неудачные получатели попадают в отчёт с причиной, а
// состояние задачи клиент опрашивает через GetBroadcastJob.
func (s *MattermostService) BroadcastMessage(ctx context.Context, dto *models.BroadcastMessageDTO) (*models.BroadcastJob, error) {
	if dto == nil {
		return nil, models.ErrInvalidInput
	}
	if err := s.CheckBroadcastAccess(ctx, dto.RealmID, dto.Actor); err != nil {
		return nil, err
	}

	text := strings.TrimSpace(dto.Text)
	if text == "" {
		return nil, fmt.Errorf("%w: текст сообщения не может быть пустым", models.ErrInvalidInput)
	}
	if len(dto.Files) > BroadcastMaxFiles {
		return nil, fmt.Errorf("%w: не больше %d вложений", models.ErrInvalidInput, BroadcastMaxFiles)
	}
	for _, file := range dto.Files {
		if file.Name == "" || len(file.Data) == 0 {
			return nil, fmt.Errorf("%w: пустое вложение", models.ErrInvalidInput)
		}
		if s.maxFileSize > 0 && int64(len(file.Data)) > s.maxFileSize {
			return nil, models.ErrFileTooLarge
		}
	}
	if !dto.All && len(dto.Recipients) == 0 {
		return nil, fmt.Errorf("%w: не выбраны получатели", models.ErrInvalidInput)
	}
	if len(dto.Recipients) > BroadcastMaxRecipients {
		return nil, fmt.Errorf("%w: не больше %d получателей", models.ErrInvalidInput, BroadcastMaxRecipients)
	}
	if s.most == nil || s.most.Client == nil {
		return nil, models.ErrChannelNotBound
	}

	settings, err := s.repo.GetByRealm(ctx, dto.RealmID)
	if err != nil {
		return nil, fmt.Errorf("failed to get mattermost settings: %w", err)
	}
	if !settings.IsActive || settings.BotToken == "" {
		return nil, fmt.Errorf("%w: интеграция Mattermost не настроена", models.ErrInvalidInput)
	}

	targets, failures, err := s.broadcastTargets(ctx, dto)
	if err != nil {
		return nil, err
	}

	// id бота берётся из токена: сохранённое значение могло устареть (см.
	// resolveBotUserID), а DM нельзя открыть с чужим botUserID.
	botUserID := s.resolveBotUserID(ctx, settings)

	job := &models.BroadcastJob{
		ID:        uuid.NewString(),
		Status:    models.BroadcastJobRunning,
		Total:     len(targets) + len(failures),
		Processed: len(failures),
		Failed:    len(failures),
		Failures:  failures,
		StartedAt: time.Now(),
		RealmID:   dto.RealmID,
	}
	s.broadcastJobs.add(job)

	// Дальше работает фоновая горутина: ответ уходит сразу, иначе рассылка на
	// несколько сотен получателей превышала WriteTimeout (10s) и клиент видел
	// сетевую ошибку, хотя сообщения уже были доставлены.
	files := make([]models.BroadcastMessageFile, len(dto.Files))
	copy(files, dto.Files)
	go s.runBroadcast(dto.RealmID.String(), job.ID, settings.BotToken, botUserID, targets, text, files)

	snapshot, _ := s.broadcastJobs.get(job.ID)
	return &snapshot, nil
}

// GetBroadcastJob отдаёт состояние рассылки. Доступ тот же, что на запуск:
// начальник области, и только для задачи своей области.
func (s *MattermostService) GetBroadcastJob(ctx context.Context, realmID uuid.UUID, jobID string, actor *models.Actor) (*models.BroadcastJob, error) {
	if err := s.CheckBroadcastAccess(ctx, realmID, actor); err != nil {
		return nil, err
	}

	job, ok := s.broadcastJobs.get(jobID)
	if !ok || job.RealmID != realmID {
		return nil, models.ErrNotFound
	}
	return &job, nil
}

// broadcastTargets выбирает получателей рассылки. Пользователи активны и
// состоят в области по определению users.GetAll(realmID); здесь отсеиваются
// лишь те, у кого нет Mattermost. Неизвестный id из выбора — не ошибка всего
// запроса, а неудачный получатель: область могла измениться после загрузки
// списка в интерфейсе.
func (s *MattermostService) broadcastTargets(ctx context.Context, dto *models.BroadcastMessageDTO) ([]*models.UserData, []models.BroadcastMessageFailure, error) {
	realmUsers, err := s.users.GetAll(ctx, &dto.RealmID)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to get realm users: %w", err)
	}

	targets := make([]*models.UserData, 0, len(realmUsers))
	failures := make([]models.BroadcastMessageFailure, 0)

	if dto.All {
		for _, user := range realmUsers {
			if !hasMattermostID(user) {
				failures = append(failures, broadcastFailure(user, broadcastReasonNoAccount))
				continue
			}
			targets = append(targets, user)
		}
		return targets, failures, nil
	}

	byID := make(map[uuid.UUID]*models.UserData, len(realmUsers))
	for _, user := range realmUsers {
		byID[user.ID] = user
	}

	seen := make(map[uuid.UUID]bool, len(dto.Recipients))
	for _, id := range dto.Recipients {
		if seen[id] {
			continue
		}
		seen[id] = true

		user, ok := byID[id]
		if !ok {
			failures = append(failures, models.BroadcastMessageFailure{
				UserID: id,
				Reason: broadcastReasonUserGone,
			})
			continue
		}
		if !hasMattermostID(user) {
			failures = append(failures, broadcastFailure(user, broadcastReasonNoAccount))
			continue
		}
		targets = append(targets, user)
	}
	return targets, failures, nil
}

// uploadBroadcastFiles загружает вложения в конкретный канал: Mattermost
// привязывает файл к каналу, поэтому file_id нельзя переиспользовать в другом
// диалоге.
func (s *MattermostService) uploadBroadcastFiles(botToken, channelID string, files []models.BroadcastMessageFile) ([]string, error) {
	if len(files) == 0 {
		return nil, nil
	}

	fileIDs := make([]string, 0, len(files))
	for _, file := range files {
		info, err := s.most.Client.UploadFile(botToken, channelID, file.Data, file.Name)
		if err != nil {
			return nil, err
		}
		fileIDs = append(fileIDs, info.Id)
	}
	return fileIDs, nil
}

func broadcastFailure(user *models.UserData, reason string) models.BroadcastMessageFailure {
	return models.BroadcastMessageFailure{
		UserID: user.ID,
		Name:   broadcastUserName(user),
		Reason: reason,
	}
}

// broadcastUserName — подпись получателя в списке и отчёте: ФИО, а при пустом
// ФИО — username (пустые скобки не рисуем).
func broadcastUserName(user *models.UserData) string {
	if name := models.PersonName(user.LastName, user.FirstName); name != "" {
		return name
	}
	return user.Username
}

func hasMattermostID(user *models.UserData) bool {
	return user.MattermostID != nil && *user.MattermostID != ""
}
