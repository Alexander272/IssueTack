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
	// EscalationAfterDays — со скольких дней просрочки дополнительно слать
	// эскалацию менеджеру (повторы исполнителю при этом не останавливаются).
	EscalationAfterDays int `json:"escalationAfterDays" db:"escalation_after_days"`
	// EscalationDays — периодичность эскалации менеджеру, дни
	// (0 — эскалация выключена).
	EscalationDays int       `json:"escalationDays" db:"escalation_days"`
	UpdatedAt      time.Time `json:"updatedAt" db:"updated_at"`
}

// OverdueReminderRule — эффективное правило напоминания о просрочке:
// сохранённая строка либо дефолты, в длительностях.
type OverdueReminderRule struct {
	RealmID  uuid.UUID
	Priority Priority
	Enabled  bool
	Interval time.Duration
	Title    string
	// EscalationAfterDays/EscalationDays — см. OverdueReminder.
	EscalationAfterDays int
	EscalationDays      int
}

// OverdueReminderDefaults — дефолты конфига не требуются: лестница интервалов
// по приоритету зашита в коде (urgent 1ч, high 3ч, medium 6ч, low 24ч).
type OverdueReminderDefaults struct {
	Low    time.Duration
	Medium time.Duration
	High   time.Duration
	Urgent time.Duration
	// EscalationAfterByPriority — порог эскалации по приоритету, дни просрочки.
	EscalationAfterByPriority map[Priority]int
	// EscalationDays — периодичность эскалации менеджеру, дни.
	EscalationDays int
}

// DefaultOverdueReminderDefaults возвращает лестницу интервалов и порогов эскалации по умолчанию.
func DefaultOverdueReminderDefaults() OverdueReminderDefaults {
	return OverdueReminderDefaults{
		Low:    24 * time.Hour,
		Medium: 6 * time.Hour,
		High:   3 * time.Hour,
		Urgent: time.Hour,
		EscalationAfterByPriority: map[Priority]int{
			PriorityLow:    30,
			PriorityMedium: 30,
			PriorityHigh:   14,
			PriorityUrgent: 7,
		},
		// Эскалация по умолчанию выключена: менеджеры с opt-in overdue не начнут
		// получать эскалации после выкатки без явного включения в UI.
		EscalationDays: 0,
	}
}

// EscalationAfterDays возвращает дефолтный порог эскалации приоритета в днях.
func (d OverdueReminderDefaults) EscalationAfterDays(priority Priority) int {
	if d.EscalationAfterByPriority == nil {
		return 0
	}
	return d.EscalationAfterByPriority[priority]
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
	Priority            Priority `json:"priority"`
	Enabled             bool     `json:"enabled"`
	IntervalMinutes     int      `json:"intervalMinutes"`
	Title               string   `json:"title"`
	EscalationAfterDays int      `json:"escalationAfterDays"`
	EscalationDays      int      `json:"escalationDays"`
	Configured          bool     `json:"configured"`
}

// SaveOverdueReminderSettingsDTO — тело PUT настроек просрочки реалма:
// полный набор приоритетов, сохранение заменяет настройки целиком.
type SaveOverdueReminderSettingsDTO struct {
	Reminders []*OverdueReminderSettingDTO `json:"reminders"`
}
