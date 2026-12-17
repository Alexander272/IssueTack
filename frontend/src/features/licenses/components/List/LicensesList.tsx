import { type FC, useCallback, useMemo, useState } from 'react'
import { useSearchParams } from 'react-router'
import { Alert, Box } from '@mui/material'

import { Pagination } from '@/components/Pagination/Pagination'
import { useCheckPermissions } from '@/features/access/hooks/checkPerms'
import { PermRules } from '@/features/access/constants/permissions'
import { useDebounce } from '@/hooks/useDebounce'
import { useRowExpansion } from '@/hooks/useRowExpansion'
import { pluralize } from '@/utils/plural'
import { ConfirmDialog } from '@/components/Dialogs/ConfirmDialog'
import type {
	ILicense,
	ILicenseHolderRef,
	ILicenseFilter,
	LicenseFilterValues,
	LicenseFocus,
	LicenseGroupBy,
} from '../../types/license'
import { DEFAULT_SORT } from '../../utils/licenseSort'
import {
	useGetLicensesQuery,
	useGetLicenseStatsQuery,
	useReturnLicenseAssignmentMutation,
} from '../../licensesApiSlice'
import { buildLicenseFilter, licenseFilterValuesToParams, parseLicenseFilterParams } from '../../utils/licenseFilter'
import { LicenseCard } from '../LicenseCard'
import { SummaryChips } from '../SummaryChips'
import { Toolbar } from '../Toolbar'
import { AssignLicenseDialog } from '../AssignLicenseDialog'
import { LicensesTable, LicenseRow } from '../Table'
import {
	MobileCategoryGroupHeader,
	TableCategoryGroupHeader,
	type CategoryGroupHeaderProps,
} from '../Table/CategoryGroupHeader'
import { groupLicensesByCategory, type LicenseCategoryGroup } from './groupLicenses'
import { useCollapsedCategoryGroups } from './useCollapsedCategoryGroups'

const PAGE_SIZE = 20
// Защитный лимит сгруппированного вида: реестр лицензий невелик, но рендер
// тысяч строк в DOM — тоже тормоз; при усечении честно показываем плашку.
const GROUPED_LIMIT = 500

type Props = {
	onOpen: (id: string) => void
	// Создание лицензии — для кнопки пустого реестра; диалог живёт на странице.
	onCreate?: () => void
	// «Продлить» в раскрытой строке — редактирование карточки на странице.
	onEdit?: (license: ILicense) => void
}

// Фасет, поиск, измерения поповера, сортировка и группировка персистятся в URL
// (?focus=soon&q=…&sites=…&categories=…&sort=seats_desc&group=category):
// ссылка коллеге показывает тот же срез, обновление страницы вид не сбрасывает.
// Сгруппированный вид грузится без пагинации (с защитным лимитом), иначе
// группа разрывается между страницами и счётчики групп врут.

