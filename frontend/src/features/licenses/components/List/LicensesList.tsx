import { type FC, useCallback, useMemo, useState } from 'react'
import { useSearchParams } from 'react-router'
import { Box } from '@mui/material'

import { Pagination } from '@/components/Pagination/Pagination'
import { useCheckPermissions } from '@/features/access/hooks/checkPerms'
import { PermRules } from '@/features/access/constants/permissions'
import { useDebounce } from '@/hooks/useDebounce'
import { useRowExpansion } from '@/hooks/useRowExpansion'
import { ConfirmDialog } from '@/components/Dialogs/ConfirmDialog'
import type { ILicense, ILicenseHolderRef, ILicenseFilter, LicenseFocus } from '../../types/license'
import {
	useGetLicensesQuery,
	useGetLicenseStatsQuery,
	useReturnLicenseAssignmentMutation,
} from '../../licensesApiSlice'
import { buildLicenseFilter, parseLicenseFocus } from '../../utils/licenseFilter'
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

// Фасет, площадка и поиск персистятся в URL (?focus=soon&site=…&q=…): ссылка
// коллеге показывает тот же срез, обновление страницы вид не сбрасывает.

// Контейнер списка лицензий — как EquipmentList: состояние фильтров и
// страницы, запросы, сборка строк/карточек; шапка, чипы сводки, тулбар,
// таблица и модалки — презентационные компоненты рядом. Фильтры — источник
// правды URL (?focus=&site=&q=), их же читает экспорт в шапке страницы.
export const LicensesList: FC<Props> = ({ onOpen, onCreate, onEdit }) => {
	const canWrite = useCheckPermissions({ anyOf: [PermRules.Licenses.Write] })
	const [searchParams, setSearchParams] = useSearchParams()
	const focus = parseLicenseFocus(searchParams.get('focus'))
	const siteId = searchParams.get('site')
	const searchText = searchParams.get('q') ?? ''
	const debouncedSearch = useDebounce(searchText, 300)
	const [page, setPage] = useState(0)

	// Фасет/площадка меняются снаружи (чипы, ссылка) — страницу сбрасываем
	// паттерном «adjust state during render» (без эффекта и лишнего запроса).
	const [prevFilters, setPrevFilters] = useState({ focus, siteId })
	if (prevFilters.focus !== focus || prevFilters.siteId !== siteId) {
		setPrevFilters({ focus, siteId })
		setPage(0)
	}

	const filter: ILicenseFilter = useMemo(
		() => buildLicenseFilter({ search: debouncedSearch, siteId, focus, limit: PAGE_SIZE, offset: page * PAGE_SIZE }),
		[debouncedSearch, focus, siteId, page],
	)

	const { data, isLoading } = useGetLicensesQuery(filter)
	// Фасетные счётчики: множество без самого фасета (только поиск+площадка) —
	// чип показывает результат клика по нему при текущем виде.
	const facetedFilter: ILicenseFilter = useMemo(
		() => ({ search: debouncedSearch.trim() || undefined, siteId: siteId ?? undefined }),
		[debouncedSearch, siteId],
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

	const handleSearchChange = useCallback(
		(value: string) => {
			setSearchParams(
				prev => {
					const params = new URLSearchParams(prev)
					if (value) params.set('q', value)
					else params.delete('q')
					return params
				},
				{ replace: true },
			)
			setPage(0)
		},
		[setSearchParams],
	)
	const handleFocusChange = useCallback(
		(next: LicenseFocus) => {
			setSearchParams(
				prev => {
					const params = new URLSearchParams(prev)
					if (next === 'all') params.delete('focus')
					else params.set('focus', next)
					return params
				},
				{ replace: true },
			)
			setPage(0)
		},
		[setSearchParams],
	)
	const handleSiteChange = useCallback(
		(value: string | null) => {
			setSearchParams(
				prev => {
					const params = new URLSearchParams(prev)
					if (value) params.set('site', value)
					else params.delete('site')
					return params
				},
				{ replace: true },
			)
			setPage(0)
		},
		[setSearchParams],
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

	const filtersActive = searchText.trim() !== '' || siteId !== null || focus !== 'all'
	const handleResetFilters = useCallback(() => {
		setSearchParams(
			prev => {
				const params = new URLSearchParams(prev)
				params.delete('focus')
				params.delete('site')
				params.delete('q')
				return params
			},
			{ replace: true },
		)
		setPage(0)
	}, [setSearchParams])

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
				siteId={siteId}
				onSiteChange={handleSiteChange}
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
