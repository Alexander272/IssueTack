package mattermost

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"github.com/Alexander272/IssueTrack/backend/internal/events"
	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/pkg/error_bot"
	"github.com/Alexander272/IssueTrack/backend/pkg/logger"
	"github.com/google/uuid"
)

// userSiteByID возвращает привязанную площадку пользователя из списка (системные
// пользователи уже содержат SiteID после чтения из БД).
func userSiteByID(users []*models.UserData, id uuid.UUID) *string {
	for _, u := range users {
		if u.ID == id {
			return u.SiteID
		}
	}
	return nil
}

// userSourceByID возвращает источник пользователя из списка. Пустое значение и
// отсутствие записи трактуются как keycloak — так же нормализует источник
// userRepo (mapUserSource), поэтому веб-ссылка таким пользователям
// разрешена (с поправкой на coarse-право).
func userSourceByID(users []*models.UserData, id uuid.UUID) models.UserSource {
	for _, u := range users {
		if u.ID == id {
			if u.Source == "" {
				return models.UserSourceKeycloak
			}
			return u.Source
		}
	}
	return models.UserSourceKeycloak
}

// ensureRealmMembership добавляет пользователя в realm с ролью «user», если он
// там ещё не состоит, и публикует событие политики (перезагрузка Casbin + аудит),
// чтобы новая привязка user→realm→role стала доступна для проверки прав сразу же.
// Возвращает ошибку, если роль «user» не найдена или вставка не удалась; если
// пользователь уже в realm — успех без события.
func (s *MattermostService) ensureRealmMembership(ctx context.Context, m *models.RealmMembershipDTO) error {
	ur, urErr := s.userRealms.GetByUserAndRealm(ctx, m.UserID, m.RealmID)
	if urErr == nil && ur != nil {
		return nil
	}

	roleID, err := s.roles.GetIDBySlug(ctx, m.RealmID, "user")
	if err != nil {
		return fmt.Errorf("failed to get default role: %w", err)
	}

	if err := s.userRealms.CreateSeveral(ctx, nil, []*models.UserRealmDTO{
		{UserID: m.UserID, RealmID: m.RealmID, RoleID: &roleID, IsActive: true},
	}); err != nil {
		return fmt.Errorf("failed to add user to realm: %w", err)
	}

	event := events.PolicyEvent{
		ChangedBy:     m.ActorID,
		ChangedByName: m.ActorName,
		Action:        "add_user_realm",
		EntityType:    "users",
		EntityID:      &m.UserID,
		RealmID:       &m.RealmID,
	}
	if err := event.SetNewValues(map[string]any{
		"realmId": m.RealmID,
		"role":    "user",
	}); err != nil {
		error_bot.BestEffort("failed to set audit new values after adding user to realm", err,
			map[string]string{"user_id": m.UserID.String(), "realm_id": m.RealmID.String()})
	}
	s.eventBus.Notify(event)

	return nil
}

// ensureKnownUserRealm готовит уже сопоставленного по mattermost_id пользователя:
// при необходимости проставляет площадку и гарантирует членство в realm.
// В отличие от ensureLinkAndRealm не трогает mattermost_id — он уже совпадает по
// определению fast-path, поэтому запись в БД давала бы только обновление
// updated_at на каждый вызов (например, /plugin/context при каждом переключении
// канала), создавая мёртвые кортежи без изменения данных.
func (s *MattermostService) ensureKnownUserRealm(ctx context.Context, m *models.RealmMembershipDTO, siteID *uuid.UUID) {
	if siteID != nil {
		if err := s.users.UpdateMMAndSite(ctx, nil, &models.UserDataDTO{
			ID:     m.UserID,
			SiteID: siteID,
		}); err != nil {
			logger.Warn("failed to update user site", logger.ErrAttr(err))
		}
	}
	if err := s.ensureRealmMembership(ctx, m); err != nil {
		logger.Warn("failed to add user to realm", logger.ErrAttr(err))
	}
}

