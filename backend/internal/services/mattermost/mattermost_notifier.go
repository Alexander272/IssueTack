package mattermost

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/access"
	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/Alexander272/IssueTrack/backend/internal/services/authz"
	"github.com/Alexander272/IssueTrack/backend/internal/services/notifications"
	"github.com/Alexander272/IssueTrack/backend/internal/services/tickets"
	"github.com/Alexander272/IssueTrack/backend/internal/services/users"
	"github.com/Alexander272/IssueTrack/backend/pkg/logger"
	json "github.com/goccy/go-json"
	"github.com/goodsign/monday"
	"github.com/google/uuid"
)

// mattermostNotifier — канал доставки уведомлений в личные сообщения Mattermost
// (DM от бота реалма). Условия доставки: у тикета есть realm, для реалма настроена
// активная Mattermost-интеграция, у пользователя заполнен mattermost_id. Формат
// сообщения настраивается отдельно для каждого типа события в format.
type mattermostNotifier struct {
	mmRepo   repository.Mattermost
	users    users.Users
	sender   tickets.MattermostSender
	policies authz.AccessPolicies
	baseURL  string
}

// mattermostNotifier обязан реализовывать канал доставки уведомлений.
var _ notifications.Notifier = (*mattermostNotifier)(nil)

// NewMattermostNotifier создаёт канал Mattermost. policies нужен для проверки
// coarse-права ticket:read: веб-ссылка на заявку ведёт на маршрут, закрытый
// Casbin-мидлваром, и без проверки получателю уходит ссылка, которая откроет 403.
func NewMattermostNotifier(mmRepo repository.Mattermost, userSvc users.Users, sender tickets.MattermostSender, policies authz.AccessPolicies, baseURL string) *mattermostNotifier {
	return &mattermostNotifier{
		mmRepo:   mmRepo,
		users:    userSvc,
		sender:   sender,
		policies: policies,
		baseURL:  baseURL,
	}
}

func (n *mattermostNotifier) Name() string { return "mattermost" }

// Notify отправляет DM пользователю, если интеграция активна и у пользователя есть
// mattermost_id. Пропуски (нет реалма/интеграции/адреса) — штатные условия, ошибками
// не считаются, но сообщаются как delivered=false (получатель не сохраняется в БД и
// будет обслужен при следующей попытке). Сбой самой отправки возвращается как ошибка.
func (n *mattermostNotifier) Notify(ctx context.Context, userID uuid.UUID, notif *models.CreateNotificationDTO, ticket *models.Ticket) (bool, error) {
	if n.mmRepo == nil || n.users == nil || n.sender == nil {
		return false, nil
	}
	if ticket == nil || ticket.RealmID == nil {
		return false, nil
	}

	settings, err := n.mmRepo.GetByRealm(ctx, *ticket.RealmID)
	if err != nil {
		logger.Warn("failed to load mattermost settings for notification",
			logger.StringAttr("ticket_id", ticket.ID.String()),
			logger.ErrAttr(err),
		)
		return false, nil
	}
	if !settings.IsActive || settings.BotToken == "" {
		logger.Info("mattermost notification skipped: integration is not active",
			logger.StringAttr("ticket_id", ticket.ID.String()),
			logger.StringAttr("user_id", userID.String()),
		)
		return false, nil
	}

	user, err := n.users.GetByID(ctx, userID)
	if err != nil {
		logger.Warn("failed to load user for mattermost notification",
			logger.StringAttr("user_id", userID.String()),
			logger.ErrAttr(err),
		)
		return false, nil
	}
	if user.MattermostID == nil || *user.MattermostID == "" {
		logger.Info("mattermost notification skipped: user has no mattermost_id",
			logger.StringAttr("ticket_id", ticket.ID.String()),
			logger.StringAttr("user_id", userID.String()),
			logger.StringAttr("username", user.Username),
		)
		return false, nil
	}

	if err := n.sender.Send(settings.BotToken, settings.BotUserID, *user.MattermostID, n.format(ctx, user, ticket, notif)); err != nil {
		return false, fmt.Errorf("failed to send mattermost notification: %w", err)
	}
	logger.Info("mattermost notification sent",
		logger.StringAttr("ticket_id", ticket.ID.String()),
		logger.StringAttr("user_id", userID.String()),
		logger.StringAttr("username", user.Username),
	)
	return true, nil
}

