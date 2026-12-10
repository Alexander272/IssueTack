package mattermost

import (
	"context"
	"fmt"
	"strings"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	json "github.com/goccy/go-json"
	"github.com/google/uuid"
)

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
