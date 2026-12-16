import { useCallback, useEffect, useMemo, useState } from 'react'

/**
 * Состояние раскрытия строк таблицы (описание заявок, держатели лицензий):
 * хранится не список раскрытых id, а флаг «раскрыто по умолчанию» плюс
 * исключения — строки, чьё состояние противоположно дефолту. Так
 * «развернуть все» на списке любого размера пишет один boolean, а не
 * килобайты id. Формат хранилища общий: { v, defaultExpanded, exceptions }.
 */
const STORAGE_VERSION = 1

interface StoredState {
	/** Раскрыты ли строки по умолчанию. */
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
				new Set(data.exceptions.filter((value): value is string => typeof value === 'string' && value.length > 0)),
			)
		: []

	return { defaultExpanded: data.defaultExpanded === true, exceptions }
}

const loadState = (storageKey: string): StoredState => {
	try {
		const saved = localStorage.getItem(storageKey)
		if (!saved) return emptyState()
		return normalize(JSON.parse(saved))
	} catch {
		return emptyState()
	}
}

export interface RowExpansionItem {
	id: string
	/** Есть ли у строки раскрываемое содержимое (пустые строки в «все» не участвуют). */
	hasContent: boolean
}

export interface RowExpansionState {
	isExpanded: (id: string) => boolean
	/** Клик по шеврону строки: переключает состояние относительно дефолта. */
	toggle: (id: string) => void
	/** «Развернуть все»: все раскрыты, отдельных id не храним. */
	expandAll: () => void
	/** «Свернуть все»: полный дефолт, ключ из localStorage удаляется. */
	collapseAll: () => void
	/** Все строки с содержимым раскрыты (с учётом исключений). */
	allExpanded: boolean
	/** Есть ли в выдаче хотя бы одна строка с содержимым. */
	hasItems: boolean
}

export const useRowExpansion = (items: RowExpansionItem[], storageKey: string): RowExpansionState => {
	const [state, setState] = useState<StoredState>(() => loadState(storageKey))

	const exceptions = useMemo(() => new Set(state.exceptions), [state.exceptions])

	// Дебаунс: пачка кликов подряд не пишет в хранилище на каждый.
	useEffect(() => {
		const timeoutId = setTimeout(() => {
			try {
				if (!state.defaultExpanded && state.exceptions.length === 0) {
					localStorage.removeItem(storageKey)
					return
				}
				localStorage.setItem(
					storageKey,
					JSON.stringify({ v: STORAGE_VERSION, defaultExpanded: state.defaultExpanded, exceptions: state.exceptions }),
				)
			} catch {
				/* хранилище может быть недоступно — состояние просто не переживёт перезагрузку */
			}
		}, 300)

		return () => clearTimeout(timeoutId)
	}, [state, storageKey])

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

	const contentItems = useMemo(() => items.filter(item => item.hasContent), [items])
	const allExpanded =
		contentItems.length > 0 && contentItems.every(item => state.defaultExpanded !== exceptions.has(item.id))

	return {
		isExpanded,
		toggle,
		expandAll,
		collapseAll,
		allExpanded,
		hasItems: contentItems.length > 0,
	}
}
