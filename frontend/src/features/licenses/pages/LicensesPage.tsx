import { type FC, useEffect, useMemo, useState } from 'react'
import { useMatch, useNavigate } from 'react-router'
import {
	Autocomplete,
	Box,
	Button,
	Paper,
	Table,
	TableBody,
	TableCell,
	TableContainer,
	TableHead,
	TableRow,
	TextField,
	Tooltip,
	Typography,
	useMediaQuery,
	useTheme,
} from '@mui/material'
import { ChevronRightIcon, FileKeyIcon, InboxIcon, PlusIcon, SearchIcon } from 'lucide-mui'

import { Loader } from '@/components/Fallback/Loader'
import { Pagination } from '@/components/Pagination/Pagination'
import { useCheckPermissions } from '@/features/access/hooks/checkPerms'
import { PermRules } from '@/features/access/constants/permissions'
import { SearchPaletteButton } from '@/features/search/SearchPaletteButton'
import { useGetAllSitesQuery } from '@/features/sites/sitesApiSlice'
import { AppRoutes } from '@/pages/router/routes'
import { pluralize } from '@/utils/plural'
import { getDate } from '@/utils/date'
import type { ILicenseFilter, LicenseStatus } from '../types/license'
import { useGetLicensesQuery, useGetLicenseStatsQuery } from '../licensesApiSlice'
import { licenseStatusOf } from '../utils/licenseStatus'
import { LICENSE_ACCENT } from '../components/detailConsts'
import { LicenseCard } from '../components/LicenseCard'
import { LicenseDetailModal } from '../components/LicenseDetailModal'
import { LicenseDialog } from '../components/LicenseDialog'
import { LicenseStatusBadge, SeatsProgress } from '../components/LicenseStatusBadge'

const PAGE_SIZE = 20
const TABLE_COLUMNS = 5

const STATUS_OPTIONS: { value: LicenseStatus | ''; label: string }[] = [
	{ value: '', label: 'Все статусы' },
	{ value: 'expiring', label: 'Истекают скоро' },
	{ value: 'expired', label: 'Истекли' },
	{ value: 'active', label: 'Активные' },
	{ value: 'perpetual', label: 'Бессрочные' },
]

const EmptyState = () => (
	<Box sx={{ display: 'flex', flexDirection: 'column', alignItems: 'center', gap: 0.5 }}>
		<InboxIcon sx={{ fontSize: 36, color: '#d1d5db', mb: 0.5 }} />
		<Typography sx={{ fontSize: '0.875rem', fontWeight: 500, color: '#6b7280' }}>Ничего не найдено</Typography>
		<Typography sx={{ fontSize: '0.75rem', color: '#9ca3af' }}>
			Попробуйте изменить фильтры или сбросить поиск
		</Typography>
	</Box>
)

const headerCellSx = { color: 'text.secondary', fontSize: '0.875rem' } as const

