package mattermost

import (
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/goodsign/monday"
)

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