// format собирает текст DM для конкретного события. События «Задача …» («просрочена»,
// «обновлена», «удалена») и «Скоро срок» выводят номер сразу после слова «Задача»/
// «Скоро срок» («Задача №12 обновлена: …»), прочие типы — номер после префикса
// («Новая задача №12: …»). События дубля — исключение: фразы «Заявка №12 отмечена
// дублем заявки №456» и «Заявка №12 больше не дубль заявки №456» самодостаточны
// и печатаются без двоеточия. Напоминания по приоритету («Важная задача»/
// «Срочная задача!») набраны в две строки: заголовок
// жирной строкой, номер и тема заявки — под ним обычным текстом. Для overdue и
// deadline_soon при заданном дедлайне добавляется строка «Дедлайн: …». Блок ссылок
// общий для всех типов и добавляется один раз (links), чтобы правило показа
// веб-ссылки жило в одном месте.
func (n *mattermostNotifier) format(ctx context.Context, user *models.UserData, ticket *models.Ticket, notif *models.CreateNotificationDTO) string {
	var prefix, action string
	switch notif.Type {
	case string(models.NotificationTicketUpdated):
		prefix, action = "Задача", "обновлена"
	case string(models.NotificationTicketDeleted):
		prefix, action = "Задача", "удалена"
	case string(models.NotificationTicketOverdue):
		prefix, action = "Задача", "просрочена"
	case string(models.NotificationDeadlineSoon):
		prefix = "Скоро срок"
	case string(models.NotificationTicketCreated):
		prefix = "Новая задача"
	case string(models.NotificationTicketComment):
		prefix = "Новый комментарий"
	case string(models.NotificationTicketAttachment):
		prefix = "Новое вложение"
	case string(models.NotificationTicketReminderHigh):
		prefix = "Важная задача"
	case string(models.NotificationTicketReminderUrgent):
		prefix = "Срочная задача!"
	case string(models.NotificationTicketDueDateRequested):
		prefix = "Запрос на перенос срока"
	case string(models.NotificationTicketDueDateApproved):
		prefix, action = "Задача", "срок перенесён"
	case string(models.NotificationTicketDueDateRejected):
		prefix, action = "Задача", "запрос отклонён"
	case string(models.NotificationDuplicateLinked):
		prefix, action = "Заявка", "отмечена дублем заявки"
	case string(models.NotificationDuplicateUnlinked):
		prefix, action = "Заявка", "больше не дубль заявки"
	default:
		prefix = "Уведомление"
	}

	title := notif.Body
	if title == "" {
		title = ticket.Title
	}

	var number string
	if ticket.TicketNumber != nil {
		number = fmt.Sprintf(" №%d", *ticket.TicketNumber)
	}

	links := n.links(user, ticket)

	// Детали переноса срока для типов, связанных с запросом/решениями по сроку.
	dueDateDetails := ""
	switch notif.Type {
	case string(models.NotificationTicketDueDateRequested), string(models.NotificationTicketDueDateApproved), string(models.NotificationTicketDueDateRejected):
		var payload struct {
			ProposedDueDate string `json:"proposed_due_date"`
			Reason          string `json:"reason"`
		}
		if len(notif.Data) > 0 {
			if err := json.Unmarshal(notif.Data, &payload); err != nil {
				payload = struct {
					ProposedDueDate string `json:"proposed_due_date"`
					Reason          string `json:"reason"`
				}{}
			}
		}
		if proposed := strings.TrimSpace(payload.ProposedDueDate); proposed != "" {
			dueDateDetails = fmt.Sprintf("\nНовый срок: %s", proposed)
		}
		if reason := strings.TrimSpace(payload.Reason); reason != "" {
			dueDateDetails += fmt.Sprintf("\nПричина: %s", reason)
		}
	}

	// Бывшему исполнителю при переназначении — персональное сообщение вместо общей сводки.
	if notif.Type == string(models.NotificationTicketUpdated) {
		if text, ok := n.reassignedFromMeText(ctx, user, ticket, notif, number, title); ok {
			return text + links
		}
	}

	if action != "" {
		// «Задача №12 обновлена: title» — действие идёт после номера. У событий
		// дубля фраза самодостаточна (например, «Заявка №12 больше не дубль
		// заявки №456»), поэтому после действия идёт пробел, а не двоеточие.
		separator := ": "
		if notif.Type == string(models.NotificationDuplicateLinked) || notif.Type == string(models.NotificationDuplicateUnlinked) {
			separator = " "
		}
		text := fmt.Sprintf("**%s%s %s%s%s**", prefix, number, action, separator, title)
		text += creatorLine(ticket)
		if ticket.Owner != nil {
			if label := models.UserShortLabel(ticket.Owner); label != "" {
				text += "\nЗаказчик: " + label
			}
		}
		if ticket.Assignee != nil {
			if label := models.UserShortLabel(ticket.Assignee); label != "" {
				text += "\nИсполнитель: " + label
			}
		}
		if notif.Type == string(models.NotificationTicketOverdue) && ticket.DueDate != nil {
			text += fmt.Sprintf("\nДедлайн: %s", ticket.DueDate.Format("02.01.2006 15:04"))
		}
		if notif.Type == string(models.NotificationTicketUpdated) {
			if details := n.changesSummary(ctx, user.ID, notif.Data); details != "" {
				text += "\n\n" + details
			}
		}
		text += dueDateDetails
		return text + links
	}

	var text string
	// Напоминания по приоритету: заголовок отдельной жирной строкой, номер и тема
	// заявки под ним. Номер ведёт себя как самостоятельная строка, поэтому ведущий
	// пробел из number убирается; без номера — только тема, без висячего двоеточия.
	if notif.Type == string(models.NotificationTicketReminderHigh) || notif.Type == string(models.NotificationTicketReminderUrgent) {
		text = fmt.Sprintf("**%s**", prefix)
		if number != "" {
			text += fmt.Sprintf("\n%s: %s", strings.TrimPrefix(number, " "), title)
		} else {
			text += "\n" + title
		}
		text += creatorLine(ticket)
		if ticket.Owner != nil {
			if label := models.UserShortLabel(ticket.Owner); label != "" {
				text += "\nЗаказчик: " + label
			}
		}
		if ticket.Assignee != nil {
			if label := models.UserShortLabel(ticket.Assignee); label != "" {
				text += "\nИсполнитель: " + label
			}
		}
	} else {
		text = fmt.Sprintf("**%s%s: %s**", prefix, number, title)
		text += creatorLine(ticket)
		if ticket.Owner != nil {
			if label := models.UserShortLabel(ticket.Owner); label != "" {
				text += "\nЗаказчик: " + label
			}
		}
		if ticket.Assignee != nil {
			if label := models.UserShortLabel(ticket.Assignee); label != "" {
				text += "\nИсполнитель: " + label
			}
		}
	}

	if notif.Type == string(models.NotificationDeadlineSoon) && ticket.DueDate != nil {
		text += fmt.Sprintf("\nДедлайн: %s", ticket.DueDate.Format("02.01.2006 15:04"))
	}

	if notif.Type == string(models.NotificationTicketUpdated) {
		if details := n.changesSummary(ctx, user.ID, notif.Data); details != "" {
			text += "\n\n" + details
		}
	}

	if notif.Type == string(models.NotificationTicketComment) {
		if block := commentBlock(notif.Data); block != "" {
			text += "\n\n" + block
		}
	}

	if notif.Type == string(models.NotificationTicketDueDateRequested) || notif.Type == string(models.NotificationTicketDueDateApproved) || notif.Type == string(models.NotificationTicketDueDateRejected) {
		text += dueDateDetails
	}

	return text + links
}

