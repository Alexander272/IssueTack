import { type FC, useCallback, useMemo, useState } from 'react'
import { Box, useMediaQuery, useTheme } from '@mui/material'

import { createDefaultEquipmentFilters, isTreeMode, type EquipmentFilters, type TypeFilter } from '../Toolbar/types'
import { useDebounce } from '@/hooks/useDebounce'
import {
	useGetAllEquipmentQuery,
	useGetEquipmentStatsQuery,
	useGetEquipmentTreeQuery,
	useLazyGetEquipmentExportQuery,
} from '../../equipmentApiSlice'
import { useCheckPermissions } from '@/features/access/hooks/checkPerms'
import { PermRules } from '@/features/access/constants/permissions'
import { Pagination } from '@/components/Pagination/Pagination'
import { EquipmentTable } from '../Table'
import { EquipmentToolbar } from '../Toolbar'
import { EquipmentTreeContext } from '../treeState'
import { EquipmentFlatRows } from './EquipmentFlatRows'
import { EquipmentRootRows } from './EquipmentTreeRows'
import { bundleRoots, sortNodes, toggleInSet } from './rows'

const PAGE_SIZE = 50

// Тип фильтра → is_kit для запроса: не задан («all») — не фильтровать, единицы / комплекты — только свои.
const IS_KIT_BY_TYPE: Record<TypeFilter, boolean | undefined> = { all: undefined, unit: false, kit: true }

type Props = {
	onOpen: (id: string) => void
	// Создание единицы — для кнопки пустого реестра; диалог живёт на странице.
	onCreate?: () => void
}

