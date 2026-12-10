package mattermost

import (
	"context"
	"fmt"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/services/catalog"
	"github.com/Alexander272/IssueTrack/backend/pkg/logger"
	"github.com/google/uuid"
)

// PluginContext возвращает контекст канала плагина: реалм (по привязке канала
// либо по боту личного диалога), справочники и пользователя (с автосозданием
// при первом обращении). Канал, не привязанный ни к одному реалму (или с
// неактивной привязкой), — не ошибка: возвращается ответ с Bound=false, чтобы
// webapp просто скрыл иконку.
func (s *MattermostService) PluginContext(ctx context.Context, scope models.PluginScope) (*models.PluginContextResult, error) {
	settings, err := s.resolvePluginSettings(ctx, scope)
	if err != nil {
		return &models.PluginContextResult{Bound: false}, nil
	}

	realmName, categories, sites, groups, err := s.pluginRealmData(ctx, settings.RealmID)
	if err != nil {
		return nil, err
	}

	user, err := s.resolveOrCreateUser(ctx, settings.RealmID, scope.MmUserID, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve user: %w", err)
	}

	// Роли и списки — зеркало веб-формы создания: isManager (начальник области
	// ИЛИ управляет группой) открывает «Расширенные настройки», наличие групп
	// членства — секцию исполнителя «Заказчик». Ошибки загрузки не роняют
	// контекст: пользователь просто увидит базовую форму (права всё равно
	// финально проверяет TicketService.Create). Исполнитель (участник групп)
	// теперь может выбрать исполнителя, приоритет и срок — как в веб-форме.
	supervisor := s.isRealmSupervisor(ctx, user.ID, settings.RealmID)
	isManager := supervisor
	memberGroups, err := s.groups.GetMemberGroups(ctx, user.ID, &settings.RealmID)
	if err != nil {
		logger.Warn("plugin context: failed to get member groups",
			logger.StringAttr("user_id", user.ID.String()),
			logger.StringAttr("realm_id", settings.RealmID.String()),
			logger.ErrAttr(err))
		memberGroups = nil
	}
	managedGroups, err := s.groups.GetManagedGroups(ctx, user.ID, &settings.RealmID)
	if err != nil {
		logger.Warn("plugin context: failed to get managed groups",
			logger.StringAttr("user_id", user.ID.String()),
			logger.StringAttr("realm_id", settings.RealmID.String()),
			logger.ErrAttr(err))
		managedGroups = nil
	}
	if len(managedGroups) > 0 {
		isManager = true
	}

	// Список категорий в контексте кэшируется на реалм целиком (вместе со
	// скрытыми). Безгрупповому заказчику сужаем его здесь: скрытые категории и
	// категории скрытых разделов ему не показываем.
	if !isManager && len(memberGroups) == 0 {
		categories = catalog.FilterVisibleCategories(categories)
	}

	executors := s.pluginMembers(ctx, settings.RealmID, models.MembershipExecutors)
	customers := s.pluginMembers(ctx, settings.RealmID, models.MembershipAll)

	var calData *models.CalendarData
	if s.calendar != nil {
		var err error
		calData, err = s.calendar.Data(ctx, nil)
		if err != nil {
			logger.Warn("plugin context: failed to get production calendar",
				logger.StringAttr("realm_id", settings.RealmID.String()),
				logger.ErrAttr(err))
			calData = nil
		}
	}

	return &models.PluginContextResult{
		Bound:          true,
		RealmID:        settings.RealmID,
		RealmName:      realmName,
		User:           models.PluginUser{ID: user.ID, Username: user.Username, SiteID: user.SiteID},
		Categories:     categories,
		Sites:          sites,
		IsManager:      isManager,
		IsRealmAdmin:   supervisor,
		MemberGroupIds: memberGroups,
		Groups:         groups,
		Executors:      executors,
		Customers:      customers,
		Calendar:       calData,
	}, nil
}

// PluginDM возвращает личный диалог Mattermost-пользователя с ботом реалма.
// Нужен иконке в App Bar: её модалка открывается из любого канала, а работает с
// DM-каналом бота, id которого клиент не знает (в отличие от id пользователя).
//
// Реалм определяется по боту, а не по пользователю: у свежего сотрудника
// системной учётки ещё нет, и она появится только при следующем обращении к
// /plugin/context (там её создаёт resolveOrCreateUser). DM-канал создаётся
// идемпотентно (CreateDirectChannel возвращает существующий).
func (s *MattermostService) PluginDM(ctx context.Context, mmUserID string) (*models.PluginDMResult, error) {
	if mmUserID == "" {
		return nil, models.ErrInvalidInput
	}
	if s.most == nil || s.most.Client == nil {
		return nil, models.ErrChannelNotBound
	}

	settings, err := s.resolveDMIntegration(ctx, mmUserID)
	if err != nil {
		return nil, err
	}

	channelID, err := s.most.Client.GetDMChannel(settings.BotToken, settings.BotUserID, mmUserID)
	if err != nil {
		return nil, fmt.Errorf("failed to get dm channel: %w", err)
	}

	return &models.PluginDMResult{ChannelID: channelID, BotUserID: settings.BotUserID}, nil
}

