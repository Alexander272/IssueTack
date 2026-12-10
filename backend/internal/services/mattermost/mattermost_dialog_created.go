package mattermost

import (
	"bytes"
	"context"
	"fmt"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/pkg/logger"
	"github.com/goccy/go-json"
	"github.com/mattermost/mattermost/server/public/model"
)

// sendTicketCreatedDM отправляет пользователю личное сообщение с подтверждением
// создания заявки и ссылкой на неё. Ошибки отправки не фатальны — заявка уже
// создана, поэтому проблема лишь логируется.
func (s *MattermostService) sendTicketCreatedDM(settings *models.RealmMattermost, mmUserID string, dto *models.TicketDTO, creator *models.UserData) {
	if settings.BotToken == "" {
		return
	}
	msg := fmt.Sprintf("Заявка №%d создана.\nЗаголовок: %s",
		dto.TicketNumber, dto.Title)
	if s.showWebLink(creator, dto.RealmID) {
		msg += fmt.Sprintf("\nОткрыть в браузере: %s/tasks/%s", s.baseURL, dto.ID.String())
	} else {
		msg += fmt.Sprintf("\n[Открыть](%s)", pluginDeepLink(*dto.ID))
	}
	msg += "\nОтправьте файлы следующим сообщением в течение 30 минут — они прикрепятся автоматически к этой заявке. Или можете указать номер заявки (например, №123) вместе с файлами."
	if err := s.most.DM.Send(settings.BotToken, settings.BotUserID, mmUserID, msg); err != nil {
		logger.Warn("failed to send ticket created DM", logger.ErrAttr(err))
	}
}

// deleteButtonPost удаляет исходный пост с кнопкой «Создать заявку» после того,
// как диалог был успешно отправлен. Состояние (id поста кнопки) передаётся
// в диалог заранее через State; если id отсутствует, пост не трогаем.
func (s *MattermostService) deleteButtonPost(settings *models.RealmMattermost, submission *model.SubmitDialogRequest) {
	if settings.BotToken == "" || submission.State == "" {
		return
	}
	var state struct {
		ButtonPostID string `json:"buttonPostId"`
	}
	if err := json.Unmarshal([]byte(submission.State), &state); err != nil || state.ButtonPostID == "" {
		return
	}
	if err := s.most.Post.Delete(settings.BotToken, state.ButtonPostID); err != nil {
		logger.Warn("failed to delete button post", logger.ErrAttr(err))
	}
}

// processPendingFiles прикрепляет файлы, загруженные пользователем вместе с
// сообщением-командой, к только что созданной заявке. Ключ — канал+пользователь,
// т.к. Mattermost не связывает файлы загруженные до диалога напрямую. Каждый
// файл скачивается отдельно, ошибки не прерывают обработку остальных.
func (s *MattermostService) processPendingFiles(ctx context.Context, botToken string, submission *model.SubmitDialogRequest, dto *models.TicketDTO) {
	key := submission.ChannelId + ":" + submission.UserId
	fileIDsVal, ok := s.pendingFiles.LoadAndDelete(key)
	if !ok {
		logger.Debug("no pending files found", logger.StringAttr("key", key))
		return
	}
	fileIDs, ok := fileIDsVal.([]string)
	if !ok || len(fileIDs) == 0 {
		return
	}

	logger.Info("processing pending files",
		logger.StringAttr("ticket_id", dto.ID.String()),
		logger.IntAttr("count", len(fileIDs)),
	)

	for _, fileID := range fileIDs {
		data, err := s.most.Client.DownloadFile(botToken, fileID)
		if err != nil {
			logger.Warn("failed to download MM file",
				logger.StringAttr("file_id", fileID),
				logger.ErrAttr(err),
			)
			continue
		}

		info, err := s.most.Client.GetFileInfo(botToken, fileID)
		if err != nil {
			logger.Warn("failed to get MM file info",
				logger.StringAttr("file_id", fileID),
				logger.ErrAttr(err),
			)
			continue
		}

		fileName := info.Name
		if fileName == "" {
			fileName = fileID
		}

		att, err := s.tickets.UploadAttachment(ctx, nil, &models.UploadAttachmentDTO{
			EntityType: "ticket",
			EntityID:   *dto.ID,
			FileName:   fileName,
			FileSize:   info.Size,
			MimeType:   info.MimeType,
			File:       bytes.NewReader(data),
			UploadedBy: dto.CreatorID,
			Realm:      dto.RealmID.String(),
		})
		if err != nil {
			logger.Warn("failed to upload MM file as attachment",
				logger.StringAttr("file_id", fileID),
				logger.ErrAttr(err),
			)
			continue
		}
		logger.Info("attachment created from MM file",
			logger.StringAttr("ticket_id", dto.ID.String()),
			logger.StringAttr("attachment_id", att.ID.String()),
			logger.StringAttr("file_name", fileName),
		)
	}
}
