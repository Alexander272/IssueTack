import { type FC, useCallback, useMemo, useState } from 'react'
import { useSearchParams } from 'react-router'
import { Box } from '@mui/material'

import { Pagination } from '@/components/Pagination/Pagination'
import { useCheckPermissions } from '@/features/access/hooks/checkPerms'
import { PermRules } from '@/features/access/constants/permissions'
import { useDebounce } from '@/hooks/useDebounce'
import { useRowExpansion } from '@/hooks/useRowExpansion'
import { ConfirmDialog } from '@/components/Dialogs/ConfirmDialog'
import type {
	ILicense,
	ILicenseHolderRef,
	ILicenseFilter,
	LicenseFilterValues,
	LicenseFocus,
} from '../../types/license'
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

const PAGE_SIZE = 20

type Props = {
	onOpen: (id: string) => void
	// Создание лицензии — для кнопки пустого реестра; диалог живёт на странице.
	onCreate?: () => void
	// «Продлить» в раскрытой строке — редактирование карточки на странице.
	onEdit?: (license: ILicense) => void
}

// Фасет, поиск и измерения поповера персистятся в URL (?focus=soon&q=…&sites=…&categories=…):
// ссылка коллеге показывает тот же срез, обновление страницы вид не сбрасывает.

// Контейнер списка лицензий — как EquipmentList: состояние фильтров и
// страницы, запросы, сборка строк/карточек; шапка, чипы сводки, тулбар,
// таблица и модалки — презентационные компоненты рядом. Фильтры — источник
// правды URL (?focus=&site=&q=), их же читает экспорт в шапке страницы.
export const LicensesList: FC<Props> = ({ onOpen, onCreate, onEdit }) => {
	const canWrite = useCheckPermissions({ anyOf: [PermRules.Licenses.Write] })
	const [searchParams, setSearchParams] = useSearchParams()
	const queryString = searchParams.toString()
	const { focus, search: searchText, values: filterValues } = useMemo(
		() => parseLicenseFilterParams(new URLSearchParams(queryString)),
		[queryString],
	)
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
				limit: PAGE_SIZE,
				offset: page * PAGE_SIZE,
			}),
		[debouncedSearch, focus, filterValues, page],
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

	const licenses = data?.data ?? []
	// Раскрытие держателей строк (как описания в заявках): дефолт+исключения
	// в localStorage, «развернуть все» — один boolean.
	const holdersExpansion = useRowExpansion(
		licenses.map(license => ({ id: license.id, hasContent: license.holders.length > 0 })),
		'@issueTrack/licenseHoldersExpanded',
	)
	const total = data?.total ?? 0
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
				licenseFilterValuesToParams({ siteIds: [], holderIds: [], categoryIds: [], expiresFrom: '', expiresTo: '' }),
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
		filterValues.expiresFrom !== '' ||
		filterValues.expiresTo !== ''
	const filtersActive = searchText.trim() !== '' || focus !== 'all' || sectionsActive
	const handleResetFilters = useCallback(() => {
		updateParams({
			q: null,
			focus: null,
			...licenseFilterValuesToParams({
				siteIds: [],
				holderIds: [],
				categoryIds: [],
				expiresFrom: '',
				expiresTo: '',
			}),
		})
	}, [updateParams])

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
				filters={filterValues}
				onFiltersChange={handleFiltersChange}
				onResetSectionFilters={handleResetSectionFilters}
				onResetFilters={handleResetFilters}
				showReset={filtersActive}
			/>

			<LicensesTable
				isLoading={isLoading}
				shown={licenses.length}
				total={total}
				empty={licenses.length === 0}
				registryEmpty={registryEmpty}
				canAdd={canWrite}
				onAdd={onCreate}
				pagination={
					totalPages > 1 ? (
						<Pagination page={displayPage + 1} totalPages={totalPages} onClick={p => setPage(p - 1)} />
					) : undefined
				}
				holdersExpansion={holdersExpansion}
				desktopRows={licenses.map(license => (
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
				))}
				mobileCards={licenses.map(license => (
					<LicenseCard key={license.id} license={license} onOpen={onOpen} />
				))}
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
