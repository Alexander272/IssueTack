import type {
	ILicenseFilter,
	LicenseFilterValues,
	LicenseFocus,
	LicenseGroupBy,
} from '../types/license'
import { clampSort, DEFAULT_SORT } from './licenseSort'

const FOCUS_VALUES: LicenseFocus[] = ['all', 'soon', 'expired', 'nofree', 'notactivated']

export const parseLicenseFocus = (value: string | null): LicenseFocus =>
	FOCUS_VALUES.includes(value as LicenseFocus) ? (value as LicenseFocus) : 'all'

/** Сортировка из URL: составная строка до трёх ключей, битая — дефолт по сроку. */
export const parseLicenseSort = (value: string | null): string => clampSort(value)

export const parseLicenseGroupBy = (value: string | null): LicenseGroupBy =>
	value === 'category' ? 'category' : ''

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
	sort: string
	groupBy: LicenseGroupBy
}

/**
 * Единая точка чтения URL-параметров реестра (?focus=&q=&sites=&holders=&equipment=&categories=&from=&to=&sort=&group=;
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
			equipmentIds: splitCsv(params.get('equipment')),
			categoryIds: splitCsv(params.get('categories')),
			expiresFrom: params.get('from') ?? '',
			expiresTo: params.get('to') ?? '',
		},
		sort: parseLicenseSort(params.get('sort')),
		groupBy: parseLicenseGroupBy(params.get('group')),
	}
}

/** Значения поповера обратно в URL-параметры (csv; пусто — удалить параметр). */
export const licenseFilterValuesToParams = (values: LicenseFilterValues): Record<string, string | null> => ({
	sites: values.siteIds.length > 0 ? values.siteIds.join(',') : null,
	site: null,
	holders: values.holderIds.length > 0 ? values.holderIds.join(',') : null,
	equipment: values.equipmentIds.length > 0 ? values.equipmentIds.join(',') : null,
	categories: values.categoryIds.length > 0 ? values.categoryIds.join(',') : null,
	from: values.expiresFrom || null,
	to: values.expiresTo || null,
})

/**
 * Сборка серверного фильтра: фасет-чип маппится в status/noFreeSeats,
 * измерения поповера — в siteIds/holderIds/equipmentIds/categoryIds/диапазон срока,
 * сортировка/группировка — как выбрал пользователь (дефолт — по сроку).
 */
export const buildLicenseFilter = (args: {
	search?: string | null
	focus: LicenseFocus
	values?: LicenseFilterValues
	sort?: string
	groupBy?: LicenseGroupBy
	limit?: number
	offset?: number
}): ILicenseFilter => {
	const { search, focus, values, sort, groupBy, limit, offset } = args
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
		equipmentIds: values && values.equipmentIds.length > 0 ? values.equipmentIds : undefined,
		categoryIds: values && values.categoryIds.length > 0 ? values.categoryIds : undefined,
		expiresFrom: values?.expiresFrom || undefined,
		expiresTo: values?.expiresTo || undefined,
		sort: sort ?? DEFAULT_SORT,
		groupBy: groupBy || undefined,
		limit,
		offset,
	}
}
