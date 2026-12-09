package tickets

import (
	"context"
	"fmt"
	"strings"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/services/users"
	"github.com/google/uuid"
)

// logPersonName собирает «Фамилия Имя (username)» для журнала активности — тот же
// формат, что в веб-форме выбора заказчика (см. customerLabel), но без пустых скобок.
// При неполных данных — то, что есть; при полностью пустых (запись удалена) — сырой id.
func logPersonName(firstName, lastName, username string, id uuid.UUID) string {
	name := strings.TrimSpace(lastName + " " + firstName)
	switch {
	case name == "" && username == "":
		return id.String()
	case name == "":
		return username
	case username == "" || strings.EqualFold(username, name):
		return name
	default:
		return fmt.Sprintf("%s (%s)", name, username)
	}
}

// logBoolLabel приводит булево значение снапшота к человекочитаемому виду.
func logBoolLabel(raw string) string {
	switch raw {
	case "true":
		return "Да"
	case "false":
		return "Нет"
	default:
		return raw
	}
}

// logEntityName — имя справочной сущности (группа/площадка/категория) для журнала;
// при пустом имени — сырой id.
func logEntityName(name string, id uuid.UUID) string {
	if name != "" {
		return name
	}
	return id.String()
}

// userOrNoneLabel — имя пользователя тикета/подзадачи для журнала; nil — "none".
func userOrNoneLabel(u *models.UserShort) string {
	if u == nil {
		return "none"
	}
	return logPersonName(u.FirstName, u.LastName, u.Username, u.ID)
}

// resolveUserLabel резолвит ФИО пользователя из сырого значения журнала (id или
// "none"). Отсутствие резолвера, ошибка загрузки и не-идентификатор не проваливают
// операцию — возвращается исходное значение.
func resolveUserLabel(ctx context.Context, users users.Users, raw string) string {
	id, err := uuid.Parse(raw)
	if err != nil {
		return raw // "none" или не-идентификатор
	}
	if users == nil {
		return raw
	}
	u, err := users.GetByID(ctx, id)
	if err != nil || u == nil {
		return raw
	}
	return logPersonName(u.FirstName, u.LastName, u.Username, u.ID)
}

// resolveTicketRefLabel резолвит id заявки в снапшоте событий dup_* в «№N» — тот же
// вид, что ticketRef использует для новой стороны связи. Резолв best-effort:
// нет заявки, ошибка загрузки или не-идентификатор ("none") остаются как есть,
// операция из-за журнала не падает. Данные уведомлений не трогаются: там id
// разбираются как uuid.
func (s *TicketService) resolveTicketRefLabel(ctx context.Context, raw string) string {
	if raw == "" || raw == "none" {
		return raw
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return raw
	}
	ticket, err := s.repo.GetByID(ctx, &models.GetTicketByIdDTO{ID: id})
	if err != nil || ticket == nil {
		return raw
	}
	return ticket.Ref()
}

// logValues строит old/new-мапы снапшота журнала из изменений тикета: id
// пользователей/групп/площадок/категорий заменяются именами. Старые значения
// берутся из загруженного тикета, новые — резолвятся по id из change. Ошибки
// резолва не проваливают операцию: в лог уходит исходный id. Уведомления и
// Mattermost продолжают получать исходный []*FieldChange с id — хьюманизация
// касается только снапшота, сохраняемого в БД (там «Вам назначена задача» парсит
// NewVal как uuid и не должен сломаться).
func (s *TicketService) logValues(ctx context.Context, old *models.Ticket, changes []*models.FieldChange) (map[string]string, map[string]string) {
	oldMap := make(map[string]string, len(changes))
	newMap := make(map[string]string, len(changes))
	for _, c := range changes {
		var oldVal, newVal string
		switch c.Tag {
		case models.ActionAssignChanged, models.ActionAssigned,
			models.ActionManagerChanged, models.ActionOwnerChanged:
			oldVal = logTicketUser(old, c.Tag)
			newVal = resolveUserLabel(ctx, s.users, c.NewVal)
		case models.ActionGroupChanged, models.ActionGroupAssigned:
			if old.Group == nil {
				oldVal = "none"
			} else {
				oldVal = logEntityName(old.Group.Name, old.Group.ID)
			}
			newVal = s.resolveGroupLabel(ctx, old, c.NewVal)
		case models.ActionSiteChanged:
			if old.Site == nil {
				oldVal = "none"
			} else {
				oldVal = logEntityName(old.Site.Name, old.Site.ID)
			}
			newVal = s.resolveSiteLabel(ctx, c.NewVal)
		case models.ActionCategoryChanged:
			if old.Category == nil {
				oldVal = "none"
			} else {
				oldVal = logEntityName(old.Category.Name, old.Category.ID)
			}
			newVal = s.resolveCategoryLabel(ctx, old, c.NewVal)
		case models.ActionSubcategoryChanged:
			if old.CategoryModifier == nil {
				oldVal = "none"
			} else {
				oldVal = logEntityName(old.CategoryModifier.Name, old.CategoryModifier.ID)
			}
			newVal = s.resolveCategoryModifierLabel(ctx, old, c.NewVal)
		case models.ActionNotifiersChanged:
			oldVal = logNotifierUsers(old.Notifiers)
			newVal = resolveNotifierLabels(ctx, s.users, c.NewVal)
		case models.ActionOwnerMutedChanged:
			oldVal = logBoolLabel(c.OldVal)
			newVal = logBoolLabel(c.NewVal)
		default:
			oldVal = c.OldVal
			newVal = c.NewVal
		}
		oldMap[string(c.Tag)] = oldVal
		newMap[string(c.Tag)] = newVal
	}
	return oldMap, newMap
}

