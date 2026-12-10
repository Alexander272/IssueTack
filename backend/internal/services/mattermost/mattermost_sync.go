package mattermost

import (
	"context"
	"fmt"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/pkg/logger"
	"github.com/google/uuid"
)

// resolveOrCreateUser находит или создаёт системного пользователя по userID
// из Mattermost, возвращая его данные (ID, имя и привязанную площадку). Сначала
// ищет уже сохранённую связку; если её нет — пытается сопоставить с существующим
// пользователем (по email, username или ФИО) и при неудаче создаёт нового.
// Реализовано так, чтобы внешний Mattermost-пользователь всегда мог создавать
// заявки без ручной регистрации в системе.
func (s *MattermostService) resolveOrCreateUser(ctx context.Context, realmID uuid.UUID, mmUserID string, siteID *uuid.UUID) (*models.UserData, error) {
	existing, err := s.users.GetByMattermostID(ctx, mmUserID)
	if err == nil {
		s.ensureKnownUserRealm(ctx, &models.RealmMembershipDTO{
			RealmID:   realmID,
			UserID:    existing.ID,
			ActorID:   existing.ID,
			ActorName: existing.Username,
		}, siteID)
		return existing, nil
	}

	settings, err := s.repo.GetByRealm(ctx, realmID)
	if err != nil {
		return nil, fmt.Errorf("failed to get realm settings: %w", err)
	}

	mmUser, err := s.most.Client.GetUser(settings.BotToken, mmUserID)
	if err != nil {
		return nil, fmt.Errorf("failed to get mattermost user: %w", err)
	}

	sysUsers, err := s.users.GetAll(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to get system users: %w", err)
	}

	if matched, userID, username := matchByEmail(sysUsers, mmUser.Email); matched {
		s.ensureLinkAndRealm(ctx, &models.RealmMembershipDTO{
			RealmID:   realmID,
			UserID:    userID,
			ActorID:   userID,
			ActorName: username,
		}, mmUser.Id, siteID)
		return &models.UserData{ID: userID, Username: username, SiteID: userSiteByID(sysUsers, userID), Source: userSourceByID(sysUsers, userID)}, nil
	}

	if matched, userID, username := matchByUsername(sysUsers, mmUser.Username); matched {
		s.ensureLinkAndRealm(ctx, &models.RealmMembershipDTO{
			RealmID:   realmID,
			UserID:    userID,
			ActorID:   userID,
			ActorName: username,
		}, mmUser.Id, siteID)
		return &models.UserData{ID: userID, Username: username, SiteID: userSiteByID(sysUsers, userID), Source: userSourceByID(sysUsers, userID)}, nil
	}

	mmFio := buildFIO(mmUser.FirstName, cleanMMLastName(mmUser.LastName))
	if mmFio != "" {
		for _, sysU := range sysUsers {
			if buildFIO(sysU.FirstName, sysU.LastName) == mmFio {
				s.ensureLinkAndRealm(ctx, &models.RealmMembershipDTO{
					RealmID:   realmID,
					UserID:    sysU.ID,
					ActorID:   sysU.ID,
					ActorName: sysU.Username,
				}, mmUser.Id, siteID)
				return sysU, nil
			}
		}
	}

	newUserID := uuid.New()
	mattermostID := mmUser.Id
	userDTO := &models.UserDataDTO{
		ID:           newUserID,
		MattermostID: &mattermostID,
		SiteID:       siteID,
		Username:     mmUser.Username,
		FirstName:    mmUser.FirstName,
		LastName:     cleanMMLastName(mmUser.LastName),
		Email:        mmUser.Email,
		IsActive:     true,
		Source:       models.UserSourceMattermost,
	}
	if err := s.users.CreateSeveral(ctx, nil, []*models.UserDataDTO{userDTO}); err != nil {
		return nil, fmt.Errorf("failed to create user: %w", err)
	}
	if err := s.ensureRealmMembership(ctx, &models.RealmMembershipDTO{
		RealmID:   realmID,
		UserID:    newUserID,
		ActorID:   newUserID,
		ActorName: mmUser.Username,
	}); err != nil {
		logger.Warn("failed to add created user to realm",
			logger.StringAttr("user_id", newUserID.String()),
			logger.StringAttr("realm_id", realmID.String()),
			logger.ErrAttr(err),
		)
	}

	logger.Info("created user from mattermost",
		logger.StringAttr("mm_user_id", mmUserID),
		logger.StringAttr("user_id", newUserID.String()),
	)

	newUser := &models.UserData{
		ID:       newUserID,
		Username: mmUser.Username,
		Source:   models.UserSourceMattermost,
	}
	if siteID != nil {
		value := siteID.String()
		newUser.SiteID = &value
	}

	return newUser, nil
}
