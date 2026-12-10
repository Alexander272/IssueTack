import { useCallback, useEffect, useState } from 'react'

import { clampSort } from './sort'

type TabSorts<T extends string> = Record<T, string>

/**
 * Сортировка таблицы у каждой вкладки своя. Раньше она лежала в общих фильтрах и
 * переезжала вместе с ними: отсортировал «Активные» по сроку — «Архив» остался
 * упорядочен по колонке, которой на этой вкладке нет (и наоборот, «Закрыта» на
 * активных). Поэтому значения хранятся по вкладкам, а у каждой вкладки есть свой
 * дефолт (архив — по дате закрытия).
 */
const readSorts = <T extends string>(
	storageKey: string,
	defaults: TabSorts<T>,
	legacy?: { storageKey: string; tab: T },
): TabSorts<T> => {
	const result = { ...defaults }

	try {
		const saved = localStorage.getItem(storageKey)
		if (saved) {
			const parsed = JSON.parse(saved) as Partial<Record<T, unknown>>
			for (const tab of Object.keys(defaults) as T[]) {
				const value = parsed[tab]
				if (typeof value === 'string') result[tab] = clampSort(value)
			}
			return result
		}

		// Миграция: до разделения по вкладкам сортировка лежала в сохранённых
		// фильтрах. Переносим её только на стартовую вкладку, чтобы не вернуть
		// прежнюю общую сортировку — у второй вкладки уже свой дефолт.
		const savedLegacy = legacy ? localStorage.getItem(legacy.storageKey) : null
		if (legacy && savedLegacy) {
			const value = (JSON.parse(savedLegacy) as { sort?: unknown }).sort
			if (typeof value === 'string') result[legacy.tab] = clampSort(value)
		}
	} catch {
		/* ignore */
	}

	return result
}

export interface TabbedSortState {
	sort: string
	setSort: (sort: string) => void
	resetSort: () => void
}

export const useTabbedSort = <T extends string>(
	tab: T,
	storageKey: string,
	defaults: TabSorts<T>,
	legacy?: { storageKey: string; tab: T },
): TabbedSortState => {
	const [sorts, setSorts] = useState<TabSorts<T>>(() => readSorts(storageKey, defaults, legacy))

	useEffect(() => {
		localStorage.setItem(storageKey, JSON.stringify(sorts))
	}, [sorts, storageKey])

	const setSort = useCallback(
		(sort: string) => {
			setSorts(prev => (prev[tab] === sort ? prev : { ...prev, [tab]: sort }))
		},
		[tab],
	)

	const resetSort = useCallback(() => {
		setSorts(prev => (prev[tab] === defaults[tab] ? prev : { ...prev, [tab]: defaults[tab] }))
	}, [tab, defaults])

	return { sort: sorts[tab] ?? defaults[tab], setSort, resetSort }
}
