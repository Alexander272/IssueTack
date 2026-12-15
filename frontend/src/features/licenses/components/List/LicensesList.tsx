import { type FC, useCallback, useMemo, useState } from 'react'

import { Pagination } from '@/components/Pagination/Pagination'
import { useCheckPermissions } from '@/features/access/hooks/checkPerms'
import { PermRules } from '@/features/access/constants/permissions'
import { useDebounce } from '@/hooks/useDebounce'
import type { ILicenseFilter, LicenseStatus } from '../../types/license'
import { useGetLicensesQuery, useGetLicenseStatsQuery, useLazyGetLicensesExportQuery } from '../../licensesApiSlice'
import { LicenseCard } from '../LicenseCard'
import { Toolbar } from '../Toolbar'
import { LicensesTable, LicenseRow } from '../Table'

const PAGE_SIZE = 20

type Props = {
	onOpen: (id: string) => void
	// Создание лицензии — для кнопки пустого реестра; диалог живёт на странице.
	onCreate?: () => void
}

// Контейнер списка лицензий — как EquipmentList: состояние фильтров и
// страницы, запросы, сборка строк/карточек; шапка, тулбар, таблица и
// модалки — презентационные компоненты рядом.
export const LicensesList: FC<Props> = ({ onOpen, onCreate }) => {
	const canWrite = useCheckPermissions({ anyOf: [PermRules.Licenses.Write] })
	const [searchText, setSearchText] = useState('')
	const debouncedSearch = useDebounce(searchText, 300)
	const [status, setStatus] = useState<LicenseStatus | ''>('')
	const [siteId, setSiteId] = useState<string | null>(null)
	const [page, setPage] = useState(0)

	const filter: ILicenseFilter = useMemo(
		() => ({
			search: debouncedSearch.trim() || undefined,
			status: status || undefined,
			siteId: siteId ?? undefined,
			sort: 'expiresAt_asc',
			limit: PAGE_SIZE,
			offset: page * PAGE_SIZE,
		}),
		[debouncedSearch, status, siteId, page],
	)

	const { data, isLoading } = useGetLicensesQuery(filter)
	// Итог по реалму без фильтров — для пустого состояния реестра (тот же
	// запрос, что в шапке страницы: RTK Query отдаст из кэша).
	const { data: statsData } = useGetLicenseStatsQuery()
	const registryEmpty = statsData?.data !== undefined && statsData.data.total === 0

	const licenses = data?.data ?? []
	const total = data?.total ?? 0
	const totalPages = Math.ceil(total / PAGE_SIZE) || 1
	const displayPage = Math.min(page, totalPages - 1)

	const handleSearchChange = useCallback((value: string) => {
		setSearchText(value)
		setPage(0)
	}, [])
	const handleStatusChange = useCallback((value: LicenseStatus | '') => {
		setStatus(value)
		setPage(0)
	}, [])
	const handleSiteChange = useCallback((value: string | null) => {
		setSiteId(value)
		setPage(0)
	}, [])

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
				desktopRows={licenses.map(license => (
					<LicenseRow key={license.id} license={license} onOpen={onOpen} />
				))}
				mobileCards={licenses.map(license => (
					<LicenseCard key={license.id} license={license} onOpen={onOpen} />
				))}
			/>
		</>
	)
}
