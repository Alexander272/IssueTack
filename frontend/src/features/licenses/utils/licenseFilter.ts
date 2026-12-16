import type { ILicenseFilter, LicenseFocus } from '../types/license'

const FOCUS_VALUES: LicenseFocus[] = ['all', 'soon', 'expired', 'nofree', 'notactivated']

export const parseLicenseFocus = (value: string | null): LicenseFocus =>
	FOCUS_VALUES.includes(value as LicenseFocus) ? (value as LicenseFocus) : 'all'

/**
 * Единая сборка фильтра реестра из параметров вида (URL: ?focus=&site=&q=):
 * список, фасетные счётчики и экспорт в шапке должны видеть один и тот же
 * срез, поэтому маппинг фокус→status/noFreeSeats живёт только здесь.
 */
export const buildLicenseFilter = (args: {
	search?: string | null
	siteId?: string | null
	focus: LicenseFocus
	limit?: number
	offset?: number
}): ILicenseFilter => {
	const { search, siteId, focus, limit, offset } = args
	return {
		search: search?.trim() || undefined,
		status:
			focus === 'soon'
				? 'expiring'
				: focus === 'expired'
					? 'expired'
					: focus === 'notactivated'
						? 'pending'
						: undefined,
		siteId: siteId ?? undefined,
		noFreeSeats: focus === 'nofree' || undefined,
		sort: 'expiresAt_asc',
		limit,
		offset,
	}
}
