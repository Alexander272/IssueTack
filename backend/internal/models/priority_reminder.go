package models

import (
	"time"

	"github.com/google/uuid"
)

// Периодические напоминания по приоритету (reminder_high / reminder_urgent)
// настраиваются на реалм из UI: интервал, окно «за сколько до срока
// начинать» и заголовок DM. Строка в БД — явная настройка реалма; её
// отсутствие означает значения из конфига (PriorityReminderDefaults).

// PriorityReminder — сохранённая строка настроек одного приоритета реалма
// (таблица priority_reminder_settings).
type PriorityReminder struct {
	RealmID         uuid.UUID `json:"realmId" db:"realm_id"`
	Priority        Priority  `json:"priority" db:"priority"`
	Enabled         bool      `json:"enabled" db:"enabled"`
	IntervalMinutes int       `json:"intervalMinutes" db:"interval_minutes"`
	BeforeMinutes   int       `json:"beforeMinutes" db:"before_minutes"`
	Title           string    `json:"title" db:"title"`
	UpdatedAt       time.Time `json:"updatedAt" db:"updated_at"`
}

// PriorityReminderRule — эффективное правило напоминания: сохранённая строка
// либо дефолты конфига, в длительностях. Его потребляют планировщик (регистрация
// джобов) и сервис уведомлений (отправка), поэтому минуты сюда не протекают.
type PriorityReminderRule struct {
	RealmID  uuid.UUID
	Priority Priority
	Enabled  bool
	Interval time.Duration
	Before   time.Duration
	Title    string
}

// PriorityReminderDefaults — значения из конфига, действующие для реалмов без
// сохранённых строк (tickets.notify_high_priority_interval,
// tickets.notify_urgent_priority_interval, tickets.notify_priority_reminder_before).
// Интервал ≤ 0 в конфиге означает выключенные напоминания соответствующего приоритета.
type PriorityReminderDefaults struct {
	HighInterval   time.Duration
	UrgentInterval time.Duration
	Before         time.Duration
}

// PriorityReminderPriorities — приоритеты с периодическими напоминаниями.
// Реестр в одном месте: по нему сервис дополняет отсутствующие строки
// дефолтами, а планировщик регистрирует джобы.
var PriorityReminderPriorities = []Priority{PriorityHigh, PriorityUrgent}

// PriorityReminderTitle возвращает дефолтный заголовок DM напоминания по приоритету.
func PriorityReminderTitle(priority Priority) string {
	switch priority {
	case PriorityHigh:
		return "Важная задача"
	case PriorityUrgent:
		return "Срочная задача!"
	default:
		return ""
	}
}

// PriorityReminderSettingDTO — настройка одного приоритета в API (минуты:
// фронт оперирует целыми единицами, длительности собирает бэкенд).
// Configured=false — значений в БД нет, показаны дефолты из конфига.
type PriorityReminderSettingDTO struct {
	Priority        Priority `json:"priority"`
	Enabled         bool     `json:"enabled"`
	IntervalMinutes int      `json:"intervalMinutes"`
	BeforeMinutes   int      `json:"beforeMinutes"`
	Title           string   `json:"title"`
	Configured      bool     `json:"configured"`
}

// SavePriorityReminderSettingsDTO — тело PUT настроек напоминаний реалма:
// полный набор приоритетов (high и urgent), сохранение заменяет настройки
// реалма целиком.
type SavePriorityReminderSettingsDTO struct {
	Reminders []*PriorityReminderSettingDTO `json:"reminders"`
}

// ReminderSettingsDTO — комбинированный ответ вкладки «Напоминания»:
// активные напоминания и напоминания о просрочке одним объектом.
type ReminderSettingsDTO struct {
	Reminders        []*PriorityReminderSettingDTO `json:"reminders"`
	OverdueReminders []*OverdueReminderSettingDTO  `json:"overdueReminders"`
}

// SaveReminderSettingsDTO — тело комбинированного PUT: оба набора сохраняются
// в одной транзакции, затем джобы перепланируются все разом.
type SaveReminderSettingsDTO struct {
	Reminders        []*PriorityReminderSettingDTO `json:"reminders"`
	OverdueReminders []*OverdueReminderSettingDTO  `json:"overdueReminders"`
}
