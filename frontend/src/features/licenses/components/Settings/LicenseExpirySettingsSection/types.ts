import type { ILicenseTaskSettings } from '@/features/licenses/types/license'

export type FormValues = {
	enabled: boolean
	daysBefore: number
	categoryId: string
	priority: string
	title: string
	description: string
	skipAutoRenew: boolean
}

export const toFormValues = (settings: ILicenseTaskSettings | undefined): FormValues => ({
	enabled: settings?.enabled ?? false,
	daysBefore: settings?.daysBefore ?? 30,
	categoryId: settings?.categoryId ?? '',
	priority: settings?.priority ?? '',
	title: settings?.title ?? '',
	description: settings?.description ?? '',
	skipAutoRenew: settings?.skipAutoRenew ?? false,
})

// Переменные шаблонов задачи — те же токены, что подставляет бэкенд.
export const TEMPLATE_VARIABLES = ['{license}', '{expiresAt}', '{daysLeft}', '{seats}', '{site}', '{holders}'] as const
export const DAY_PRESETS = [7, 14, 30, 60] as const

export const TASK_TITLE_ID = 'license-task-title'
export const TASK_DESCRIPTION_ID = 'license-task-description'