// Контейнер списка лицензий — как EquipmentList: состояние фильтров и
// страницы, запросы, сборка строк/карточек; шапка, чипы сводки, тулбар,
// таблица и модалки — презентационные компоненты рядом. Фильтры — источник
// правды URL (?focus=&site=&q=), их же читает экспорт в шапке страницы.
export const LicensesList: FC<Props> = ({ onOpen, onCreate, onEdit }) => {
	const canWrite = useCheckPermissions({ anyOf: [PermRules.Licenses.Write] })
	const [searchParams, setSearchParams] = useSearchParams()
	const queryString = searchParams.toString()
	const { focus, search: searchText, values: filterValues, sort, groupBy } = useMemo(
		() => parseLicenseFilterParams(new URLSearchParams(queryString)),
		[queryString],
	)
	const grouped = groupBy === 'category'
	const debouncedSearch = useDebounce(searchText, 300)
	const [page, setPage] = useState(0)

	// Любой URL-фильтр меняется снаружи (чипы/поповер/ссылка) — страницу
	// сбрасываем паттерном «adjust state during render» (без эффекта и лишнего запроса).
	const [prevQueryString, setPrevQueryString] = useState(queryString)
	if (prevQueryString !== queryString) {
		setPrevQueryString(queryString)
		setPage(0)
	}

	const filter: ILicenseFilter = useMemo(
		() =>
			buildLicenseFilter({
				search: debouncedSearch,
				focus,
				values: filterValues,
				sort,
				groupBy,
				limit: grouped ? GROUPED_LIMIT : PAGE_SIZE,
				offset: grouped ? 0 : page * PAGE_SIZE,
			}),
		[debouncedSearch, focus, filterValues, page, sort, groupBy, grouped],
	)

	const { data, isLoading } = useGetLicensesQuery(filter)
	// Фасетные счётчики: множество без самого фасета (поиск и измерения
	// поповера те же) — чип показывает результат клика при текущем виде.
	const facetedFilter: ILicenseFilter = useMemo(
		() => buildLicenseFilter({ search: debouncedSearch, focus: 'all', values: filterValues }),
		[debouncedSearch, filterValues],
	)
	const { data: statsData } = useGetLicenseStatsQuery(facetedFilter)
	const stats = statsData?.data
	// Глобальный итог реалма (без фильтров) — только для пустого состояния реестра.
	const { data: globalStatsData } = useGetLicenseStatsQuery({})
	const registryEmpty = globalStatsData?.data !== undefined && globalStatsData.data.total === 0

	const licenses = useMemo(() => data?.data ?? [], [data])
	// Раскрытие держателей строк (как описания в заявках): дефолт+исключения
	// в localStorage, «развернуть все» — один boolean.
	const holdersExpansion = useRowExpansion(
		licenses.map(license => ({ id: license.id, hasContent: license.holders.length > 0 })),
		'@issueTrack/licenseHoldersExpanded',
	)
	// Группировка по категориям: сервер отдаёт уже сгруппированный порядок
	// (категория — по имени, без категории — последней), клиент только режет
	// на группы и держит свёрнутость заголовков.
	const categoryGroups = useMemo(() => groupLicensesByCategory(licenses), [licenses])
	const collapsedGroups = useCollapsedCategoryGroups()
	const total = data?.total ?? 0
	// Сгруппированный запрос упёрся в защитный лимит — группы дальше не загружены.
	const groupedTruncated = grouped && !isLoading && total > licenses.length
	const totalPages = Math.ceil(total / PAGE_SIZE) || 1
	const displayPage = Math.min(page, totalPages - 1)

	// Все фильтры живут в URL одним источником правды: обработчики только
	// патчат параметры (пустое значение — удалить параметр), страница сбрасывается общим паттерном выше.
	const updateParams = useCallback(
		(patch: Record<string, string | null>) => {
			setSearchParams(
				prev => {
					const params = new URLSearchParams(prev)
					Object.entries(patch).forEach(([key, value]) => {
						if (value) params.set(key, value)
						else params.delete(key)
					})
					return params
				},
				{ replace: true },
			)
			setPage(0)
		},
		[setSearchParams],
	)

	const handleSearchChange = useCallback(
		(value: string) => updateParams({ q: value || null }),
		[updateParams],
	)
	const handleSortChange = useCallback(
		(value: string) => updateParams({ sort: value === DEFAULT_SORT ? null : value }),
		[updateParams],
	)
	const handleGroupChange = useCallback(
		(value: LicenseGroupBy) => updateParams({ group: value === 'category' ? 'category' : null }),
		[updateParams],
	)
	const handleFocusChange = useCallback(
		(next: LicenseFocus) => updateParams({ focus: next === 'all' ? null : next }),
		[updateParams],
	)
	const handleFiltersChange = useCallback(
		(patch: Partial<LicenseFilterValues>) =>
			updateParams(licenseFilterValuesToParams({ ...filterValues, ...patch })),
		[updateParams, filterValues],
	)
	const handleResetSectionFilters = useCallback(
		() =>
			updateParams(
				licenseFilterValuesToParams({
					siteIds: [],
					holderIds: [],
					equipmentIds: [],
					categoryIds: [],
					expiresFrom: '',
					expiresTo: '',
				}),
			),
		[updateParams],
	)

	// Действия из раскрытой строки реестра: назначение на свободное место
	// (диалог выдачи), открепление держателя (возврат с подтверждением),
	// продление (ручной запуск задачи — ошибки тостит слайс).
	const [assignTargetId, setAssignTargetId] = useState<string | null>(null)
	const [detachTarget, setDetachTarget] = useState<{ licenseId: string; licenseName: string; holder: ILicenseHolderRef } | null>(null)
	const [returnAssignment] = useReturnLicenseAssignmentMutation()

	const assignLicense = assignTargetId ? licenses.find(l => l.id === assignTargetId) : undefined

	const handleDetachConfirm = async () => {
		if (!detachTarget) return
		try {
			await returnAssignment({
				id: detachTarget.licenseId,
				assignmentId: detachTarget.holder.id,
				body: { comment: '' },
			}).unwrap()
		} catch {
			// Ошибку уже показал apiSlice.
		}
		setDetachTarget(null)
	}

	const sectionsActive =
		filterValues.categoryIds.length > 0 ||
		filterValues.siteIds.length > 0 ||
		filterValues.holderIds.length > 0 ||
		filterValues.equipmentIds.length > 0 ||
		filterValues.expiresFrom !== '' ||
		filterValues.expiresTo !== ''
	const viewActive = sort !== DEFAULT_SORT || grouped
	const filtersActive = searchText.trim() !== '' || focus !== 'all' || sectionsActive || viewActive
	const handleResetFilters = useCallback(() => {
		updateParams({
			q: null,
			focus: null,
			sort: null,
			group: null,
			...licenseFilterValuesToParams({
				siteIds: [],
				holderIds: [],
				equipmentIds: [],
				categoryIds: [],
				expiresFrom: '',
				expiresTo: '',
			}),
		})
	}, [updateParams])

	const renderLicenseRow = (license: ILicense) => (
		<LicenseRow
			key={license.id}
			license={license}
			onOpen={onOpen}
			expanded={holdersExpansion.isExpanded(license.id)}
			onToggleHolders={() => holdersExpansion.toggle(license.id)}
			canWrite={canWrite}
			onAssignFreeSeat={() => setAssignTargetId(license.id)}
			onDetachHolder={holder => setDetachTarget({ licenseId: license.id, licenseName: license.name, holder })}
			onExtend={() => onEdit?.(license)}
		/>
	)
	const renderLicenseCard = (license: ILicense) => (
		<LicenseCard key={license.id} license={license} onOpen={onOpen} />
	)
	const renderGroupHeader = (group: LicenseCategoryGroup, Header: FC<CategoryGroupHeaderProps>) => (
		<Header
			key={`group-${group.key}`}
			label={group.label}
			count={group.licenses.length}
			collapsed={collapsedGroups.isCollapsed(group.key)}
			onToggle={() => collapsedGroups.toggle(group.key)}
		/>
	)

	return (
		<>
			{stats && (
				<Box sx={{ mb: 2 }}>
					<SummaryChips stats={stats} focus={focus} onFocusChange={handleFocusChange} />
				</Box>
			)}
			<Toolbar
				search={searchText}
				onSearchChange={handleSearchChange}
				groupBy={groupBy}
				onGroupChange={handleGroupChange}
				filters={filterValues}
				onFiltersChange={handleFiltersChange}
				onResetSectionFilters={handleResetSectionFilters}
				onResetFilters={handleResetFilters}
				showReset={filtersActive}
			/>

			{groupedTruncated && (
				<Alert severity='info' sx={{ mb: 2 }}>
					Группировка показывает первые {GROUPED_LIMIT} из {total}{' '}
					{pluralize(total, ['лицензии', 'лицензии', 'лицензий'])}. Для полного списка включите фильтр
					или выключите группировку.
				</Alert>
			)}

			<LicensesTable
				isLoading={isLoading}
				shown={licenses.length}
				total={total}
				empty={licenses.length === 0}
				registryEmpty={registryEmpty}
				canAdd={canWrite}
				onAdd={onCreate}
				pagination={
					!grouped && totalPages > 1 ? (
						<Pagination page={displayPage + 1} totalPages={totalPages} onClick={p => setPage(p - 1)} />
					) : undefined
				}
				holdersExpansion={holdersExpansion}
				sort={sort}
				onSortChange={handleSortChange}
				desktopRows={
					grouped
						? categoryGroups.flatMap(group => [
								renderGroupHeader(group, TableCategoryGroupHeader),
								...(collapsedGroups.isCollapsed(group.key) ? [] : group.licenses.map(renderLicenseRow)),
							])
						: licenses.map(renderLicenseRow)
				}
				mobileCards={
					grouped
						? categoryGroups.flatMap(group => [
								renderGroupHeader(group, MobileCategoryGroupHeader),
								...(collapsedGroups.isCollapsed(group.key) ? [] : group.licenses.map(renderLicenseCard)),
							])
						: licenses.map(renderLicenseCard)
				}
			/>

			{assignLicense && (
				<AssignLicenseDialog open onClose={() => setAssignTargetId(null)} license={assignLicense} />
			)}

			<ConfirmDialog
				open={Boolean(detachTarget)}
				title='Открепить от лицензии'
				message={`Открепить «${detachTarget?.holder.label ?? ''}» от лицензии «${detachTarget?.licenseName ?? ''}»? Место освободится для других сотрудников и устройств.`}
				confirmLabel='Открепить'
				onConfirm={handleDetachConfirm}
				onCancel={() => setDetachTarget(null)}
			/>
		</>
	)
}
