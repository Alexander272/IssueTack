import { useCallback, useEffect, useState } from 'react'

const STORAGE_KEY = '@issueTrack/licensesCollapsedCategoryGroups'

const loadCollapsed = (): string[] => {
	try {
		const saved = localStorage.getItem(STORAGE_KEY)
		if (!saved) return []
		const parsed: unknown = JSON.parse(saved)
		return Array.isArray(parsed)
			? parsed.filter((value): value is string => typeof value === 'string' && value.length > 0)
			: []
	} catch {
		return []
	}
}

/**
 * Свёрнутые группы категорий реестра лицензий (ключи групп — categoryId или
 * синтетический для «Без категории»): как свёрнутые группы заявок, переживает
 * перезагрузку; дебаунс записи — по образцу TaskTableGrouped.
 */
export const useCollapsedCategoryGroups = () => {
	const [collapsed, setCollapsed] = useState<string[]>(loadCollapsed)

	useEffect(() => {
		const timeoutId = setTimeout(() => {
			try {
				if (collapsed.length === 0) localStorage.removeItem(STORAGE_KEY)
				else localStorage.setItem(STORAGE_KEY, JSON.stringify(collapsed))
			} catch {
				/* хранилище может быть недоступно */
			}
		}, 300)
		return () => clearTimeout(timeoutId)
	}, [collapsed])

	const toggle = useCallback((key: string) => {
		setCollapsed(prev => (prev.includes(key) ? prev.filter(k => k !== key) : [...prev, key]))
	}, [])

	const isCollapsed = useCallback((key: string) => collapsed.includes(key), [collapsed])

	return { isCollapsed, toggle }
}
