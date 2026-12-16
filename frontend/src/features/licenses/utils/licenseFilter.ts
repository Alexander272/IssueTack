import type { ILicenseFilter, LicenseFilterValues, LicenseFocus } from '../types/license'

const FOCUS_VALUES: LicenseFocus[] = ['all', 'soon', 'expired', 'nofree', 'notactivated']

export const parseLicenseFocus = (value: string | null): LicenseFocus =>
	FOCUS_VALUES.includes(value as LicenseFocus) ? (value as LicenseFocus) : 'all'

const splitCsv = (value: string | null): string[] =>
	value
		? value
				.split(',')
				.map(v => v.trim())
				.filter(Boolean)
		: []

export type ParsedLicenseParams = {
	focus: LicenseFocus
	search: string
	values: LicenseFilterValues
}

/**
 * Единая точка чтения URL-параметров реестра (?focus=&q=&sites=&holders=&categories=&from=&to=;
 * легаси ?site= — одна площадка). Список, фасетные счётчики и экспорт в шапке
 * должны видеть один и тот же срез — парсинг и маппинг живут только здесь.
 */
export const parseLicenseFilterParams = (params: URLSearchParams): ParsedLicenseParams => {
	const sites = splitCsv(params.get('sites'))
	const legacySite = params.get('site')
	return {
		focus: parseLicenseFocus(params.get('focus')),
		search: params.get('q') ?? '',
		values: {
						siteIds: sites.length > 0 ? sites : legacySite ? [legacySite] : [],
			holderIds: splitCsv(params.get('holders')),
			categoryIds: splitCsv(params.get('categories')),
			expiresFrom: params.get('from') ?? '',
			expiresTo: params.get('to') ?? '',
		},
	}
}

/** Значения поповера обратно в URL-параметры (csv; пусто — удалить параметр). */
export const licenseFilterValuesToParams = (values: LicenseFilterValues): Record<string, string | null> => ({
	sites: values.siteIds.length > 0 ? values.siteIds.join(',') : null,
	site: null,
	holders: values.holderIds.length > 0 ? values.holderIds.join(',') : null,
	categories: values.categoryIds.length > 0 ? values.categoryIds.join(',') : null,
	from: values.expiresFrom || null,
	to: values.expiresTo || null,
})

/**
 * Сборка серверного фильтра: фасет-чип маппится в status/noFreeSeats,
 * измерения поповера — в vendors/siteIds/holderIds/диапазон срока.
 */
export const buildLicenseFilter = (args: {
	search?: string | null
	focus: LicenseFocus
	values?: LicenseFilterValues
	limit?: number
	offset?: number
}): ILicenseFilter => {
	const { search, focus, values, limit, offset } = args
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
		noFreeSeats: focus === 'nofree' || undefined,
		siteIds: values && values.siteIds.length > 0 ? values.siteIds : undefined,
		holderIds: values && values.holderIds.length > 0 ? values.holderIds : undefined,
		categoryIds: values && values.categoryIds.length > 0 ? values.categoryIds : undefined,
		expiresFrom: values?.expiresFrom || undefined,
		expiresTo: values?.expiresTo || undefined,
		sort: 'expiresAt_asc',
		limit,
		offset,
	}
}