// resolveDMIntegration выбирает интеграцию, к боту которой относится диалог.
// Сначала — реалм известного пользователя (мультиреалм). Затем — единственная
// активная интеграция: у свежего пользователя системной учётки нет, и реалм
// берётся по боту. Несколько активных интеграций при неизвестном пользователе
// неоднозначны — считаем канал непривязанным.
func (s *MattermostService) resolveDMIntegration(ctx context.Context, mmUserID string) (*models.RealmMattermost, error) {
	if user, err := s.users.GetByMattermostID(ctx, mmUserID); err == nil {
		if settings, err := s.repo.GetByUserID(ctx, user.ID); err == nil && settings.IsActive {
			return settings, nil
		}
	}

	active, err := s.repo.GetActive(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get active integrations: %w", err)
	}
	if len(active) != 1 {
		return nil, models.ErrChannelNotBound
	}
	return active[0], nil
}

// pluginMembers возвращает пользователей реалма по членству для селектов формы
// плагина (исполнители/заказчики). Ошибка не роняет контекст — список пуст.
func (s *MattermostService) pluginMembers(ctx context.Context, realmID uuid.UUID, membership models.MembershipFilter) []models.PluginMemberShort {
	users, err := s.users.GetByMembership(ctx, realmID, membership)
	if err != nil {
		logger.Warn("plugin context: failed to get members",
			logger.StringAttr("realm_id", realmID.String()),
			logger.StringAttr("membership", string(membership)),
			logger.ErrAttr(err))
		return nil
	}
	list := make([]models.PluginMemberShort, 0, len(users))
	for _, u := range users {
		if u == nil {
			continue
		}
		var mmID string
		if u.MattermostID != nil {
			mmID = *u.MattermostID
		}
		list = append(list, models.PluginMemberShort{
			ID:             u.ID,
			Username:       u.Username,
			FirstName:      u.FirstName,
			LastName:       u.LastName,
			Email:          u.Email,
			InternalNumber: u.InternalNumber,
			MattermostID:   mmID,
		})
	}
	return list
}

// pluginRealmData отдаёт название реалма и его общие справочники (категории,
// площадки, группы). Они одинаковы для всех пользователей реалма, поэтому
// кэшируются, чтобы всплеск /plugin/context не перечитывал их из БД на каждый запрос.
func (s *MattermostService) pluginRealmData(ctx context.Context, realmID uuid.UUID) (string, []*models.Category, []*models.Site, []models.GroupShort, error) {
	if ent, ok := s.pluginCache.getRealm(realmID); ok {
		return ent.realmName, ent.categories, ent.sites, ent.groups, nil
	}

	realm, err := s.realms.GetByID(ctx, &models.GetRealmByIdDTO{ID: realmID})
	if err != nil {
		return "", nil, nil, nil, fmt.Errorf("failed to get realm: %w", err)
	}

	categories, err := s.categories.Get(ctx, &models.GetCategoriesDTO{RealmID: realmID, IncludeHidden: true})
	if err != nil {
		return "", nil, nil, nil, fmt.Errorf("failed to get categories: %w", err)
	}

	sites, err := s.sites.Get(ctx, &models.GetSitesDTO{})
	if err != nil {
		return "", nil, nil, nil, fmt.Errorf("failed to get sites: %w", err)
	}

	groups, err := s.groups.Get(ctx, &models.GetGroupsDTO{RealmID: &realmID})
	if err != nil {
		return "", nil, nil, nil, fmt.Errorf("failed to get groups: %w", err)
	}
	groupShorts := make([]models.GroupShort, 0, len(groups))
	for _, g := range groups {
		if g == nil {
			continue
		}
		groupShorts = append(groupShorts, models.GroupShort{ID: g.ID, Name: g.Name, DefaultAssigneeID: g.DefaultAssigneeID})
	}

	s.pluginCache.setRealm(realmID, realm.Name, categories, sites, groupShorts)
	return realm.Name, categories, sites, groupShorts, nil
}
