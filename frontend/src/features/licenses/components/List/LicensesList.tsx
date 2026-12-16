import { type FC, useCallback, useMemo, useState } from 'react'

import { Pagination } from '@/components/Pagination/Pagination'
import { useCheckPermissions } from '@/features/access/hooks/checkPerms'
import { PermRules } from '@/features/access/constants/permissions'
import { useDebounce } from '@/hooks/useDebounce'
import { useRowExpansion } from '@/hooks/useRowExpansion'
import { ConfirmDialog } from '@/components/Dialogs/ConfirmDialog'
import type { ILicense, ILicenseHolderRef, ILicenseFilter, LicenseStatus } from '../../types/license'
import {
	useGetLicensesQuery,
	useGetLicenseStatsQuery,
	useLazyGetLicensesExportQuery,
	useReturnLicenseAssignmentMutation,
} from '../../licensesApiSlice'
import { LicenseCard } from '../LicenseCard'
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
	// Фильтры статуса/свободных мест живут на странице: их же переключают
	// кликабельные счётчики шапки (Header).
	statusFilter: LicenseStatus | ''
	onStatusFilterChange: (value: LicenseStatus | '') => void
	freeSeatsFilter: boolean
	onFreeSeatsFilterChange: (value: boolean) => void
}

// Контейнер списка лицензий — как EquipmentList: состояние фильтров и
// страницы, запросы, сборка строк/карточек; шапка, тулбар, таблица и
// модалки — презентационные компоненты рядом.
export const LicensesList: FC<Props> = ({
	onOpen,
	onCreate,
	onEdit,
	statusFilter: status,
	onStatusFilterChange,
	freeSeatsFilter,
	onFreeSeatsFilterChange,
}) => {
	const canWrite = useCheckPermissions({ anyOf: [PermRules.Licenses.Write] })
	const [searchText, setSearchText] = useState('')
	const debouncedSearch = useDebounce(searchText, 300)
	const [siteId, setSiteId] = useState<string | null>(null)
	const [page, setPage] = useState(0)

	// Счётчики шапки меняют фильтры снаружи — страницу сбрасываем паттерном
	// «adjust state during render» (без эффекта и лишнего запроса со старой страницы).
	const [prevFilters, setPrevFilters] = useState({ status, freeSeatsFilter })
	if (prevFilters.status !== status || prevFilters.freeSeatsFilter !== freeSeatsFilter) {
		setPrevFilters({ status, freeSeatsFilter })
		setPage(0)
	}

	const filter: ILicenseFilter = useMemo(
		() => ({
			search: debouncedSearch.trim() || undefined,
			status: status || undefined,
			siteId: siteId ?? undefined,
			freeSeats: freeSeatsFilter || undefined,
			sort: 'expiresAt_asc',
			limit: PAGE_SIZE,
			offset: page * PAGE_SIZE,
		}),
		[debouncedSearch, status, siteId, freeSeatsFilter, page],
	)

	const { data, isLoading } = useGetLicensesQuery(filter)
	// Итог по реалму без фильтров — для пустого состояния реестра (тот же
	// запрос, что в шапке страницы: RTK Query отдаст из кэша).
	const { data: statsData } = useGetLicenseStatsQuery()
	const registryEmpty = statsData?.data !== undefined && statsData.data.total === 0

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

	const handleSearchChange = useCallback((value: string) => {
		setSearchText(value)
		setPage(0)
	}, [])
	const handleStatusChange = useCallback(
		(value: LicenseStatus | '') => {
			onStatusFilterChange(value)
			setPage(0)
		},
		[onStatusFilterChange],
	)
	const handleSiteChange = useCallback((value: string | null) => {
		setSiteId(value)
		setPage(0)
	}, [])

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

	const filtersActive = searchText.trim() !== '' || status !== '' || siteId !== null || freeSeatsFilter
	const handleResetFilters = useCallback(() => {
		setSearchText('')
		onStatusFilterChange('')
		setSiteId(null)
		onFreeSeatsFilterChange(false)
		setPage(0)
	}, [onStatusFilterChange, onFreeSeatsFilterChange])

	// Экспорт — вся выборка по текущим фильтрам (без пагинации).
	const [exportList] = useLazyGetLicensesExportQuery()
	const handleExport = useCallback(async () => {
		await exportList({
			filter: { ...filter, limit: undefined, offset: undefined },
			filename: `licenses-${new Date().toISOString().slice(0, 10)}.xlsx`,
		}).unwrap()
	}, [exportList, filter])

	return (
		<>
			<Toolbar
				search={searchText}
				onSearchChange={handleSearchChange}
				status={status}
				onStatusChange={handleStatusChange}
				siteId={siteId}
				onSiteChange={handleSiteChange}
				onExport={handleExport}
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
				title='Открепить держателя'
				message={`Открепить «${detachTarget?.holder.label ?? ''}» от лицензии «${detachTarget?.licenseName ?? ''}»? Место освободится для других держателей.`}
				confirmLabel='Открепить'
				onConfirm={handleDetachConfirm}
				onCancel={() => setDetachTarget(null)}
			/>
		</>
	)
}
