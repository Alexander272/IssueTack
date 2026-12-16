import { pluralize } from '@/utils/plural'
import type { ILicense, LicenseStatus } from '../types/license'

/** Короткий статус истечения в одну строку: «Истекает через 4 дня». */
export const expiringSoonLabel = (days: number): string =>
	`Истекает через ${days} ${pluralize(days, ['день', 'дня', 'дней'])}`

/** Градация срочности истечения: чем меньше дней, тем краснее. */
export const expiringSoonColor = (days: number): string => (days <= 7 ? '#dc2626' : days <= 14 ? '#ea580c' : '#d97706')

/** Горизонт бейджа «истекает скоро» — зеркало LicenseExpiringSoonDays на бэкенде. */
export const EXPIRING_SOON_DAYS = 30

const startOfDay = (d: Date) => new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime()

/** Статус лицензии по дате окончания (зеркало models.LicenseStatusOf).
 *  Срок от активации задан, а даты окончания ещё нет — не активирована. */
export const licenseStatusOf = (
	license: Pick<ILicense, 'expiresAt' | 'termMonths'>,
	now = new Date(),
): LicenseStatus => {
	if (!license.expiresAt) return license.termMonths ? 'pending' : 'perpetual'
	const exp = new Date(`${license.expiresAt}T00:00:00`).getTime()
	if (Number.isNaN(exp)) return 'perpetual'
	const today = startOfDay(now)
	if (exp < today) return 'expired'
	if (exp <= today + EXPIRING_SOON_DAYS * 86_400_000) return 'expiring'
	return 'active'
}

/** Дней до истечения (отрицательно — истекла N дней назад); null — бессрочная. */
export const licenseDaysLeft = (license: Pick<ILicense, 'expiresAt'>, now = new Date()): number | null => {
	if (!license.expiresAt) return null
	const exp = new Date(`${license.expiresAt}T00:00:00`).getTime()
	if (Number.isNaN(exp)) return null
	return Math.round((exp - startOfDay(now)) / 86_400_000)
}

export const LICENSE_STATUS_LABELS: Record<LicenseStatus, string> = {
	active: 'Активна',
	expiring: 'Истекает через',
	expired: 'Истекла',
	perpetual: 'Бессрочная',
	pending: 'Не активирована',
}

export const licenseHolderLabel = (a: { holderFullName: string; holderName: string; equipmentName: string }): string =>
	a.holderFullName || a.holderName || a.equipmentName || '—'

/** Есть ли свободные места для выдачи (totalSeats=0 — без лимита). */
export const hasFreeSeats = (license: Pick<ILicense, 'usedSeats' | 'totalSeats'>): boolean =>
	license.totalSeats <= 0 || license.usedSeats < license.totalSeats

/** Открытая ли задача продления: заявка есть и не в closed/cancelled. */
export const isOpenRenewalTask = (task: { ticketId: string | null; ticketStatus: string }): boolean =>
	Boolean(task.ticketId) && task.ticketStatus !== 'closed' && task.ticketStatus !== 'cancelled'
