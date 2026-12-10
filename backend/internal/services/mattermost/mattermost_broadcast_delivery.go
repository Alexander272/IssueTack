package mattermost

import (
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/pkg/logger"
	"github.com/Alexander272/IssueTrack/backend/pkg/mattermost"
)

// Причины отказа в отчёте читает администратор области, а не разработчик,
// поэтому они сформулированы по-человечески. Подробности ошибки остаются в
// логах: uuid и текст ответа Mattermost человеку ничего не объясняют.
const (
	broadcastReasonNoAccount       = "Нет учётной записи в Mattermost"
	broadcastReasonUserGone        = "Пользователь не найден в области"
	broadcastReasonAccountDeleted  = "Учётная запись удалена в Mattermost"
	broadcastReasonAccountDisabled = "Учётная запись отключена в Mattermost"
	broadcastReasonOpenDialog      = "Не удалось открыть диалог с ботом"
	broadcastReasonUpload          = "Не удалось передать вложение"
	broadcastReasonSend            = "Не удалось отправить сообщение"
)

// broadcastLookupChunk — сколько id за раз принимает POST /users/ids.
const broadcastLookupChunk = 100

// runBroadcast — фоновая часть рассылки: проверяет получателей в Mattermost,
// отправляет сообщения по одному и записывает прогресс в задачу. Сбой одного
// получателя не прерывает остальных.
func (s *MattermostService) runBroadcast(
	realmID, jobID, botToken, botUserID string,
	targets []*models.UserData,
	text string,
	files []models.BroadcastMessageFile,
) {
	missing, err := s.missingMattermostUsers(botToken, targets)
	if err != nil {
		// Проверка нужна для понятного отчёта, а не для доставки: без неё
		// получатели просто получат общую причину отказа.
		logger.Warn("mattermost broadcast: failed to check recipients",
			logger.StringAttr("realm_id", realmID),
			logger.ErrAttr(err),
		)
		missing = nil
	}

	for _, user := range targets {
		reason := missing[*user.MattermostID]
		if reason == "" {
			reason = s.deliverBroadcast(realmID, botToken, botUserID, user, text, files)
		}

		s.broadcastJobs.update(jobID, func(job *models.BroadcastJob) {
			job.Processed++
			if reason == "" {
				job.Sent++
				return
			}
			job.Failed++
			job.Failures = append(job.Failures, broadcastFailure(user, reason))
		})
	}

	now := time.Now()
	s.broadcastJobs.update(jobID, func(job *models.BroadcastJob) {
		job.Status = models.BroadcastJobDone
		job.FinishedAt = &now
	})

	if snapshot, ok := s.broadcastJobs.get(jobID); ok {
		logger.Info("mattermost broadcast completed",
			logger.StringAttr("realm_id", realmID),
			logger.StringAttr("job_id", jobID),
			logger.IntAttr("sent", snapshot.Sent),
			logger.IntAttr("failed", snapshot.Failed),
		)
	}
}

// missingMattermostUsers проверяет, есть ли получатели на сервере Mattermost.
// Жёстко удалённый пользователь исчезает и из активного, и из неактивного
// списка, но его mattermost_id остаётся в БД: открыть с ним диалог нельзя, а
// ответ Mattermost «No users found for ids» человеку ни о чём не говорит.
// Возвращает карту «mattermost id → причина» для тех, кому доставить нельзя.
func (s *MattermostService) missingMattermostUsers(botToken string, targets []*models.UserData) (map[string]string, error) {
	if len(targets) == 0 {
		return map[string]string{}, nil
	}

	ids := make([]string, 0, len(targets))
	for _, user := range targets {
		ids = append(ids, *user.MattermostID)
	}

	alive := make(map[string]struct{}, len(ids))
	disabled := make(map[string]struct{})
	for start := 0; start < len(ids); start += broadcastLookupChunk {
		end := start + broadcastLookupChunk
		if end > len(ids) {
			end = len(ids)
		}
		users, err := s.most.Client.GetUsersByIDs(botToken, ids[start:end])
		if err != nil {
			return nil, err
		}
		for _, user := range users {
			alive[user.Id] = struct{}{}
			if user.DeleteAt != 0 {
				disabled[user.Id] = struct{}{}
			}
		}
	}

	missing := make(map[string]string)
	for _, id := range ids {
		if _, ok := alive[id]; !ok {
			missing[id] = broadcastReasonAccountDeleted
			continue
		}
		if _, ok := disabled[id]; ok {
			missing[id] = broadcastReasonAccountDisabled
		}
	}
	return missing, nil
}

// deliverBroadcast отправляет сообщение одному получателю и возвращает причину
// неудачи (пустая строка — доставлено).
func (s *MattermostService) deliverBroadcast(
	realmID, botToken, botUserID string,
	user *models.UserData,
	text string,
	files []models.BroadcastMessageFile,
) string {
	channelID, err := s.most.Client.GetDMChannel(botToken, botUserID, *user.MattermostID)
	if err != nil {
		logger.Warn("mattermost broadcast: failed to open DM",
			logger.StringAttr("realm_id", realmID),
			logger.StringAttr("user_id", user.ID.String()),
			logger.ErrAttr(err),
		)
		return broadcastReasonOpenDialog
	}

	fileIDs, err := s.uploadBroadcastFiles(botToken, channelID, files)
	if err != nil {
		logger.Warn("mattermost broadcast: failed to upload files",
			logger.StringAttr("realm_id", realmID),
			logger.StringAttr("user_id", user.ID.String()),
			logger.ErrAttr(err),
		)
		return broadcastReasonUpload
	}

	if _, err := s.most.Post.Create(botToken, mattermost.CreatePostDTO{
		ChannelID: channelID,
		Message:   text,
		FileIDs:   fileIDs,
	}); err != nil {
		logger.Warn("mattermost broadcast: failed to create post",
			logger.StringAttr("realm_id", realmID),
			logger.StringAttr("user_id", user.ID.String()),
			logger.ErrAttr(err),
		)
		return broadcastReasonSend
	}
	return ""
}
