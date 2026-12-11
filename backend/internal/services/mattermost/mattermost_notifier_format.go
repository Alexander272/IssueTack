package mattermost

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	json "github.com/goccy/go-json"
	"github.com/google/uuid"
)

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

	// Заголовок напоминания по приоритету настраивается на реалм (правило в БД):
	// DTO уже несёт его в Title, поэтому он выигрывает у дефолтного префикса по типу.
	if (notif.Type == string(models.NotificationTicketReminderHigh) || notif.Type == string(models.NotificationTicketReminderUrgent)) && strings.TrimSpace(notif.Title) != "" {
		prefix = strings.TrimSpace(notif.Title)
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

	// Дайджест напоминаний: один DM списком тикетов вместо потока по одному
	// (data.digest собирает сервис батча; типы — активные напоминания и просрочка).
	// Ссылки — плагинные по каждому тикету; блок links представителя не добавляем,
	// чтобы не дублировать первую заявку.
	if len(notif.Data) > 0 && (notif.Type == string(models.NotificationTicketOverdue) ||
		notif.Type == string(models.NotificationTicketReminderHigh) ||
		notif.Type == string(models.NotificationTicketReminderUrgent)) {
		if text, ok := reminderDigestText(notif); ok {
			return text
		}
	}

	// Просрочка с заголовком из DTO (правило реалма; сервис всегда ставит
	// дефолт «Напоминание о просроченной задаче»): две строки, как напоминания по приоритету,
	// плюс строка дедлайна. Без заголовка — прежняя однострочная ветка ниже.
	if notif.Type == string(models.NotificationTicketOverdue) && strings.TrimSpace(notif.Title) != "" {
		text := fmt.Sprintf("**%s**", strings.TrimSpace(notif.Title))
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
		text += overdueDeadlineLine(ticket)
		return text + links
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
		if notif.Type == string(models.NotificationTicketOverdue) {
			text += overdueDeadlineLine(ticket)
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

// pluralIndexRu: 0 — «1», 1 — «2–4», 2 — остальное (русская плюрализация).
func pluralIndexRu(n int) int {
	abs := n % 100
	d := abs % 10
	if abs > 10 && abs < 20 {
		return 2
	}
	if d > 1 && d < 5 {
		return 1
	}
	if d == 1 {
		return 0
	}
	return 2
}

// overdueAgeText возвращает возраст просрочки с предлогом: «на 2 дня».
func overdueAgeText(due, now time.Time) string {
	d := now.Sub(due)
	if d < time.Minute {
		return "на 1 минуту"
	}
	var n int
	var forms [3]string
	switch {
	case d < time.Hour:
		n = int(d / time.Minute)
		forms = [3]string{"минуту", "минуты", "минут"}
	case d < 48*time.Hour:
		n = int(d / time.Hour)
		forms = [3]string{"час", "часа", "часов"}
	default:
		n = int(d / (24 * time.Hour))
		forms = [3]string{"день", "дня", "дней"}
	}
	return fmt.Sprintf("на %d %s", n, forms[pluralIndexRu(n)])
}

// overdueDeadlineLine — строка «Дедлайн: … (просрочена на …)»; пусто без срока.
func overdueDeadlineLine(ticket *models.Ticket) string {
	if ticket == nil || ticket.DueDate == nil {
		return ""
	}
	return fmt.Sprintf("\nДедлайн: %s (просрочена %s)", ticket.DueDate.Format("02.01.2006 15:04"), overdueAgeText(*ticket.DueDate, time.Now()))
}

// reminderDigestText собирает дайджест напоминаний из data.digest; второй результат
// false — payload не дайджест, вызывающий идёт дальше по обычным веткам.
func reminderDigestText(notif *models.CreateNotificationDTO) (string, bool) {
	var payload struct {
		Digest []struct {
			TicketID string     `json:"ticket_id"`
			Number   *int       `json:"number,omitempty"`
			Title    string     `json:"title"`
			DueDate  *time.Time `json:"due_date,omitempty"`
		} `json:"digest"`
		Count int `json:"count"`
	}
	if err := json.Unmarshal(notif.Data, &payload); err != nil || len(payload.Digest) == 0 {
		return "", false
	}
	title := strings.TrimSpace(notif.Title)
	if title == "" {
		title = models.OverdueReminderDefaultTitle
	}
	var countLabel string
	switch notif.Type {
	case string(models.NotificationTicketReminderHigh):
		countLabel = "Важных задач"
	case string(models.NotificationTicketReminderUrgent):
		countLabel = "Срочных задач"
	default:
		countLabel = "Просрочено задач"
	}
	lines := []string{fmt.Sprintf("**%s**", title), fmt.Sprintf("%s: %d", countLabel, payload.Count)}
	for _, item := range payload.Digest {
		num := "—"
		if item.Number != nil {
			num = fmt.Sprintf("№%d", *item.Number)
		}
		link := ""
		if id, err := uuid.Parse(item.TicketID); err == nil {
			link = pluginDeepLink(id)
		}
		line := fmt.Sprintf("- [%s](%s): %s", num, link, item.Title)
		if item.DueDate != nil {
			if item.DueDate.After(time.Now()) {
				line += fmt.Sprintf(" (срок: %s)", item.DueDate.Format("02.01.2006 15:04"))
			} else {
				line += fmt.Sprintf(" (просрочена %s)", overdueAgeText(*item.DueDate, time.Now()))
			}
		}
		lines = append(lines, line)
	}
	if payload.Count > len(payload.Digest) {
		lines = append(lines, fmt.Sprintf("…и ещё %d", payload.Count-len(payload.Digest)))
	}
	return strings.Join(lines, "\n"), true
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