export const LicensesPage: FC = () => {
	const navigate = useNavigate()
	const theme = useTheme()
	const palette = theme.palette
	const isMobile = useMediaQuery(theme.breakpoints.down('md'))
	const canWrite = useCheckPermissions({ anyOf: [PermRules.Licenses.Write] })
	const canDelete = useCheckPermissions({ anyOf: [PermRules.Licenses.Delete] })

	// Карточка открывается локально; роут /licenses/:id — только deep-link.
	const match = useMatch({ path: AppRoutes.LicenseDetail, end: true })
	const deepLinkId = match?.params.id ?? null
	const [pickedId, setPickedId] = useState<string | null>(null)
	const openId = pickedId ?? deepLinkId
	const closeDetail = () => {
		setPickedId(null)
		if (deepLinkId) navigate(AppRoutes.Licenses, { replace: true })
	}

	const [searchText, setSearchText] = useState('')
	const [debouncedSearch, setDebouncedSearch] = useState('')
	useEffect(() => {
		const timer = setTimeout(() => setDebouncedSearch(searchText.trim()), 300)
		return () => clearTimeout(timer)
	}, [searchText])

	const [status, setStatus] = useState<LicenseStatus | ''>('')
	const [siteId, setSiteId] = useState<string | null>(null)
	const [page, setPage] = useState(0)

	const filter: ILicenseFilter = useMemo(
		() => ({
			search: debouncedSearch || undefined,
			status: status || undefined,
			siteId: siteId ?? undefined,
			sort: 'expiresAt_asc',
			limit: PAGE_SIZE,
			offset: page * PAGE_SIZE,
		}),
		[debouncedSearch, status, siteId, page],
	)

	const { data, isLoading } = useGetLicensesQuery(filter)
	const { data: statsData } = useGetLicenseStatsQuery()
	const { data: sitesData } = useGetAllSitesQuery()
	const sites = sitesData?.data ?? []
	const licenses = data?.data ?? []
	const total = data?.total ?? 0
	const stats = statsData?.data

	const [dialogOpen, setDialogOpen] = useState(false)
	const [dialogSeq, setDialogSeq] = useState(0)
	const openCreate = () => {
		setDialogSeq(s => s + 1)
		setDialogOpen(true)
	}

	const totalPages = Math.ceil(total / PAGE_SIZE) || 1
	const displayPage = Math.min(page, totalPages - 1)

	// Нижняя строка — как в архиве заявок (TaskListView): «Показано X из N»
	// слева, общая пагинация по центру, спейсер справа; на узком экране —
	// столбиком по центру.
	const paginationLine = (
		<Box
			sx={{
				display: 'flex',
				flexDirection: { xs: 'column', sm: 'row' },
				alignItems: 'center',
				px: 1,
				py: 1.5,
				gap: { xs: 1, sm: 0 },
			}}
		>
			<Typography
				sx={{
					flex: 1,
					fontSize: '0.875rem',
					color: '#6b7280',
					textAlign: { xs: 'center', sm: 'left' },
				}}
			>
				Показано {licenses.length} из {total} {pluralize(total, ['лицензии', 'лицензии', 'лицензий'])}
			</Typography>
			{totalPages > 1 && (
				<Pagination page={displayPage + 1} totalPages={totalPages} onClick={p => setPage(p - 1)} />
			)}
			<Box sx={{ flex: 1, display: { xs: 'none', sm: 'block' } }} />
		</Box>
	)

	return (
		<Box sx={{ p: { xs: 2, sm: 3 } }}>
			{/* Шапка — как у оборудования: заголовок со счётчиками и кнопка создания справа. */}
			<Box
				sx={{
					display: 'flex',
					flexDirection: { xs: 'column', sm: 'row' },
					flexWrap: 'wrap',
					justifyContent: 'space-between',
					alignItems: { xs: 'flex-start', sm: 'center' },
					columnGap: { sm: 2 },
					rowGap: { xs: 2, sm: 1 },
					mb: 2,
				}}
			>
				<Box sx={{ minWidth: 0, flexShrink: 0 }}>
					<Typography variant='h5' sx={{ fontWeight: 700, color: '#1f2937' }}>
						Лицензии
					</Typography>
					{stats && (
						<Typography variant='body2' sx={{ color: '#6b7280' }}>
							{stats.total} {pluralize(stats.total, ['лицензия', 'лицензии', 'лицензий'])} ·{' '}
							{stats.expiringSoon} истекает скоро · {stats.expired} истекло · {stats.freeSeats} свободных мест
						</Typography>
					)}
				</Box>

				{canWrite && (
					<Button
						variant='outlined'
						onClick={openCreate}
						sx={{
							textTransform: 'none',
							background: '#fff',
							borderRadius: '8px',
							width: { xs: '100%', sm: 'auto' },
							ml: { sm: 'auto' },
						}}
					>
						<PlusIcon sx={{ color: palette.primary.main, fontSize: 16, mr: 1 }} />
						Создать
					</Button>
				)}
			</Box>

			{/* Тулбар-плашка, как у оборудования: поиск + фильтры в одной карточке. */}
			<Box
				sx={{
					bgcolor: 'background.paper',
					p: { xs: 2, sm: 2.5 },
					borderRadius: '12px',
					border: '1px solid',
					borderColor: 'divider',
					mb: 2,
					display: 'flex',
					flexDirection: { xs: 'column', sm: 'row' },
					gap: 1.5,
					flexWrap: 'wrap',
				}}
			>
				<TextField
					size='small'
					placeholder='Поиск: название, вендор или поставщик…'
					value={searchText}
					onChange={e => { setSearchText(e.target.value); setPage(0) }}
					slotProps={{
						input: {
							startAdornment: <SearchIcon sx={{ fontSize: 16, color: 'text.secondary', mr: 1 }} />,
							endAdornment: <SearchPaletteButton />,
						},
					}}
					sx={{ flex: 1, minWidth: { xs: 0, sm: 250 } }}
				/>
				<Autocomplete
					options={STATUS_OPTIONS}
					getOptionLabel={o => o.label}
					isOptionEqualToValue={(o, v) => o.value === v.value}
					value={STATUS_OPTIONS.find(o => o.value === status) ?? STATUS_OPTIONS[0]}
					onChange={(_e, value) => { setStatus(value?.value ?? ''); setPage(0) }}
					sx={{ minWidth: { xs: 0, sm: 200 }, flexShrink: 0 }}
					renderInput={params => <TextField {...params} size='small' label='Статус' />}
				/>
				<Autocomplete
					options={sites}
					getOptionLabel={s => s.name}
					isOptionEqualToValue={(o, v) => o.id === v.id}
					value={sites.find(s => s.id === siteId) ?? null}
					onChange={(_e, value) => { setSiteId(value?.id ?? null); setPage(0) }}
					sx={{ minWidth: { xs: 0, sm: 220 }, flexShrink: 0 }}
					renderInput={params => <TextField {...params} size='small' label='Площадка' placeholder='Все площадки' />}
				/>
			</Box>

			{isMobile ? (
				<>
					{isLoading && licenses.length === 0 ? (
						<Box sx={{ py: 8, display: 'flex', justifyContent: 'center', bgcolor: '#fff', borderRadius: 3, border: '1px solid #f3f4f6' }}>
							<Loader />
						</Box>
					) : licenses.length === 0 ? (
						<Box sx={{ py: 8, bgcolor: '#fff', borderRadius: 3, border: '1px solid #f3f4f6' }}>
							<EmptyState />
						</Box>
					) : (
						<Box sx={{ display: 'flex', flexDirection: 'column', gap: 1 }}>
							{licenses.map(license => (
								<LicenseCard key={license.id} license={license} onOpen={setPickedId} />
							))}
						</Box>
					)}
				</>
			) : (
				<>
					<TableContainer
						component={Paper}
						elevation={0}
						sx={{ borderRadius: 3, border: '1px solid #f3f4f6', overflow: 'hidden', overflowX: 'auto' }}
					>
						<Table sx={{ tableLayout: 'fixed', minWidth: 900 }}>
							<TableHead>
								<TableRow sx={{ borderBottom: '1px solid #f3f4f6' }}>
									<TableCell sx={headerCellSx}>Название</TableCell>
									<TableCell sx={{ ...headerCellSx, width: 190 }}>Места</TableCell>
									<TableCell sx={{ ...headerCellSx, width: 170 }}>Действует до</TableCell>
									<TableCell sx={{ ...headerCellSx, width: 190 }}>Площадка</TableCell>
									<TableCell sx={{ ...headerCellSx, width: 190 }}>Статус</TableCell>
									<TableCell sx={{ width: 44 }} />
								</TableRow>
							</TableHead>
							<TableBody>
								{isLoading && licenses.length === 0 ? (
									<TableRow>
										<TableCell colSpan={TABLE_COLUMNS} align='center' sx={{ py: 8 }}>
											<Loader />
										</TableCell>
									</TableRow>
								) : licenses.length === 0 ? (
									<TableRow>
										<TableCell colSpan={TABLE_COLUMNS} align='center' sx={{ py: 8 }}>
											<EmptyState />
										</TableCell>
									</TableRow>
								) : (
									licenses.map(license => {
										const expired = licenseStatusOf(license) === 'expired'
										const subtitle = [
											license.vendor,
											license.version,
											license.edition,
											license.supplier && `поставщик: ${license.supplier}`,
										]
											.filter(Boolean)
											.join(' · ')
										return (
											<TableRow
												key={license.id}
												hover
												onClick={() => setPickedId(license.id)}
												sx={{
													cursor: 'pointer',
													bgcolor: expired ? '#ef444408' : undefined,
													borderBottom: '1px solid #f3f4f6',
													'&:hover': { bgcolor: expired ? '#fef2f2' : '#f5f5f5' },
													'&:last-child td': { border: 0 },
												}}
											>
												<TableCell>
													<Box sx={{ display: 'flex', alignItems: 'center', gap: 1, minWidth: 0 }}>
														<Box
															sx={{
																width: 34,
																height: 34,
																borderRadius: '10px',
																bgcolor: `${LICENSE_ACCENT}1a`,
																color: LICENSE_ACCENT,
																display: 'flex',
																alignItems: 'center',
																justifyContent: 'center',
																flexShrink: 0,
															}}
														>
															<FileKeyIcon sx={{ fontSize: 18 }} />
														</Box>
														<Box sx={{ minWidth: 0, flexGrow: 1 }}>
															<Tooltip title={license.name} placement='top'>
																<Typography
																	sx={{
																		fontWeight: 600,
																		color: '#111827',
																		fontSize: '0.875rem',
																		overflow: 'hidden',
																		textOverflow: 'ellipsis',
																		whiteSpace: 'nowrap',
																	}}
																>
																	{license.name}
																</Typography>
															</Tooltip>
															{subtitle && (
																<Typography
																	sx={{
																		fontSize: '0.75rem',
																		color: '#6b7280',
																		overflow: 'hidden',
																		textOverflow: 'ellipsis',
																		whiteSpace: 'nowrap',
																	}}
																>
																	{subtitle}
																</Typography>
																	)}
														</Box>
													</Box>
												</TableCell>
												<TableCell>
													<SeatsProgress license={license} />
												</TableCell>
												<TableCell>
													<Typography sx={{ fontSize: '0.875rem', color: expired ? '#b91c1c' : '#374151', fontWeight: expired ? 600 : 400 }} noWrap>
														{license.expiresAt ? getDate(license.expiresAt) : 'бессрочная'}
													</Typography>
												</TableCell>
												<TableCell>
													<Typography sx={{ fontSize: '0.875rem', color: '#6b7280' }} noWrap>
														{license.siteName || '—'}
													</Typography>
												</TableCell>
												<TableCell>
													<LicenseStatusBadge license={license} />
												</TableCell>
												<TableCell align='right'>
													<ChevronRightIcon sx={{ fontSize: 18, color: '#cbd5e1' }} />
												</TableCell>
											</TableRow>
										)
									})
								)}
							</TableBody>
						</Table>
					</TableContainer>
				</>
			)}

			{paginationLine}

			<LicenseDialog
				key={dialogSeq}
				open={dialogOpen}
				onClose={() => setDialogOpen(false)}
				license={null}
				canDelete={canDelete}
			/>

			<LicenseDetailModal
				key={openId ?? 'closed'}
				open={Boolean(openId)}
				licenseId={openId}
				onClose={closeDetail}
			/>
		</Box>
	)
}
