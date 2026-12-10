package mattermost

import (
	"context"
	"fmt"
	"strings"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/pkg/logger"
	"github.com/google/uuid"
)

// pluginDeepLink возвращает site-relative ссылку на заявку внутри плагина.
// Абсолютный URL здесь не используется намеренно: site URL сервера MM
// бэкенду неизвестен (см. models.RealmMattermost), а относительный путь
// Mattermost помечает как data-link и открывает через SPA-роутер.
func pluginDeepLink(ticketID uuid.UUID) string {
	return fmt.Sprintf("%s/ticket/%s", models.PluginRoutePrefix, ticketID)
}

func pluginUserName(u models.UserShort) string {
	name := strings.TrimSpace(u.FirstName + " " + u.LastName)
	if name == "" {
		return u.Username
	}
	return name
}

func (s *MattermostService) pluginAttachmentDTO(a *models.Attachment) *models.PluginAttachment {
	if a == nil {
		return nil
	}
	return &models.PluginAttachment{
		ID:       a.ID,
		FileName: a.FileName,
		FileSize: a.FileSize,
		MimeType: a.MimeType,
	}
}

// resolvePluginSettings определяет настройки интеграции Mattermost по контексту
// запроса плагина. Обычный канал ищется по привязке channel_id, а личный диалог
// с ботом (scope.BotUserID) — по боту реалма, с которым переписывается
// пользователь: такие каналы привязки не имеют. Для диалога дополнительно
// проверяется состав участников, т.к. BotUserID приходит от клиента.
// Положительный результат кэшируется на минуту, чтобы шапка канала не била в
// БД и Mattermost API при каждом запросе.
func (s *MattermostService) resolvePluginSettings(ctx context.Context, scope models.PluginScope) (*models.RealmMattermost, error) {
	cacheKey := pluginScopeCacheKey(scope)
	if settings, ok := s.pluginCache.getSettings(cacheKey); ok {
		return settings, nil
	}
	settings, err := s.resolvePluginSettingsUncached(ctx, scope)
	if err != nil {
		return nil, err
	}
	s.pluginCache.setSettings(cacheKey, settings)
	return settings, nil
}

func (s *MattermostService) resolvePluginSettingsUncached(ctx context.Context, scope models.PluginScope) (*models.RealmMattermost, error) {
	if scope.ChannelID != "" {
		if settings, err := s.repo.GetByChannelID(ctx, scope.ChannelID); err == nil {
			if !settings.IsActive {
				return nil, models.ErrChannelNotBound
			}
			return settings, nil
		}
	}
	if scope.BotUserID != "" {
		settings, err := s.repo.GetByBotUserID(ctx, scope.BotUserID)
		if err != nil {
			return nil, models.ErrChannelNotBound
		}
		if !settings.IsActive {
			return nil, models.ErrChannelNotBound
		}
		if err := s.verifyDMScope(settings, scope); err != nil {
			return nil, err
		}
		return settings, nil
	}
	return nil, models.ErrChannelNotBound
}

// verifyDMScope подтверждает, что канал из scope — именно личный диалог бота
// реалма с заявителем: в нём состоят ровно эти двое. Проверка защищает от
// подстановки чужого botUserId или userId в запрос плагина.
func (s *MattermostService) verifyDMScope(settings *models.RealmMattermost, scope models.PluginScope) error {
	if s.most == nil || s.most.Client == nil {
		return models.ErrChannelNotBound
	}
	members, err := s.most.Client.GetChannelMemberIDs(settings.BotToken, scope.ChannelID, settings.BotUserID, scope.MmUserID)
	if err != nil {
		logger.Warn("failed to verify plugin dm scope", logger.ErrAttr(err))
		return models.ErrChannelNotBound
	}
	if len(members) != 2 {
		return models.ErrChannelNotBound
	}
	return nil
}

const (
	// pluginTicketPageSize — размер страницы архива по умолчанию.
	pluginTicketPageSize = 10
	// pluginTicketPageMax — верхняя граница limit из запроса.
	pluginTicketPageMax = 50
)

// pluginPageLimit клампит размер страницы: 0/отрицательное — дефолт, больше
// максимума — максимум.
func pluginPageLimit(limit int) int {
	if limit <= 0 {
		return pluginTicketPageSize
	}
	if limit > pluginTicketPageMax {
		return pluginTicketPageMax
	}
	return limit
}
