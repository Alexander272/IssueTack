// Настройки периодических напоминаний по приоритету области.
// Значения — в минутах: фронт оперирует целыми единицами, длительности
// собирает бэкенд. configured=false — в БД строки нет, показаны дефолты
// из конфига сервера.

export type PriorityReminderPriority = 'high' | 'urgent'

export interface IPriorityReminderSetting {
	priority: PriorityReminderPriority
	enabled: boolean
	intervalMinutes: number
	beforeMinutes: number
	title: string
	configured: boolean
}

export interface IPriorityReminderSettingsDTO {
	reminders: IPriorityReminderSetting[]
}

// Напоминания о просрочке — по всем четырём приоритетам.
export type OverdueReminderPriority = 'low' | 'medium' | 'high' | 'urgent'

export interface IOverdueReminderSetting {
	priority: OverdueReminderPriority
	enabled: boolean
	intervalMinutes: number
	title: string
	escalationAfterDays: number
	escalationDays: number
	configured: boolean
}

export interface IOverdueReminderSettingsDTO {
	reminders: IOverdueReminderSetting[]
}

// Комбинированные настройки вкладки «Напоминания»: активные и просроченные
// одним запросом/сохранением.
export interface IReminderSettingsDTO {
	reminders: IPriorityReminderSetting[]
	overdueReminders: IOverdueReminderSetting[]
}
