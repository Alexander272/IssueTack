package mattermost

import (
	"context"
	"fmt"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/pkg/logger"
	"github.com/Alexander272/IssueTrack/backend/pkg/mattermost"
	"github.com/google/uuid"
	"github.com/mattermost/mattermost/server/public/model"
)

type recentTicket struct {
	id        uuid.UUID
	createdAt time.Time
}

// dialogCustomersWarnThreshold — с какого числа пользователей пишем предупреждение
// в лог. Сам селект не ограничиваем: у диалогов Mattermost нет документированного
// предела на число опций, но очень длинный список на мобильных неудобен.
const dialogCustomersWarnThreshold = 300

// customerLabel собирает подпись заказчика для селекта в том же виде, что и веб-форма
// («Фамилия Имя (username)»), но без пустых скобок, если ФИО или username отсутствуют.
func customerLabel(u *models.UserData) string {
	name := models.PersonName(u.LastName, u.FirstName)
	switch {
	case name == "":
		return u.Username
	case u.Username == "" || u.Username == name:
		return name
	default:
		return fmt.Sprintf("%s (%s)", name, u.Username)
	}
}

// canPickOwner повторяет правило веб-формы: заказчика выбирают менеджеры
// (администраторы realm и управляющие группами) и исполнители (участники групп).
// Чистому заявителю поле не нужно — заявка его и так создаётся на себя.
func (s *MattermostService) canPickOwner(ctx context.Context, userID, realmID uuid.UUID) bool {
	isRealmAdmin := s.isRealmSupervisor(ctx, userID, realmID)

	managedGroups, err := s.groups.GetManagedGroups(ctx, userID, &realmID)
	if err != nil {
		logger.Warn("failed to get managed groups for owner picker",
			logger.StringAttr("user_id", userID.String()),
			logger.ErrAttr(err),
		)
	}
	memberGroups, err := s.groups.GetMemberGroups(ctx, userID, &realmID)
	if err != nil {
		logger.Warn("failed to get member groups for owner picker",
			logger.StringAttr("user_id", userID.String()),
			logger.ErrAttr(err),
		)
	}

	isManager := isRealmAdmin || len(managedGroups) > 0
	isExecutor := !isManager && len(memberGroups) > 0
	return isManager || isExecutor
}

// canSeeHiddenCategories — видимость скрытых категорий/разделов в диалоге
// создания заявки: правило то же, что у выбора заказчика (canPickOwner) —
// менеджеры (админ реалма, управляющие группами) и исполнители (участники групп)
// видят скрытое, безгрупповой заказчик — нет.
func (s *MattermostService) canSeeHiddenCategories(ctx context.Context, mmUserID string, realmID uuid.UUID) bool {
	if mmUserID == "" {
		return false
	}
	user, err := s.resolveOrCreateUser(ctx, realmID, mmUserID, nil)
	if err != nil {
		logger.Warn("failed to resolve user for category visibility",
			logger.StringAttr("realm_id", realmID.String()),
			logger.StringAttr("mm_user_id", mmUserID),
			logger.ErrAttr(err),
		)
		return false
	}
	return s.canPickOwner(ctx, user.ID, realmID)
}

// ownerSelectElement строит select «Заказчик» для диалога создания заявки. Поле
// показывается только тем, кто видит его в веб-форме (см. canPickOwner — менеджеры
// и исполнители), и только если в realm есть хотя бы один активный пользователь.
// Как и в веб-форме, поле необязательное; значение элемента — UUID пользователя,
// который на сабмите проверяется на принадлежность realm (см. dialogOwnerID).
func (s *MattermostService) ownerSelectElement(ctx context.Context, realmID uuid.UUID, mmUserID string) *mattermost.DialogElement {
	if mmUserID == "" {
		return nil
	}

	user, err := s.resolveOrCreateUser(ctx, realmID, mmUserID, nil)
	if err != nil {
		logger.Warn("failed to resolve user for owner picker",
			logger.StringAttr("realm_id", realmID.String()),
			logger.StringAttr("mm_user_id", mmUserID),
			logger.ErrAttr(err),
		)
		return nil
	}

	if !s.canPickOwner(ctx, user.ID, realmID) {
		return nil
	}

	users, err := s.users.GetAll(ctx, &realmID)
	if err != nil {
		logger.Warn("failed to load users for owner picker",
			logger.StringAttr("realm_id", realmID.String()),
			logger.ErrAttr(err),
		)
		return nil
	}

	active := make([]*models.UserData, 0, len(users))
	for _, u := range users {
		if u.IsActive {
			active = append(active, u)
		}
	}

	if len(active) == 0 {
		return nil
	}
	if len(active) > dialogCustomersWarnThreshold {
		logger.Warn("large user list in ticket dialog",
			logger.StringAttr("realm_id", realmID.String()),
			logger.Int32Attr("users", int32(len(active))),
		)
	}

	opts := make([]*model.PostActionOptions, 0, len(active))
	for _, u := range active {
		opts = append(opts, &model.PostActionOptions{Text: customerLabel(u), Value: u.ID.String()})
	}

	return &mattermost.DialogElement{
		DisplayName: "Заказчик",
		Name:        "ownerId",
		Type:        "select",
		Placeholder: "Не указан",
		Options:     opts,
		Optional:    true,
	}
}

