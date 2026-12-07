import { TASK_COLUMNS, type TaskColumnField } from './taskView'

/**
 * Сортировка таблицы составная: клик по заголовку добавляет колонку к текущим
 * ключам, повторный клик меняет направление, третий — снимает ключ. Формат
 * строки (`priority_desc,dueDate_asc`) тот же, что понимает бэкенд, поэтому
 * сохранённые фильтры и ссылки остаются совместимыми.
 */
export type SortDirection = 'asc' | 'desc'

export interface SortKey {
	field: string
	direction: SortDirection
}

/** Тот же предел, что и на бэкенде: лишние ключи молча отбрасываются. */
export const MAX_SORT_KEYS = 3

const SORTABLE_FIELDS = new Set<string>(
	TASK_COLUMNS.filter(col => col.sortable).map(col => col.field),
)

export const parseSort = (sort: string): SortKey[] => {
	const keys: SortKey[] = []

	for (const part of sort.split(',')) {
		const key = part.trim()
		if (!key) continue

		const direction: SortDirection = key.endsWith('_desc') ? 'desc' : 'asc'
		const field = key.replace(/_(asc|desc)$/, '')
		if (!field) continue
		if (keys.some(item => item.field === field)) continue

		keys.push({ field, direction })
		if (keys.length === MAX_SORT_KEYS) break
	}

	return keys
}

export const serializeSort = (keys: SortKey[]): string =>
	keys
		.slice(0, MAX_SORT_KEYS)
		.map(key => `${key.field}_${key.direction}`)
		.join(',')

/**
 * Клик по заголовку:
 * - новый ключ добавляется последним (младшим);
 * - когда ключей уже максимум, новый вытесняет последний — клик всегда
 *   даёт видимый результат вместо «ничего не произошло»;
 * - активный ключ: asc → desc → снятие.
 */
export const toggleSortKey = (sort: string, field: string): string => {
	const keys = parseSort(sort)
	const index = keys.findIndex(key => key.field === field)

	if (index === -1) {
		const next = keys.length >= MAX_SORT_KEYS ? keys.slice(0, MAX_SORT_KEYS - 1) : keys
		return serializeSort([...next, { field, direction: 'asc' }])
	}

	const active = keys[index]
	if (active.direction === 'asc') {
		const next = [...keys]
		next[index] = { field, direction: 'desc' }
		return serializeSort(next)
	}

	return serializeSort(keys.filter(key => key.field !== field))
}

/**
 * Приведение сохранённой строки к тому, что реально понимает и покажет UI:
 * неизвестные колонки и всё после третьего ключа отбрасываются, иначе в шапке
 * висели бы бейджи для ключей, которые сервер молча проигнорировал.
 */
export const clampSort = (sort: unknown): string => {
	if (typeof sort !== 'string') return ''
	return serializeSort(parseSort(sort).filter(key => SORTABLE_FIELDS.has(key.field as TaskColumnField)))
}
