package mattermost

import (
	"context"
	"fmt"
	"strings"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/pkg/error_bot"
	"github.com/Alexander272/IssueTrack/backend/pkg/logger"
	"github.com/google/uuid"
)

// handleSync — обработчик команды «синхронизировать [команды]»: запускает
// SyncRealmUsers и отчитывается результатом в DM. Доступна только администратору
// realm; необязательными аргументами можно ограничить синк конкретными командами
// Mattermost. Логика самого сопоставления пользователей живёт в SyncRealmUsers,
// чтобы её же мог вызвать веб (кнопка в настройках realm).
func (s *MattermostService) handleSync(ctx context.Context, ch *mmChannel, message string) error {
	sender, err := s.resolveOrCreateUser(ctx, ch.Settings.RealmID, ch.MmUserID, nil)
	if err != nil {
		return fmt.Errorf("failed to resolve sender: %w", err)
	}

	if !s.isRealmSupervisor(ctx, sender.ID, ch.Settings.RealmID) {
		if err := s.most.DM.Send(ch.Settings.BotToken, ch.Settings.BotUserID, ch.MmUserID,
			"Только администраторы могут синхронизировать пользователей"); err != nil {
			return fmt.Errorf("failed to send no-permission message: %w", err)
		}
		return nil
	}

	teamNames := []string{}
	if parts := syncCommands.FindStringSubmatch(message); len(parts) > 1 && parts[1] != "" {
		for _, t := range strings.Split(parts[1], ",") {
			if t = strings.TrimSpace(t); t != "" {
				teamNames = append(teamNames, t)
			}
		}
	}

	result, err := s.SyncRealmUsers(ctx, ch.Settings.RealmID, &models.Actor{ID: sender.ID, Name: sender.Username}, teamNames)
	if err != nil {
		return err
	}

	msg := fmt.Sprintf("Синхронизация завершена. Создано: %d, привязано: %d, с ошибкой: %d", result.Created, result.Linked, result.Failed)
	if result.Deactivated > 0 || result.Reactivated > 0 {
		msg += fmt.Sprintf(", деактивировано: %d, реактивировано: %d", result.Deactivated, result.Reactivated)
	}
	if err := s.most.DM.Send(ch.Settings.BotToken, ch.Settings.BotUserID, ch.MmUserID, msg); err != nil {
		error_bot.BestEffort("failed to send sync result", err, map[string]string{"mm_user_id": ch.MmUserID})
	}
	return nil
}

// SyncUsersResult — итог импорта пользователей Mattermost в realm.
// Deactivated/Reactivated — изменения активности локальных учётных записей,
// которые уже были связаны с Mattermost (не новые пользователи).
type SyncUsersResult struct {
	Created     int `json:"created"`
	Linked      int `json:"linked"`
	Failed      int `json:"failed"`
	Deactivated int `json:"deactivated"`
	Reactivated int `json:"reactivated"`
}

// setLocalUserActive обновляет флаг активности локальной учётной записи,
// связанной с Mattermost. Остальные поля DTO обязаны нести текущие значения:
// repo.UpdateAccount перезаписывает mattermost_id и internal_number безусловно.
// Realms не передаётся — привязки к realm здесь не меняются, поэтому защита
// кросс-реалмовых прав в UpdateAccount не срабатывает.
func (s *MattermostService) setLocalUserActive(ctx context.Context, user *models.UserData, active bool, actor *models.Actor) error {
	return s.users.UpdateAccount(ctx, &models.UpdateAccountDTO{
		ID:             user.ID,
		IsActive:       active,
		MattermostID:   user.MattermostID,
		InternalNumber: user.InternalNumber,
		Actor:          actor,
	})
}

// SyncRealmUsers — пользовательская точка входа (бот/веб): синхронизация
// разрешена только администратору realm. Пустой teamNames означает «все
// пользователи сервера».
func (s *MattermostService) SyncRealmUsers(ctx context.Context, realmID uuid.UUID, actor *models.Actor, teamNames []string) (*SyncUsersResult, error) {
	if actor == nil || !s.isRealmSupervisor(ctx, actor.ID, realmID) {
		return nil, models.ErrPermissionDenied
	}

	s.syncMu.Lock()
	defer s.syncMu.Unlock()
	return s.syncRealmUsers(ctx, realmID, actor, teamNames)
}

// SyncAllActiveRealms — фоновая синхронизация всех активных интеграций.
// Запускается планировщиком, поэтому проверки прав администратора здесь нет:
// решение принимает сервер, а не пользовательский запрос. Ошибки отдельных
// realm не прерывают остальные и не валят задачу — только логируются.
func (s *MattermostService) SyncAllActiveRealms(ctx context.Context) error {
	s.syncMu.Lock()
	defer s.syncMu.Unlock()

	settings, err := s.repo.GetActive(ctx)
	if err != nil {
		return fmt.Errorf("failed to get active mattermost settings: %w", err)
	}

	actor := &models.Actor{ID: uuid.Nil, Name: "Mattermost sync"}
	failed := 0
	for _, st := range settings {
		if st.BotToken == "" {
			logger.Warn("mattermost auto sync skipped: empty bot token",
				logger.StringAttr("realm_id", st.RealmID.String()))
			failed++
			continue
		}
		result, err := s.syncRealmUsers(ctx, st.RealmID, actor, nil)
		if err != nil {
			error_bot.BestEffort("mattermost auto sync failed", err, map[string]string{"realm_id": st.RealmID.String()})
			failed++
			continue
		}
		logger.Info("mattermost auto sync finished",
			logger.StringAttr("realm_id", st.RealmID.String()),
			logger.Int32Attr("created", int32(result.Created)),
			logger.Int32Attr("linked", int32(result.Linked)),
			logger.Int32Attr("deactivated", int32(result.Deactivated)),
			logger.Int32Attr("reactivated", int32(result.Reactivated)),
		)
	}
	logger.Info("mattermost auto sync completed",
		logger.Int32Attr("realms", int32(len(settings))),
		logger.Int32Attr("failed", int32(failed)),
	)
	return nil
}
