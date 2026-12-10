import { useState, useCallback, useMemo, useEffect } from 'react'
import { Box, Typography, Tab, Tabs } from '@mui/material'
import { Pin, Star } from 'lucide-mui'

import type { GroupByField } from '@/features/tasks/constants/taskMaps'
import type { FilterValues } from '@/features/tasks/components/filters'
import type { ITaskFilter } from '@/features/tasks/types/task'
import { statusOptionsFor, TASKS_PAGE_SIZE } from '@/features/tasks/constants/taskMaps'
import { useAppSelector } from '@/hooks/redux'
import { clampHiddenFields } from '@/features/tasks/utils/clampFilters'
import { getHasNoGroups } from '@/features/user/userSlice'
import { TaskFilters } from '@/features/tasks/components/filters'
import { TaskListView, useTabbedSort, useTaskTableSettings } from '@/features/tasks/components/Table'

type FavoriteTab = 'temporary' | 'permanent'

// Сортировка у вкладок своя: закреплённые и избранные не задают порядок друг другу.
const DEFAULT_SORTS: Record<FavoriteTab, string> = {
	temporary: 'dueDate_asc',
	permanent: 'dueDate_asc',
}

const DEFAULT_FILTERS: FilterValues = {
	search: '',
	groupBy: 'site',
	groupEnabled: true,

	ticketNumber: undefined,
	ownerId: undefined,
	siteIds: undefined,
	dueDateFrom: undefined,
	dueDateTo: undefined,
	priorities: undefined,
	assigneeId: undefined,
	statuses: undefined,
}

