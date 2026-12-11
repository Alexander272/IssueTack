package models

import (
	"time"

	"github.com/google/uuid"
)

// Периодические напоминания о просроченных заявках настраиваются на реалм
// из UI: интервал повторных напоминаний и заголовок DM на приоритет.
// Строка в БД — явная настройка реалма; её отсутствие означает дефолты
// DefaultOverdueReminderDefaults.

// OverdueReminderPriorities — все приоритеты с периодическими напоминаниями
// о просрочке (в отличие от активных напоминаний, где только high/urgent).
var OverdueReminderPriorities = []Priority{PriorityLow, PriorityMedium, PriorityHigh, PriorityUrgent}

// OverdueReminderDefaultTitle — дефолтный заголовок DM о просрочке.
const OverdueReminderDefaultTitle = "Напоминание о просроченной задаче"

// OverdueReminder — сохранённая строка настроек просрочки одного приоритета
// реалма (таблица overdue_reminder_settings).
type OverdueReminder struct {
	RealmID         uuid.UUID `json:"realmId" db:"realm_id"`
	Priority        Priority  `json:"priority" db:"priority"`
	Enabled         bool      `json:"enabled" db:"enabled"`
	IntervalMinutes int       `json:"intervalMinutes" db:"interval_minutes"`
	Title           string    `json:"title" db:"title"`
	UpdatedAt       time.Time `json:"updatedAt" db:"updated_at"`
}

// OverdueReminderRule — эффективное правило напоминания о просрочке:
// сохранённая строка либо дефолты, в длительностях.
type OverdueReminderRule struct {
	RealmID  uuid.UUID
	Priority Priority
	Enabled  bool
	Interval time.Duration
	Title    string
}

// OverdueReminderDefaults — дефолты конфига не требуются: лестница интервалов
// по приоритету зашита в коде (urgent 1ч, high 3ч, medium 6ч, low 24ч).
type OverdueReminderDefaults struct {
	Low    time.Duration
	Medium time.Duration
	High   time.Duration
	Urgent time.Duration
}

// DefaultOverdueReminderDefaults возвращает лестницу интервалов по умолчанию.
func DefaultOverdueReminderDefaults() OverdueReminderDefaults {
	return OverdueReminderDefaults{
		Low:    24 * time.Hour,
		Medium: 6 * time.Hour,
		High:   3 * time.Hour,
		Urgent: time.Hour,
	}
}

// Interval возвращает дефолтный интервал приоритета.
func (d OverdueReminderDefaults) Interval(priority Priority) time.Duration {
	switch priority {
	case PriorityLow:
		return d.Low
	case PriorityMedium:
		return d.Medium
	case PriorityHigh:
		return d.High
	case PriorityUrgent:
		return d.Urgent
	default:
		return 0
	}
}

// OverdueReminderSettingDTO — настройка одного приоритета в API (минуты,
// как у активных напоминаний). Configured=false — значений в БД нет,
// показаны дефолты.
type OverdueReminderSettingDTO struct {
	Priority        Priority `json:"priority"`
	Enabled         bool     `json:"enabled"`
	IntervalMinutes int      `json:"intervalMinutes"`
	Title           string   `json:"title"`
	Configured      bool     `json:"configured"`
}

// SaveOverdueReminderSettingsDTO — тело PUT настроек просрочки реалма:
// полный набор приоритетов, сохранение заменяет настройки целиком.
type SaveOverdueReminderSettingsDTO struct {
	Reminders []*OverdueReminderSettingDTO `json:"reminders"`
}
