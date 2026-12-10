package mattermost

import (
	"fmt"

	"github.com/Alexander272/IssueTrack/backend/internal/access"
	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/pkg/logger"
	json "github.com/goccy/go-json"
	"github.com/google/uuid"
)

// commentBlock извлекает из data.comment текст и автора комментария и собирает
// блок «Комментарий пользователя <ФИО>:\n<текст>». Без автора — только текст,
// пустой data/текст — пустая строка (блок не печатается).
func commentBlock(data json.RawMessage) string {
	if len(data) == 0 {
		return ""
	}
	var payload struct {
		Comment struct {
			Text   string `json:"text"`
			Author string `json:"author"`
		} `json:"comment"`
	}
	if err := json.Unmarshal(data, &payload); err != nil || payload.Comment.Text == "" {
		return ""
	}
	if payload.Comment.Author == "" {
		return payload.Comment.Text
	}
	return fmt.Sprintf("Комментарий пользователя %s:\n%s", payload.Comment.Author, payload.Comment.Text)
}

// links собирает блок ссылок в конце DM. Ссылка на заявку внутри Mattermost
// (pluginLink) добавляется всем: её маршрут защищён SourceGuard/PluginTokenGuard,
// Casbin-мидлвара на нём нет, а доступ к заявке решается на уровне сервиса по
// атрибутам. Веб-ссылка ведёт на /tasks/:id, который закрыт coarse-правом
// ticket:read, поэтому она персональная: показывается только веб-пользователю
// (Source != mattermost — у пользователей из Mattermost нет учётки Keycloak) и
// только при наличии права в домене тикета. Нет права, не веб-пользователь или
// ошибка проверки — веб-ссылка не печатается (fail-closed на ссылке, доставка
// DM при этом не страдает).
func (n *mattermostNotifier) links(user *models.UserData, ticket *models.Ticket) string {
	links := n.pluginLink(ticket.ID)
	if user == nil || user.Source.IsFromMattermost() {
		return links
	}
	if n.baseURL == "" || n.policies == nil {
		return links
	}
	if ticket.RealmID == nil {
		return links
	}

	allowed, err := n.policies.Enforce(user.ID.String(), ticket.RealmID.String(), string(access.ResourceTicket), string(access.Read))
	if err != nil {
		logger.Warn("failed to check ticket read policy for mattermost notification",
			logger.StringAttr("ticket_id", ticket.ID.String()),
			logger.StringAttr("user_id", user.ID.String()),
			logger.ErrAttr(err),
		)
		return links
	}
	if !allowed {
		logger.Info("mattermost notification skipped web link: no ticket read permission",
			logger.StringAttr("ticket_id", ticket.ID.String()),
			logger.StringAttr("user_id", user.ID.String()),
		)
		return links
	}
	return fmt.Sprintf("\nОткрыть в браузере: %s/tasks/%s", n.baseURL, ticket.ID.String()) + links
}

// pluginLink возвращает вторую ссылку в DM — на заявку внутри Mattermost.
// Ссылка site-relative: Mattermost помечает такой href как data-link и открывает
// его через собственный роутер, поэтому заявка открывается внутри плагина, без
// перехода в веб-приложение. Абсолютный URL здесь не подходит — site URL сервера
// Mattermost бэкенду неизвестен, а бот-токен не может прочитать /api/v4/config.
//
// Ссылка обязана быть markdown-ссылкой: autolink в Mattermost срабатывает только
// на URL со схемой (http://, mailto:), поэтому site-relative путь в виде обычного
// текста остаётся некликабельным.
func (n *mattermostNotifier) pluginLink(ticketID uuid.UUID) string {
	return fmt.Sprintf("\n[Открыть](%s)", pluginDeepLink(ticketID))
}

// changeTagLabels — русские подписи полей в сводке изменений тикета. Значения
// статусов/приоритетов/сроков переводятся отдельно, поля с id выводятся вообще
// без значений (см. changeLine), чтобы в DM не светились сырые uuid.
var changeTagLabels = map[models.ActivityType]string{
	models.ActionCreated:            "Создана",
	models.ActionClosed:             "Закрыта",
	models.ActionTitleChanged:       "Заголовок",
	models.ActionDescriptionChanged: "Описание",
	models.ActionStatusChanged:      "Статус",
	models.ActionPriorityChanged:    "Приоритет",
	models.ActionOwnerChanged:       "Заказчик",
	models.ActionGroupChanged:       "Группа",
	models.ActionGroupAssigned:      "Группа",
	models.ActionManagerChanged:     "Начальник",
	models.ActionDueDateChanged:     "Срок",
	models.ActionSiteChanged:        "Площадка",
	models.ActionCategoryChanged:    "Категория",
	models.ActionSubcategoryChanged: "Подкатегория",
	models.ActionNotifiersChanged:   "Наблюдатели",
}