// ensureLinkAndRealm привязывает системного пользователя к его Mattermost
// userID (через users.mattermost_id), добавляет его в realm с ролью «user»,
// если он там ещё не состоит, и обновляет site_id, если он передан. Ошибки
// некритичны (только логируются), чтобы не прерывать основной поток
// сопоставления пользователя.
func (s *MattermostService) ensureLinkAndRealm(ctx context.Context, m *models.RealmMembershipDTO, mmUserID string, siteID *uuid.UUID) {
	mmCopy := mmUserID
	if err := s.users.UpdateMMAndSite(ctx, nil, &models.UserDataDTO{
		ID:           m.UserID,
		MattermostID: &mmCopy,
		SiteID:       siteID,
	}); err != nil {
		logger.Warn("failed to update mattermost id/site", logger.ErrAttr(err))
	}
	if err := s.ensureRealmMembership(ctx, m); err != nil {
		logger.Warn("failed to add user to realm", logger.ErrAttr(err))
	}
}

// matchByEmail ищет системного пользователя по email (без учёта регистра).
func matchByEmail(sysUsers []*models.UserData, email string) (bool, uuid.UUID, string) {
	if email == "" {
		return false, uuid.Nil, ""
	}
	for _, u := range sysUsers {
		if u.Email != "" && strings.EqualFold(u.Email, email) {
			return true, u.ID, u.Username
		}
	}
	return false, uuid.Nil, ""
}

// matchByUsername ищет системного пользователя по username (без учёта регистра).
func matchByUsername(sysUsers []*models.UserData, username string) (bool, uuid.UUID, string) {
	if username == "" {
		return false, uuid.Nil, ""
	}
	for _, u := range sysUsers {
		if u.Username != "" && strings.EqualFold(u.Username, username) {
			return true, u.ID, u.Username
		}
	}
	return false, uuid.Nil, ""
}

// buildFIO приводит «Имя Фамилия» к единому нижнему регистру и убирает лишние
// пробелы — чтобы сравнивать записи о людях из разных источников независимо
// от регистра написания.
func buildFIO(firstName, lastName string) string {
	return strings.ToLower(strings.TrimSpace(firstName + " " + lastName))
}

// lastNamePhoneLabelRe — хвостовая надпись перед телефоном, которую добавляют к фамилии:
// «тел.», «телефон», «моб.», «phone», «ext».
var lastNamePhoneLabelRe = regexp.MustCompile(`(?i)\s*(?:тел|телефон|моб|phone|ext)\s*\.?\s*$`)

// cleanMMLastName очищает фамилию Mattermost от «хвостов» с цифрами, которые пользователи
// дописывают в last_name: телефон («Иванов +7 999 123-45-67», «Иванов, тел. 89991234567»)
// или внутренние номера в скобках («Хасанова (603, 604)»).
// Отрезает всё от первого символа, который цифра или «+», затем снимает хвостовые
// разделители и надписи (тел/телефон/моб/phone/ext). Если после обрезки ничего не
// осталось (вся фамилия — телефон), возвращает исходное значение, чтобы не создавать
// пользователя без фамилии. В отличие от Keycloak-синка (extractInternalNumber) номера
// из скобок не сохраняются: для пользователей из Mattermost внутренний номер не заводится.
func cleanMMLastName(lastName string) string {
	trimmed := strings.TrimSpace(lastName)
	cut := strings.IndexFunc(trimmed, func(r rune) bool {
		return r == '+' || unicode.IsDigit(r)
	})
	if cut < 0 {
		return trimmed
	}

	head := trimmed[:cut]
	for {
		head = lastNamePhoneLabelRe.ReplaceAllString(head, "")
		head = strings.TrimSpace(strings.Trim(head, " \t,;:-–—()[]"))
		head = strings.Join(strings.Fields(head), " ")
		if lastNamePhoneLabelRe.MatchString(head) {
			continue
		}
		break
	}
	if head == "" {
		return trimmed
	}
	return head
}
