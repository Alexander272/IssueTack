package mattermost

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/pkg/logger"
	"github.com/google/uuid"
	"github.com/mattermost/mattermost/server/public/model"
)

// syncRealmUsers — общее ядро синхронизации: сопоставляет пользователей
// Mattermost с системными (по mattermost_id, затем email, username и ФИО),
// создаёт недостающих и распространяет active/deactivated. actor идёт в аудит.
func (s *MattermostService) syncRealmUsers(ctx context.Context, realmID uuid.UUID, actor *models.Actor, teamNames []string) (*SyncUsersResult, error) {
	settings, err := s.repo.GetByRealm(ctx, realmID)
	if err != nil {
		return nil, fmt.Errorf("failed to get mattermost settings: %w", err)
	}
	if !settings.IsActive || settings.BotToken == "" {
		return nil, fmt.Errorf("%w: интеграция Mattermost не настроена", models.ErrInvalidInput)
	}

	mmUsers, err := s.fetchMMUsers(settings.BotToken, teamNames)
	if err != nil {
		return nil, err
	}

	// GetAllUsers забирает из Mattermost только активных пользователей, поэтому
	// деактивированный в MM сотрудник оставался активным локально и продолжал
	// попадать в селекты заказчика/исполнителя. Отдельный запрос неактивных
	// нужен, чтобы синк снимал флаг у уже связанных учётных записей.
	// Ошибка не валит синк: импорт активных пользователей важнее.
	inactiveMM, err := s.most.Client.GetInactiveUsers(settings.BotToken)
	if err != nil {
		logger.Warn("failed to get inactive mattermost users", logger.ErrAttr(err))
	}

	sysUsers, err := s.users.GetAll(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to get system users: %w", err)
	}

	sysByEmail := make(map[string]*models.UserData, len(sysUsers))
	sysByUsername := make(map[string]*models.UserData, len(sysUsers))
	sysByFIO := make(map[string]*models.UserData, len(sysUsers))
	for _, u := range sysUsers {
		if u.Email != "" {
			sysByEmail[strings.ToLower(u.Email)] = u
		}
		if u.Username != "" {
			sysByUsername[strings.ToLower(u.Username)] = u
		}
		if key := buildFIO(u.FirstName, u.LastName); key != "" {
			sysByFIO[key] = u
		}
	}

	result := &SyncUsersResult{}
	seen := make(map[string]struct{}, len(mmUsers))

	for _, mmU := range mmUsers {
		// Список по командам может включать деактивированных — для всех пользователей
		// их отсекает syncFilter в GetAllUsers, здесь проверка повторяется явно.
		if mmU.DeleteAt != 0 {
			continue
		}
		if _, ok := seen[mmU.Id]; ok {
			continue
		}
		seen[mmU.Id] = struct{}{}

		existing, existingErr := s.users.GetByMattermostID(ctx, mmU.Id)
		if existingErr == nil {
			// Возвращённого в MM сотрудника снова можно выбирать заказчиком:
			// локальный флаг должен подняться на той же синхронизации.
			if existing.Source.IsFromMattermost() && !existing.IsActive {
				if err := s.setLocalUserActive(ctx, existing, true, actor); err != nil {
					logger.Warn("failed to reactivate local mattermost user",
						logger.StringAttr("mm_user_id", mmU.Id),
						logger.StringAttr("user_id", existing.ID.String()),
						logger.ErrAttr(err),
					)
					result.Failed++
				} else {
					result.Reactivated++
				}
			}
			if err := s.ensureRealmMembership(ctx, &models.RealmMembershipDTO{
				RealmID:   realmID,
				UserID:    existing.ID,
				ActorID:   actor.ID,
				ActorName: actor.Name,
			}); err != nil {
				logger.Warn("failed to add user to realm",
					logger.StringAttr("mm_user_id", mmU.Id),
					logger.ErrAttr(err),
				)
				result.Failed++
			} else {
				result.Linked++
			}
			continue
		}

		matched := false

		if mmU.Email != "" {
			if sysU, ok := sysByEmail[strings.ToLower(mmU.Email)]; ok {
				s.ensureLinkAndRealm(ctx, &models.RealmMembershipDTO{
					RealmID:   realmID,
					UserID:    sysU.ID,
					ActorID:   actor.ID,
					ActorName: actor.Name,
				}, mmU.Id, nil)
				result.Linked++
				matched = true
			}
		}

		if !matched && mmU.Username != "" {
			if sysU, ok := sysByUsername[strings.ToLower(mmU.Username)]; ok {
				s.ensureLinkAndRealm(ctx, &models.RealmMembershipDTO{
					RealmID:   realmID,
					UserID:    sysU.ID,
					ActorID:   actor.ID,
					ActorName: actor.Name,
				}, mmU.Id, nil)
				result.Linked++
				matched = true
			}
		}

		if !matched {
			if fio := buildFIO(mmU.FirstName, cleanMMLastName(mmU.LastName)); fio != "" {
				if sysU, ok := sysByFIO[fio]; ok {
					s.ensureLinkAndRealm(ctx, &models.RealmMembershipDTO{
						RealmID:   realmID,
						UserID:    sysU.ID,
						ActorID:   actor.ID,
						ActorName: actor.Name,
					}, mmU.Id, nil)
					result.Linked++
					matched = true
				}
			}
		}

		if matched {
			continue
		}

		newUserID := uuid.New()
		mattermostID := mmU.Id
		userDTO := &models.UserDataDTO{
			ID:           newUserID,
			MattermostID: &mattermostID,
			Username:     mmU.Username,
			FirstName:    mmU.FirstName,
			LastName:     cleanMMLastName(mmU.LastName),
			Email:        mmU.Email,
			IsActive:     true,
			Source:       models.UserSourceMattermost,
		}
		if err := s.users.CreateSeveral(ctx, nil, []*models.UserDataDTO{userDTO}); err != nil {
			logger.Warn("failed to create user from mattermost",
				logger.StringAttr("mm_user_id", mmU.Id),
				logger.ErrAttr(err),
			)
			result.Failed++
			continue
		}
		if err := s.ensureRealmMembership(ctx, &models.RealmMembershipDTO{
			RealmID:   realmID,
			UserID:    newUserID,
			ActorID:   actor.ID,
			ActorName: actor.Name,
		}); err != nil {
			logger.Warn("failed to add user to realm",
				logger.StringAttr("mm_user_id", mmU.Id),
				logger.ErrAttr(err),
			)
			// Пользователь создан, но в realm не добавлен: для вызывающего это
			// неудача, поэтому в Created он не попадает — счётчики взаимоисключающие.
			result.Failed++
			continue
		}
		result.Created++
	}

	// Деактивированные в Mattermost: снимаем флаг только у локальных записей,
	// созданных из Mattermost. Пользователи Keycloak остаются под управлением
	// Keycloak — их активность перезаписывалась бы следующим keycloak-синком.
	seenInactive := make(map[string]struct{}, len(inactiveMM))
	for _, mmU := range inactiveMM {
		if mmU.Id == "" || mmU.DeleteAt == 0 {
			continue
		}
		if _, ok := seenInactive[mmU.Id]; ok {
			continue
		}
		seenInactive[mmU.Id] = struct{}{}

		existing, err := s.users.GetByMattermostID(ctx, mmU.Id)
		if err != nil {
			if !errors.Is(err, models.ErrNotFound) {
				logger.Warn("failed to find local user for inactive mattermost user",
					logger.StringAttr("mm_user_id", mmU.Id),
					logger.ErrAttr(err),
				)
				result.Failed++
			}
			continue
		}
		if !existing.Source.IsFromMattermost() || !existing.IsActive {
			continue
		}
		if err := s.setLocalUserActive(ctx, existing, false, actor); err != nil {
			logger.Warn("failed to deactivate local mattermost user",
				logger.StringAttr("mm_user_id", mmU.Id),
				logger.StringAttr("user_id", existing.ID.String()),
				logger.ErrAttr(err),
			)
			result.Failed++
			continue
		}
		result.Deactivated++
	}

	logger.Info("mattermost users synced",
		logger.StringAttr("realm_id", realmID.String()),
		logger.Int32Attr("created", int32(result.Created)),
		logger.Int32Attr("linked", int32(result.Linked)),
		logger.Int32Attr("failed", int32(result.Failed)),
		logger.Int32Attr("deactivated", int32(result.Deactivated)),
		logger.Int32Attr("reactivated", int32(result.Reactivated)),
	)

	return result, nil
}

// fetchMMUsers получает список пользователей Mattermost для синка. Если
// переданы названия команд — берутся их участники (по одной команде за раз,
// ошибки по отдельным командам не прерывают остальные); иначе — все пользователи.
func (s *MattermostService) fetchMMUsers(botToken string, teamNames []string) ([]*model.User, error) {
	var mmUsers []*model.User

	if len(teamNames) > 0 {
		for _, teamName := range teamNames {
			team, err := s.most.Client.GetTeamByName(botToken, teamName)
			if err != nil {
				logger.Warn("failed to get team by name",
					logger.StringAttr("team", teamName),
					logger.ErrAttr(err),
				)
				continue
			}
			users, err := s.most.Client.GetUsersInTeam(botToken, team.Id)
			if err != nil {
				logger.Warn("failed to get users in team",
					logger.StringAttr("team", teamName),
					logger.ErrAttr(err),
				)
				continue
			}
			mmUsers = append(mmUsers, users...)
		}
	} else {
		var err error
		mmUsers, err = s.most.Client.GetAllUsers(botToken)
		if err != nil {
			return nil, fmt.Errorf("failed to get mattermost users: %w", err)
		}
	}

	return mmUsers, nil
}