// renameLogTags переносит значения снапшота под другим тегом. Журнал может назвать
// изменение точнее, чем исходный тег DTO (due_date_changed → due_date_approved при
// утверждении запроса на перенос срока); уведомления и Mattermost при этом получают
// исходный []*FieldChange, поэтому их формат не меняется.
func renameLogTags(oldMap, newMap map[string]string, alias map[models.ActivityType]models.ActivityType) {
	for from, to := range alias {
		if from == to {
			continue
		}
		if v, ok := oldMap[string(from)]; ok {
			delete(oldMap, string(from))
			oldMap[string(to)] = v
		}
		if v, ok := newMap[string(from)]; ok {
			delete(newMap, string(from))
			newMap[string(to)] = v
		}
	}
}

// logTicketUser — имя пользователя тикета по тегу изменения (старая сторона).
func logTicketUser(old *models.Ticket, tag models.ActivityType) string {
	switch tag {
	case models.ActionManagerChanged:
		return userOrNoneLabel(old.Manager)
	case models.ActionOwnerChanged:
		return userOrNoneLabel(old.Owner)
	default: // ActionAssignChanged, ActionAssigned
		return userOrNoneLabel(old.Assignee)
	}
}

func (s *TicketService) resolveGroupLabel(ctx context.Context, old *models.Ticket, raw string) string {
	id, err := uuid.Parse(raw)
	if err != nil {
		return raw
	}
	if s.groups == nil {
		return raw
	}
	g, err := s.groups.GetByID(ctx, &models.GetGroupDTO{ID: id, RealmID: old.RealmID})
	if err != nil || g == nil {
		return raw
	}
	return logEntityName(g.Name, g.ID)
}

func (s *TicketService) resolveSiteLabel(ctx context.Context, raw string) string {
	id, err := uuid.Parse(raw)
	if err != nil {
		return raw
	}
	if s.sites == nil {
		return raw
	}
	site, err := s.sites.GetByID(ctx, &models.GetSiteByIdDTO{ID: id})
	if err != nil || site == nil {
		return raw
	}
	return logEntityName(site.Name, site.ID)
}

func (s *TicketService) resolveCategoryLabel(ctx context.Context, old *models.Ticket, raw string) string {
	id, err := uuid.Parse(raw)
	if err != nil {
		return raw
	}
	if s.categories == nil || old.RealmID == nil {
		return raw
	}
	c, err := s.categories.GetByID(ctx, &models.GetCategoryByIdDTO{ID: id, RealmID: *old.RealmID})
	if err != nil || c == nil {
		return raw
	}
	return logEntityName(c.Name, c.ID)
}

func (s *TicketService) resolveCategoryModifierLabel(ctx context.Context, old *models.Ticket, raw string) string {
	id, err := uuid.Parse(raw)
	if err != nil {
		return raw
	}
	if s.modifiers == nil || old.RealmID == nil {
		return raw
	}
	m, err := s.modifiers.GetByID(ctx, &models.GetCategoryModifierByIDDTO{ID: id, RealmID: *old.RealmID})
	if err != nil || m == nil {
		return raw
	}
	return logEntityName(m.Name, m.ID)
}

// logNotifierUsers — список имён наблюдателей тикета для журнала; пустой — "none".
func logNotifierUsers(users []models.UserShort) string {
	if len(users) == 0 {
		return "none"
	}
	names := make([]string, 0, len(users))
	for _, u := range users {
		names = append(names, logPersonName(u.FirstName, u.LastName, u.Username, u.ID))
	}
	return strings.Join(names, ", ")
}

// resolveNotifierLabels резолвит список id наблюдателей (comma-separated или "none")
// в имена. При ошибке резолва конкретного пользователя в списке остаётся его id.
func resolveNotifierLabels(ctx context.Context, users users.Users, raw string) string {
	if raw == "" || raw == "none" {
		return "none"
	}
	parts := strings.Split(raw, ",")
	names := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		names = append(names, resolveUserLabel(ctx, users, p))
	}
	if len(names) == 0 {
		return "none"
	}
	return strings.Join(names, ", ")
}

// logUserLabel — ФИО пользователя для точечных лог-мест (снапшот Delete): по id,
// при сбое резолва — сырой id.
func (s *TicketService) logUserLabel(ctx context.Context, id uuid.UUID) string {
	return resolveUserLabel(ctx, s.users, id.String())
}

// subtaskLogValues строит old/new-мапы снапшота журнала подзадачи: единственное
// поле с id — исполнитель (ActionAssigned), его значения заменяются ФИО; прочие
// (заголовок, статус, приоритет, срок) не трогаются.
func (s *SubtaskService) subtaskLogValues(ctx context.Context, old *models.Subtask, changes []*models.FieldChange) (map[string]string, map[string]string) {
	oldMap := make(map[string]string, len(changes))
	newMap := make(map[string]string, len(changes))
	for _, c := range changes {
		oldMap[string(c.Tag)] = c.OldVal
		newMap[string(c.Tag)] = c.NewVal
		if c.Tag == models.ActionAssigned {
			oldMap[string(c.Tag)] = userOrNoneLabel(old.Assignee)
			newMap[string(c.Tag)] = resolveUserLabel(ctx, s.users, c.NewVal)
		}
	}
	return oldMap, newMap
}