// creatorLine собирает строку «Создатель» для DM. Создателя и заказчика
// показывает только когда это разные люди: если заявитель создал заявку сам,
// его фамилия уже стоит в строке «Заказчик» и второй раз не нужна (та же логика,
// что в Participants веб-приложения).
func creatorLine(ticket *models.Ticket) string {
	if ticket == nil || ticket.Creator.ID == uuid.Nil {
		return ""
	}
	if ticket.Owner != nil && ticket.Owner.ID == ticket.Creator.ID {
		return ""
	}
	label := models.UserShortLabel(&ticket.Creator)
	if label == "" {
		return ""
	}
	return "\nСоздатель: " + label
}

func (n *mattermostNotifier) resolveUserName(ctx context.Context, id uuid.UUID) string {
	if n.users == nil || id == uuid.Nil {
		return ""
	}
	u, err := n.users.GetByID(ctx, id)
	if err != nil || u == nil {
		return ""
	}
	return models.UserShortLabel(&models.UserShort{
		LastName:  u.LastName,
		FirstName: u.FirstName,
		Username:  u.Username,
	})
}

// reassignedFromMeText возвращает персональное уведомление для получателя,
// который был исполнителем и перестал им быть (ActionAssignChanged, OldVal == user).
// Для "взял в работу" (статус переведён в in_progress) текст акцентирует на взятии
// в работу, для обычного переназначения — нейтральный. Для остальных получателей
// (в т.ч. нового исполнителя) ok=false — они получают стандартную сводку.
func (n *mattermostNotifier) reassignedFromMeText(ctx context.Context, user *models.UserData, ticket *models.Ticket, notif *models.CreateNotificationDTO, number, title string) (string, bool) {
	if user == nil || len(notif.Data) == 0 {
		return "", false
	}
	var payload struct {
		Changes string `json:"changes"`
	}
	if err := json.Unmarshal(notif.Data, &payload); err != nil || payload.Changes == "" {
		return "", false
	}
	var changes []*models.FieldChange
	if err := json.Unmarshal([]byte(payload.Changes), &changes); err != nil {
		return "", false
	}

	var reassigned *models.FieldChange
	statusToInProgress := false
	for _, ch := range changes {
		if ch == nil {
			continue
		}
		switch ch.Tag {
		case models.ActionAssignChanged:
			if ch.OldVal == user.ID.String() && ch.NewVal != "" && ch.NewVal != "none" && ch.NewVal != ch.OldVal {
				reassigned = ch
			}
		case models.ActionStatusChanged:
			if ch.NewVal == string(models.StatusInProgress) {
				statusToInProgress = true
			}
		}
	}
	if reassigned == nil {
		return "", false
	}

	newAssigneeID, err := uuid.Parse(reassigned.NewVal)
	if err != nil {
		return "", false
	}
	actorName := n.resolveUserName(ctx, newAssigneeID)
	if actorName == "" && ticket != nil && ticket.Assignee != nil && ticket.Assignee.ID == newAssigneeID {
		actorName = models.UserShortLabel(ticket.Assignee)
	}
	if actorName == "" {
		actorName = "Другой исполнитель"
	}

	ticketRef := title
	if n := strings.TrimSpace(number); n != "" {
		ticketRef = n + " " + title
	}

	if statusToInProgress {
		return fmt.Sprintf("%s забрал(а) в работу вашу задачу «%s».", actorName, ticketRef), true
	}
	return fmt.Sprintf("%s стал(а) исполнителем по вашей задаче «%s».", actorName, ticketRef), true
}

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

