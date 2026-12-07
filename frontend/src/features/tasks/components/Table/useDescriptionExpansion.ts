import { useCallback, useEffect, useMemo, useState } from 'react'

import type { ITask } from '../../types/task'

/**
 * Состояние раскрытия описаний в строках списка живёт отдельно от настроек
 * таблицы: настройки — это «как выглядит таблица», а раскрытие — действие
 * пользователя над конкретными заявками, и сброс настроек его не трогает.
 *
 * Хранится не список раскрытых заявок, а флаг «раскрыто по умолчанию» плюс
 * исключения — id строк, состояние которых отличается от флага. Так «развернуть
 * все» на списке любого размера пишет один boolean, а не килобайты id.
 */
const STORAGE_KEY = '@issueTrack/taskDescriptionsExpanded'
const STORAGE_VERSION = 1

interface StoredState {
	/** Раскрыты ли описания по умолчанию. */
	defaultExpanded: boolean
	/** id строк, состояние которых противоположно defaultExpanded. */
	exceptions: string[]
}

const emptyState = (): StoredState => ({ defaultExpanded: false, exceptions: [] })

const normalize = (raw: unknown): StoredState => {
	if (!raw || typeof raw !== 'object') return emptyState()

	const data = raw as Record<string, unknown>
	if (data.v !== STORAGE_VERSION) return emptyState()

	const exceptions = Array.isArray(data.exceptions)
		? Array.from(
				new Set(
					data.exceptions.filter(
						(value): value is string => typeof value === 'string' && value.length > 0,
					),
				),
			)
		: []

	return { defaultExpanded: data.defaultExpanded === true, exceptions }
}

const loadState = (): StoredState => {
	try {
		const saved = localStorage.getItem(STORAGE_KEY)
		if (!saved) return emptyState()
		return normalize(JSON.parse(saved))
	} catch {
		return emptyState()
	}
}

export interface DescriptionExpansionState {
	isExpanded: (id: string) => boolean
	/** Клик по шеврону строки: переключает состояние относительно дефолта. */
	toggle: (id: string) => void
	/** «Развернуть все»: все раскрыты, отдельных id не храним. */
	expandAll: () => void
	/** «Свернуть все»: полный дефолт, ключ из localStorage удаляется. */
	collapseAll: () => void
	/** Все строки с непустым описанием раскрыты (с учётом исключений). */
	allExpanded: boolean
	/** Есть ли в выдаче хотя бы одна строка с описанием. */
	hasDescriptions: boolean
}

export const useDescriptionExpansion = (tasks: ITask[]): DescriptionExpansionState => {
	const [state, setState] = useState<StoredState>(loadState)

	const exceptions = useMemo(() => new Set(state.exceptions), [state.exceptions])

	// Дебаунс как у состояния групп: пачка кликов подряд не пишет в хранилище на каждый.
	useEffect(() => {
		const timeoutId = setTimeout(() => {
			try {
				if (!state.defaultExpanded && state.exceptions.length === 0) {
					localStorage.removeItem(STORAGE_KEY)
					return
				}
				localStorage.setItem(
					STORAGE_KEY,
					JSON.stringify({ v: STORAGE_VERSION, defaultExpanded: state.defaultExpanded, exceptions: state.exceptions }),
				)
			} catch {
				/* хранилище может быть недоступно — состояние просто не переживёт перезагрузку */
			}
		}, 300)

		return () => clearTimeout(timeoutId)
	}, [state])

	const toggle = useCallback((id: string) => {
		setState(prev => {
			const next = new Set(prev.exceptions)
			if (next.has(id)) next.delete(id)
			else next.add(id)
			return { defaultExpanded: prev.defaultExpanded, exceptions: [...next] }
		})
	}, [])

	const expandAll = useCallback(() => setState({ defaultExpanded: true, exceptions: [] }), [])
	const collapseAll = useCallback(() => setState({ defaultExpanded: false, exceptions: [] }), [])

	const isExpanded = useCallback(
		(id: string) => state.defaultExpanded !== exceptions.has(id),
		[state.defaultExpanded, exceptions],
	)

	const describedTasks = useMemo(() => tasks.filter(task => Boolean(task.description?.trim())), [tasks])
	const allExpanded =
		describedTasks.length > 0 && describedTasks.every(task => state.defaultExpanded !== exceptions.has(task.id))

	return {
		isExpanded,
		toggle,
		expandAll,
		collapseAll,
		allExpanded,
		hasDescriptions: describedTasks.length > 0,
	}
}
