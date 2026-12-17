import type { LicenseSortField } from '../types/license'

/**
 * Сортировка таблицы лицензий — как у заявок (features/tasks Table/sort):
 * клик по заголовку циклит направление, строка вида "seats_desc,expiresAt_asc"
 * до трёх ключей понимает бэкенд тем же парсером, что и заявки. Отличие одно:
 * новый ключ становится старшим (препендится), чтобы клик по «Места» сразу
 * выводил лицензии по местам наверх, а не добавлялся младшим тай-брейком;
 * снятие последнего ключа возвращает дефолт по сроку.
 */
export type LicenseSortDirection = 'asc' | 'desc'

export interface LicenseSortKey {
	field: LicenseSortField
	direction: LicenseSortDirection
}

/** Тот же предел, что и на бэкенде: лишние ключи молча отбрасываются. */
export const MAX_SORT_KEYS = 3

/** Дефолт реестра: скоро истекающие первыми. */
export const DEFAULT_SORT = 'expiresAt_asc'

const SORTABLE_FIELDS: ReadonlySet<string> = new Set<LicenseSortField>([
	'name',
	'seats',
	'expiresAt',
	'site',
	'purchaseDate',
])

export const parseSort = (sort: string): LicenseSortKey[] => {
	const keys: LicenseSortKey[] = []

	for (const part of sort.split(',')) {
		const key = part.trim()
		if (!key) continue

		const direction: LicenseSortDirection = key.endsWith('_desc') ? 'desc' : 'asc'
		const field = key.replace(/_(asc|desc)$/, '')
		if (!SORTABLE_FIELDS.has(field)) continue
		if (keys.some(item => item.field === field)) continue

		keys.push({ field: field as LicenseSortField, direction })
		if (keys.length === MAX_SORT_KEYS) break
	}

	return keys
}

export const serializeSort = (keys: LicenseSortKey[]): string =>
	keys
		.slice(0, MAX_SORT_KEYS)
		.map(key => `${key.field}_${key.direction}`)
		.join(',')

/**
 * Клик по заголовку:
 * - новый ключ становится старшим; когда ключей уже максимум, последний
 *   (младший) вытесняется — клик всегда даёт видимый результат;
 * - активный ключ: asc → desc → снятие (пустой результат — дефолт по сроку).
 */
export const toggleSortKey = (sort: string, field: LicenseSortField): string => {
	const keys = parseSort(sort)
	const index = keys.findIndex(key => key.field === field)

	if (index === -1) {
		const head: LicenseSortKey = { field, direction: 'asc' }
		return serializeSort([head, ...keys].slice(0, MAX_SORT_KEYS))
	}

	const active = keys[index]
	if (active.direction === 'asc') {
		const next = [...keys]
		const flipped: LicenseSortKey = { field, direction: 'desc' }
		next[index] = flipped
		return serializeSort(next)
	}

	const next = keys.filter(key => key.field !== field)
	return next.length > 0 ? serializeSort(next) : DEFAULT_SORT
}

/**
 * Приведение строки из URL к тому, что реально понимает и покажет UI:
 * неизвестные колонки и всё после третьего ключа отбрасываются; пустой
 * результат — дефолт по сроку.
 */
export const clampSort = (sort: unknown): string => {
	if (typeof sort !== 'string') return DEFAULT_SORT
	const keys = parseSort(sort)
	return keys.length > 0 ? serializeSort(keys) : DEFAULT_SORT
}