// changesSummary превращает сводку изменений тикета (поле data.changes) в многострочный
// текст вида «• поле: старое → новое». Возвращает пустую строку, если изменений нет.
func (n *mattermostNotifier) changesSummary(ctx context.Context, userID uuid.UUID, data json.RawMessage) string {
	if len(data) == 0 {
		return ""
	}
	var payload struct {
		Changes string `json:"changes"`
	}
	if err := json.Unmarshal(data, &payload); err != nil || payload.Changes == "" {
		return ""
	}
	var changes []*models.FieldChange
	if err := json.Unmarshal([]byte(payload.Changes), &changes); err != nil {
		return ""
	}
	lines := make([]string, 0, len(changes))
	for _, ch := range changes {
		if line, ok := n.changeLine(ctx, userID, ch); ok {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}

// changeLine превращает одно изменение тикета в строку сводки. При передаче заявки
// новому исполнителю пишем «Вам назначена задача.» без id, остальным получателям —
// имя нового исполнителя. Поля с id (заказчик/начальник/группа/категория/площадка)
// выводятся без значений. Неизвестный тег строку не даёт, чтобы в DM не просочился
// английский тег.
func (n *mattermostNotifier) changeLine(ctx context.Context, userID uuid.UUID, ch *models.FieldChange) (string, bool) {
	switch ch.Tag {
	case models.ActionAssigned, models.ActionAssignChanged:
		if ch.NewVal == "" || ch.NewVal == "none" {
			return "Исполнитель: не назначен", true
		}
		newAssigneeID, err := uuid.Parse(ch.NewVal)
		if err != nil {
			return "", false
		}
		if newAssigneeID == userID {
			return "Вам назначена задача.", true
		}
		label := n.resolveUserName(ctx, newAssigneeID)
		if label == "" {
			if ch.Tag == models.ActionAssignChanged {
				return "Исполнитель: изменён", true
			}
			return "Исполнитель: назначен", true
		}
		return "Исполнитель: " + label, true

	case models.ActionOwnerChanged:
		return "Заказчик: изменён", true
	case models.ActionManagerChanged:
		return "Начальник: изменён", true
	case models.ActionGroupChanged:
		return "Группа: изменена", true
	case models.ActionGroupAssigned:
		return "Группа: назначена", true
	case models.ActionSiteChanged:
		return "Площадка: изменена", true
	case models.ActionCategoryChanged:
		return "Категория: изменена", true
	case models.ActionSubcategoryChanged:
		return "Подкатегория: изменена", true
	case models.ActionNotifiersChanged:
		return "Наблюдатели: изменены", true
	}

	label, ok := changeTagLabels[ch.Tag]
	if !ok {
		return "", false
	}

	switch ch.Tag {
	case models.ActionStatusChanged:
		return fmt.Sprintf("• %s: %s → %s", label, ruStatus(ch.OldVal), ruStatus(ch.NewVal)), true
	case models.ActionPriorityChanged:
		return fmt.Sprintf("• %s: %s → %s", label, ruPriority(ch.OldVal), ruPriority(ch.NewVal)), true
	case models.ActionDueDateChanged, models.ActionClosed:
		return fmt.Sprintf("• %s: %s → %s", label, ruTime(ch.OldVal), ruTime(ch.NewVal)), true
	default:
		return fmt.Sprintf("• %s: %s → %s", label, prettyVal(ch.OldVal), prettyVal(ch.NewVal)), true
	}
}

// ruStatus переводит значение статуса в русскую подпись (той же, что в карточках бота).
func ruStatus(v string) string {
	if v == "" || v == "none" {
		return "—"
	}
	if label, ok := mmStatusLabels[models.TicketStatus(v)]; ok {
		return label
	}
	return v
}

// ruPriority переводит значение приоритета в русскую подпись (той же, что в карточках бота).
func ruPriority(v string) string {
	if v == "" || v == "none" {
		return "—"
	}
	if label, ok := mmPriorityLabels[models.Priority(v)]; ok {
		return label
	}
	return v
}

// ruTime форматирует время изменения из RFC3339 в русское читаемое представление.
// Формат: "02 января 2006 15:04" (без дня недели, родительный падеж месяца).
// Сырой Go-формат (time.Time.String()) сюда не приходит: новые значения пишет
// formatFieldValue (RFC3339), а старые приведены к нему миграцией-бэкфиллом.
func ruTime(v string) string {
	if v == "" || v == "none" {
		return "—"
	}
	t, err := time.Parse(time.RFC3339, v)
	if err != nil {
		return v
	}
	return monday.Format(t, "2 January 2006 15:04", monday.LocaleRuRU)
}

func prettyVal(v string) string {
	if v == "" || v == "none" {
		return "—"
	}
	return v
}
