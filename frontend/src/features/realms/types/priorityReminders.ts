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