// Контейнер списка оборудования. Дерево грузится лениво (корни — страницей, дети —
// при раскрытии), тип сужает набор корней (единицы/комплекты). Поиск и фильтры,
// которые дерево не понимает, уводят в плоский серверный список. Так браузер не
// тянет весь справочник: на страницу приходит ровно то, что показано.
export const EquipmentList: FC<Props> = ({ onOpen, onCreate }) => {
	const theme = useTheme()
	// Узкий экран — строки-таблицы заменяются карточками. Считаем один раз здесь и
	// кладём в контекст: строки дерева получают раскладку без своих media query.
	const mobile = useMediaQuery(theme.breakpoints.down('md'))
	const canWrite = useCheckPermissions({ anyOf: [PermRules.Equipment.Write] })
	// Итог по реалму без фильтров — для пустого состояния реестра (тот же
	// запрос, что в шапке страницы: RTK Query отдаст из кэша).
	const { data: statsData } = useGetEquipmentStatsQuery()
	const registryEmpty = statsData?.data !== undefined && statsData.data.units + statsData.data.kits === 0
	const [filters, setFilters] = useState<EquipmentFilters>(createDefaultEquipmentFilters)
	const [page, setPage] = useState(0)
	const [expanded, setExpanded] = useState<Set<string>>(new Set())

	const { search, typeFilter, statuses, typeIds, holderIds, places, warrantyWithinDays } = filters
	const debouncedSearch = useDebounce(search, 300)
	const query = debouncedSearch.trim()
	const treeMode = isTreeMode(filters, query)
	// Тип сужает корни дерева; в плоском списке — обычный фильтр по is_kit.
	const isKit = IS_KIT_BY_TYPE[typeFilter]
	const selectedStatuses = statuses.length > 0 ? statuses : undefined

	const rootsQuery = useGetEquipmentTreeQuery(
		{
			statuses: selectedStatuses,
			isKit,
			search: query || undefined,
			limit: PAGE_SIZE,
			offset: page * PAGE_SIZE,
		},
		{ skip: !treeMode },
	)
	const flatQuery = useGetAllEquipmentQuery(
		{
			search: query || undefined,
			statuses: selectedStatuses,
			isKit,
			typeIds: typeIds.length > 0 ? typeIds : undefined,
			holderIds: holderIds.length > 0 ? holderIds : undefined,
			places: places.length > 0 ? JSON.stringify(places) : undefined,
			warrantyWithinDays: warrantyWithinDays > 0 ? warrantyWithinDays : undefined,
			limit: PAGE_SIZE,
			offset: page * PAGE_SIZE,
		},
		{ skip: treeMode },
	)

	const active = treeMode ? rootsQuery : flatQuery
	const loadedTotal = active.data?.total
	// Пока у нового ключа запроса нет данных (data === undefined), total === 0 — не обнуляем страницу.
	const total = loadedTotal ?? 0
	const isLoading = active.isFetching
	const totalPages = Math.ceil(total / PAGE_SIZE) || 1
	// Derived safePage: если данных ещё нет — оставляем page, иначе ограничиваем последней страницей.
	const safePage = loadedTotal === undefined ? page : Math.min(page, totalPages - 1)

	// Неактивный запрос пропущен (skip), но его данные остаются в кэше RTK Query после
	// переключения режима. Берём данные только активного, чтобы его мемо не пересчитывались
	// от чужих обновлений, и не создаём лишний useMemo ради `data?.data ?? []`.
	const rootsData = treeMode ? rootsQuery.data?.data : undefined
	const itemsData = treeMode ? undefined : flatQuery.data?.data

	const bundles = useMemo(() => bundleRoots(sortNodes(rootsData ?? [])), [rootsData])
	const flatItems = useMemo(() => sortNodes(itemsData ?? []), [itemsData])
	const empty = treeMode ? bundles.length === 0 : flatItems.length === 0

	// Сброс страницы и раскрытых узлов при смене фильтров.
	const handleFiltersChange = useCallback((updates: Partial<EquipmentFilters>) => {
		setFilters(prev => ({ ...prev, ...updates }))
		setPage(0)
		setExpanded(new Set())
	}, [])

	// Экспорт — вся выборка по текущим фильтрам (без пагинации дерева/списка):
	// та же форма параметров, что у плоского запроса, минус limit/offset.
	const [exportList] = useLazyGetEquipmentExportQuery()
	const handleExport = useCallback(async () => {
		await exportList({
			filter: {
				search: query || undefined,
				statuses: selectedStatuses,
				isKit,
				typeIds: typeIds.length > 0 ? typeIds : undefined,
				holderIds: holderIds.length > 0 ? holderIds : undefined,
				places: places.length > 0 ? JSON.stringify(places) : undefined,
				warrantyWithinDays: warrantyWithinDays > 0 ? warrantyWithinDays : undefined,
			},
			filename: `equipment-${new Date().toISOString().slice(0, 10)}.xlsx`,
		}).unwrap()
	}, [exportList, query, selectedStatuses, isKit, typeIds, holderIds, places, warrantyWithinDays])

	const handleResetFilters = useCallback(() => {
		setFilters(createDefaultEquipmentFilters())
		setPage(0)
		setExpanded(new Set())
	}, [])

	// Сброс страницы и раскрытых узлов при смене страницы пагинации.
	const handlePageChange = useCallback((p: number) => {
		setPage(p - 1)
		setExpanded(new Set())
	}, [])

	const toggle = useCallback((id: string) => setExpanded(prev => toggleInSet(prev, id)), [])

	// «Развернуть всё» раскрывает корни текущей страницы (глубже — по клику):
	// развернуть ленивое дерево целиком нельзя, не загрузив весь справочник.
	const toggleAll = useCallback(
		(expand: boolean) => {
			if (!expand) {
				setExpanded(new Set())
				return
			}
			const ids = (rootsData ?? []).filter(n => n.hasChildren).map(n => n.id)
			const keys = bundles.filter(b => b.type === 'group').map(b => b.key)
			setExpanded(prev => new Set([...prev, ...ids, ...keys]))
		},
		[rootsData, bundles],
	)

	// Строки дерева читают раскрытие/открытие из контекста: протаскивать их через
	// рекурсию TreeNode/NodeChildren не нужно.
	const treeState = useMemo(
		() => ({ tree: treeMode, mobile, expanded, toggle, open: onOpen, search: query }),
		[treeMode, mobile, expanded, toggle, onOpen, query],
	)

	return (
		<Box>
			<EquipmentToolbar
				filters={filters}
				onFiltersChange={handleFiltersChange}
				onReset={handleResetFilters}
				onToggleAll={toggleAll}
				onExport={handleExport}
			/>

			<EquipmentTreeContext.Provider value={treeState}>
				{/* Пагинация — в одной строке со счётчиком (как в архиве заявок):
				    таблицу рисует EquipmentTable, поэтому кнопки уезжают туда пропом. */}
				<EquipmentTable
					isLoading={isLoading}
					shown={treeMode ? (rootsData?.length ?? 0) : flatItems.length}
					total={total}
					empty={empty}
					registryEmpty={registryEmpty}
					canAdd={canWrite}
					onAdd={onCreate}
					pagination={
						totalPages > 1 ? (
							<Pagination page={safePage + 1} totalPages={totalPages} onClick={handlePageChange} />
						) : undefined
					}
				>
					{treeMode ? <EquipmentRootRows bundles={bundles} /> : <EquipmentFlatRows items={flatItems} />}
				</EquipmentTable>
			</EquipmentTreeContext.Provider>
		</Box>
	)
}
