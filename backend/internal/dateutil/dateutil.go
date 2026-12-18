// Package dateutil — общая функция «сегодня» в часовом поясе организации.
//
// Правило: «сегодня» — календарная дата в часовом поясе организации
// (tickets.working_hours.timezone). Пустой или битый пояс — UTC; битый
// пояс записывается в лог.
//
// Возвращаемое значение — начало дня (UTC) этой даты, чтобы сравнения
// с датами из БД («2006-01-02») шли по календарным датам.
package dateutil

import (
	"log/slog"
	"sync"
	"time"
)

var emptyTZWarnOnce sync.Once

// Today возвращает начало текущих суток (UTC) календарной даты «сегодня»
// в часовом поясе tz (IANA, например "Europe/Moscow"). Пустой или битый
// tz — UTC; битый пояс записывается в лог.
func Today(tz string) time.Time {
	if tz == "" {
		emptyTZWarnOnce.Do(func() {
			slog.Default().Warn("dateutil: часовой пояс организации не задан, используется UTC")
		})
		return time.Now().UTC().Truncate(24 * time.Hour)
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		slog.Default().Warn("dateutil: битый часовый пояс, используется UTC", "tz", tz, "error", err)
		return time.Now().UTC().Truncate(24 * time.Hour)
	}
	now := time.Now()
	y, m, d := now.In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}