// dialogOwnerID разбирает значение поля ownerId из сабмита диалога. Значение
// приходит из клиента, поэтому проверяем всё, что проверяет ownerSelectElement:
// право нажать на выбор заказчика (canPickOwner) и то, что заказчик — активный
// пользователь realm. TicketService.Create членство в realm не проверяет
// (только OwnerID != nil), поэтому без этих проверок можно было бы подсунуть
// произвольного пользователя. Любая неудача не является ошибкой диалога: заявка
// просто уходит на создателя (owner = creator).
func (s *MattermostService) dialogOwnerID(ctx context.Context, realmID uuid.UUID, submitterID uuid.UUID, raw any) *uuid.UUID {
	rawID, ok := raw.(string)
	if !ok || rawID == "" {
		return nil
	}

	id, err := uuid.Parse(rawID)
	if err != nil {
		logger.Warn("dialog ownerId is not uuid",
			logger.StringAttr("realm_id", realmID.String()),
			logger.StringAttr("owner_raw", rawID),
		)
		return nil
	}

	if !s.canPickOwner(ctx, submitterID, realmID) {
		logger.Warn("dialog ownerId submitted by user without owner picker",
			logger.StringAttr("realm_id", realmID.String()),
			logger.StringAttr("user_id", submitterID.String()),
		)
		return nil
	}

	users, err := s.users.GetAll(ctx, &realmID)
	if err != nil {
		logger.Warn("failed to validate dialog ownerId",
			logger.StringAttr("realm_id", realmID.String()),
			logger.ErrAttr(err),
		)
		return nil
	}

	active := make([]*models.UserData, 0, len(users))
	for _, u := range users {
		if u.IsActive {
			active = append(active, u)
		}
	}

	for _, c := range active {
		if c.ID == id {
			return &id
		}
	}

	logger.Warn("dialog ownerId not in realm users",
		logger.StringAttr("realm_id", realmID.String()),
		logger.StringAttr("owner_id", id.String()),
	)
	return nil
}

// dialogManagerState определяет, является ли пользователь (по MM id) менеджером
// или исполнителем области в контексте диалога создания заявки: менеджер —
// начальник области (realm-wide) или управляющий хотя бы одной группой,
// исполнитель — участник хотя одной группы. Оба статуса открывают расширенные
// поля (приоритет/исполнитель); у чистого заявителя без групп их нет.
func (s *MattermostService) dialogManagerState(ctx context.Context, realmID uuid.UUID, mmUserID string) (bool, bool, error) {
	user, err := s.resolveOrCreateUser(ctx, realmID, mmUserID, nil)
	if err != nil {
		return false, false, err
	}
	isManager := s.isRealmSupervisor(ctx, user.ID, realmID)
	if !isManager {
		managed, err := s.groups.GetManagedGroups(ctx, user.ID, &realmID)
		if err != nil {
			return false, false, err
		}
		isManager = len(managed) > 0
	}
	memberGroups, err := s.groups.GetMemberGroups(ctx, user.ID, &realmID)
	if err != nil {
		return false, false, err
	}
	isExecutor := !isManager && len(memberGroups) > 0
	return isManager, isExecutor, nil
}

// dialogPriorityOptions собирает опции селекта приоритета для диалога создания
// заявки: значение элемента — snake_case-приоритет, текст — человекочитаемая
// подпись, как в веб-форме (PRIORITY_MAP).
func dialogPriorityOptions() []*model.PostActionOptions {
	return []*model.PostActionOptions{
		{Text: "Низкий", Value: "low"},
		{Text: "Средний", Value: "medium"},
		{Text: "Высокий", Value: "high"},
		{Text: "Критичный", Value: "urgent"},
	}
}

// dialogPriorityElement строит select «Приоритет» для диалога создания заявки.
// Поле доступно менеджерам и исполнителям (см. dialogManagerState) — у чистого
// заявителя без групп секция не рендерится вовсе.
func (s *MattermostService) dialogPriorityElement() *mattermost.DialogElement {
	return &mattermost.DialogElement{
		DisplayName: "Приоритет",
		Name:        "priority",
		Type:        "select",
		Options:     dialogPriorityOptions(),
		Optional:    true,
	}
}

// dialogAssigneeElement строит select «Исполнитель» для диалога создания
// заявки. Список — исполнители realm (участники групп, MembershipExecutors):
// любой активный исполнитель может быть назначен исполнителем заявки (выбор
// валидируется в TicketService.Create — validateRealmExecutor). Пустой список —
// невалидный элемент, поле не показываем.
func (s *MattermostService) dialogAssigneeElement(ctx context.Context, realmID uuid.UUID) *mattermost.DialogElement {
	executors, err := s.users.GetByMembership(ctx, realmID, models.MembershipExecutors)
	if err != nil {
		logger.Warn("failed load executors for dialog assignee",
			logger.StringAttr("realm_id", realmID.String()),
			logger.ErrAttr(err),
		)
		return nil
	}
	active := make([]*models.UserData, 0, len(executors))
	for _, u := range executors {
		if u != nil && u.IsActive {
			active = append(active, u)
		}
	}
	if len(active) == 0 {
		return nil
	}
	opts := make([]*model.PostActionOptions, 0, len(active))
	for _, u := range active {
		opts = append(opts, &model.PostActionOptions{Text: customerLabel(u), Value: u.ID.String()})
	}
	return &mattermost.DialogElement{
		DisplayName: "Исполнитель",
		Name:        "assigneeId",
		Type:        "select",
		Options:     opts,
		Optional:    true,
	}
}