export const FavoritesPage = () => {
	const hasNoGroups = useAppSelector(getHasNoGroups)

	const STORAGE_KEY = '@issueTrack/favoritesFilters'
	const SORTS_KEY = '@issueTrack/favoritesSorts'

	// clampStatuses — фильтр по статусам должен уметься во вкладку: сохранённые
	// в localStorage статусы сверх допустимых выкидываем, иначе висящий чип
	// в фильтре даёт всегда пустой список.
	const clampStatuses = (f: FilterValues, isArchiveTab: boolean): FilterValues => {
		const allowed = new Set(statusOptionsFor(isArchiveTab, 'favorites'))
		const statuses = f.statuses?.filter(s => allowed.has(s))
		if (statuses === undefined) return f
		if (statuses.length === (f.statuses?.length ?? -1)) return f
		return { ...f, statuses }
	}

	// clampHiddenFields — «обычному пользователю» без групп срок и приоритет не показываются,
	// поэтому сохранённые значения этих фильтров и группировки вычищаем (иначе невидимый
	// фильтр продолжит резать список).
	const clampFilters = useCallback(
		(f: FilterValues): FilterValues =>
			clampHiddenFields(f, { hasNoGroups, defaults: DEFAULT_FILTERS, mode: 'filters' }),
		[hasNoGroups],
	)

	const loadFilters = (): FilterValues => {
		try {
			const saved = localStorage.getItem(STORAGE_KEY)
			if (saved) {
				const parsed = { ...DEFAULT_FILTERS, ...JSON.parse(saved) } as FilterValues & { sort?: unknown }
				// Сортировка переехала в отдельный ключ по вкладкам (useTabbedSort);
				// старый sort в фильтрах больше не нужен.
				delete parsed.sort
				return clampFilters(clampStatuses(parsed, false))
			}
		} catch {
			/* ignore */
		}
		return DEFAULT_FILTERS
	}

	const [filters, setFilters] = useState<FilterValues>(loadFilters)
	const [page, setPage] = useState(0)
	const [tab, setTab] = useState<FavoriteTab>('temporary')
	const { sort, setSort, resetSort } = useTabbedSort(tab, SORTS_KEY, DEFAULT_SORTS, {
		storageKey: STORAGE_KEY,
		tab: 'temporary',
	})
	// Настройки таблицы общие с «Заявками» (один ключ localStorage) и не сбрасываются
	// вместе с фильтрами.
	const tableSettings = useTaskTableSettings()

	// Роль могла стать «без групп» при смене реалма — скрытые фильтры не вычищаем
	// из состояния (иначе setState в эффекте), а отдаём производное значение.
	const effectiveFilters = useMemo(() => clampFilters(filters), [filters, clampFilters])

	useEffect(() => {
		localStorage.setItem(STORAGE_KEY, JSON.stringify(effectiveFilters))
	}, [effectiveFilters, STORAGE_KEY])

	const isArchive = tab === 'permanent'

	// Избранное живёт вне статусного split'а: звезда ставится на любой статус (включая
	// закрытые), пин — только на активные. «Избранные» (permanent) — все статусы,
	// «Закреплённые» (temporary) — только активные; бэкенд statusMode для избранного не применяет.
	const statusOptions = useMemo(() => statusOptionsFor(isArchive, 'favorites'), [isArchive])

	const queryFilter: ITaskFilter = useMemo(
		() => ({
			number: effectiveFilters.ticketNumber ? Number(effectiveFilters.ticketNumber) : undefined,
			ownerId: effectiveFilters.ownerId ?? undefined,
			assigneeId: effectiveFilters.assigneeId ?? undefined,
			siteIds: effectiveFilters.siteIds?.length ? effectiveFilters.siteIds : undefined,
			priorities: effectiveFilters.priorities?.length ? effectiveFilters.priorities : undefined,
			statuses: effectiveFilters.statuses?.length ? effectiveFilters.statuses : undefined,
			dueDateFrom: effectiveFilters.dueDateFrom || undefined,
			dueDateTo: effectiveFilters.dueDateTo || undefined,
			search: effectiveFilters.search || undefined,
			sort,
			favoritesType: tab,
			// archived для избранного — только триггер пагинации (бэкенд statusMode
			// при FavoritesByUser не применяет, статусы не режутся по вкладке).
			archived: isArchive || undefined,
			limit: isArchive ? TASKS_PAGE_SIZE : undefined,
			offset: isArchive ? page * TASKS_PAGE_SIZE : undefined,
		}),
		[effectiveFilters, tab, page, isArchive, sort],
	)

	const handleFilterChange = useCallback((patch: Partial<FilterValues>) => {
		setFilters(prev => ({ ...prev, ...patch }))
		setPage(0)
	}, [])

	const handleReset = useCallback(() => {
		setFilters(DEFAULT_FILTERS)
		setPage(0)
		resetSort()
		localStorage.removeItem(STORAGE_KEY)
	}, [STORAGE_KEY, resetSort])

	// Смена сортировки меняет порядок строк — архивную пагинацию возвращаем на первую.
	const handleSortChange = useCallback(
		(value: string) => {
			setSort(value)
			setPage(0)
		},
		[setSort],
	)

	const handlePageChange = useCallback((p: number) => setPage(p - 1), [])

	return (
		<Box sx={{ p: 3 }}>
			<Box sx={{ mb: 1 }}>
				<Typography variant='h5' sx={{ fontWeight: 700, color: '#1f2937' }}>
					Избранное
				</Typography>
				<Typography variant='body2' sx={{ color: '#6b7280', display: { xs: 'none', sm: 'block' } }}>
					Закреплённые и отмеченные звёздочкой заявки
				</Typography>
			</Box>

			<Tabs
				value={tab}
				onChange={(_, v: FavoriteTab) => {
					setTab(v)
					setPage(0)
					setFilters(prev => clampStatuses(prev, v === 'permanent'))
				}}
				sx={{
					mb: 2,
					borderBottom: '1px solid #e5e7eb',
					minHeight: 36,
					'& .MuiTab-root': { minHeight: 36, py: 0, textTransform: 'none' },
				}}
			>
				<Tab value='temporary' label='Закреплённые' iconPosition='start' icon={<Pin sx={{ fontSize: 14 }} />} />
				<Tab value='permanent' label='Избранные' iconPosition='start' icon={<Star sx={{ fontSize: 14 }} />} />
			</Tabs>

			<TaskFilters
				filters={effectiveFilters}
				onChange={handleFilterChange}
				onReset={handleReset}
				hideGrouping={isArchive}
				statusOptions={statusOptions}
				isArchive={isArchive}
				tableSettings={tableSettings}
			/>

			<TaskListView
				filters={queryFilter}
				isArchive={isArchive}
				groupBy={effectiveFilters.groupBy as GroupByField}
				groupEnabled={!isArchive && effectiveFilters.groupEnabled}
				sort={sort}
				onSortChange={handleSortChange}
				page={page}
				onPageChange={handlePageChange}
				settings={tableSettings.settings}
			/>
		</Box>
	)
}
