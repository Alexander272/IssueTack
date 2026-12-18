import { type FC, useState } from 'react'
import { generatePath, useNavigate } from 'react-router'
import { Box, CircularProgress, Dialog, DialogContent, DialogTitle, Grid, IconButton, Typography } from '@mui/material'
import {
	AlertTriangleIcon,
	CalendarClockIcon,
	CheckCircleIcon,
	KeyRoundIcon,
	PackageCheckIcon,
	PauseIcon,
	TimerIcon,
	UsersIcon,
	XIcon,
} from 'lucide-mui'

import { useGetLicensesStatisticsQuery, useGetLicensesListQuery } from '../statisticsApiSlice'
import { BreakdownChart } from './BreakdownChart'
import { ForecastChart } from './ForecastChart'
import { formatForecastMonth } from './forecastMonth'
import { StatKpiCard } from './StatKpiCard'
import { AppRoutes } from '@/pages/router/routes'
import { getShortDate } from '@/utils/date'
import type { ILicenseStatItem, ILicenseStatListParams, LicenseStatListDimension } from '../types/statistics'

// IDrill — выбранный разрез для drill-down списка.
interface IDrill {
	dim: LicenseStatListDimension
	id?: string
	name: string
}

const PAGE_SIZE = 20

const DIMENSION_LABELS: Record<LicenseStatListDimension, string> = {
	status: 'по статусу срока',
	category: 'по категории',
	site: 'по площадке',
	name: 'по названию лицензии',
	seat: 'по местам',
	expireMonth: 'по месяцу истечения',
}

const share = (part?: number, whole?: number) =>
	part != null && whole != null && whole > 0 ? `${Math.round((part / whole) * 100)}% от всех лицензий` : undefined

// LICENSE_STATUS_LABEL/COLOR — человекочитаемые подписи статусов срока
// (те же формулировки, что statusLabel на бэкенде).
const LICENSE_STATUS_LABEL: Record<string, string> = {
	expired: 'Истекла',
	expiring: 'Истекает',
	active: 'Активна',
	perpetual: 'Бессрочная',
	pending: 'Не активирована',
}

const LICENSE_STATUS_COLOR: Record<string, string> = {
	expired: '#d32f2f',
	expiring: '#ef6c00',
	active: '#2e7d32',
	perpetual: '#1565c0',
	pending: '#616161',
}

// licenseDetails — вторая строка лицензии: производитель, редакция, категория,
// площадка.
const licenseDetails = (item: ILicenseStatItem): string => {
	const parts: string[] = []
	if (item.vendor) parts.push(item.vendor)
	if (item.edition) parts.push(item.edition)
	if (item.categoryName) parts.push(item.categoryName)
	if (item.siteName) parts.push(item.siteName)
	return parts.join(' · ')
}

interface IDrillModalProps {
	drill: IDrill
	onClose: () => void
}

// LicensesDrillModal — модальный список лицензий выбранного разреза, как
// StatisticsTicketsModal у заявок: «Показать ещё» растит limit, клик по
// строке закрывает модалку и уводит в карточку лицензии.
const LicensesDrillModal: FC<IDrillModalProps> = ({ drill, onClose }) => {
	const navigate = useNavigate()
	const [limit, setLimit] = useState(PAGE_SIZE)
	const params: ILicenseStatListParams = {
		dim: drill.dim,
		...(drill.id ? { id: drill.id } : {}),
		limit,
		offset: 0,
	}
	const { data, isLoading } = useGetLicensesListQuery(params)
	const items = data?.data ?? []
	const total = data?.total ?? 0

	const openItem = (item: ILicenseStatItem) => {
		onClose()
		navigate(generatePath(AppRoutes.LicenseDetail, { id: item.id }))
	}

	return (
		<Dialog
			open
			onClose={onClose}
			fullWidth
			maxWidth='md'
			slotProps={{ paper: { sx: { borderRadius: { xs: 0, sm: '16px' } } } }}
		>
			<DialogTitle sx={{ display: 'flex', alignItems: 'flex-start', gap: 1.5 }}>
				<Box sx={{ minWidth: 0, flexGrow: 1 }}>
					<Typography variant='h6' noWrap sx={{ fontWeight: 'bold', lineHeight: 1.2 }}>
						{drill.name}
					</Typography>
					<Box sx={{ display: 'flex', alignItems: 'center', gap: 0.75, mt: 0.25, color: '#6b7280' }}>
						<Typography variant='body2' sx={{ color: 'inherit' }}>
							{DIMENSION_LABELS[drill.dim]}
						</Typography>
						{total > 0 && (
							<>
								<Box sx={{ width: 4, height: 4, borderRadius: '50%', bgcolor: '#d1d5db' }} />
								<Typography variant='body2' sx={{ fontWeight: 600, color: 'primary.main' }}>
									{total}
								</Typography>
							</>
						)}
					</Box>
				</Box>
				<IconButton size='large' onClick={onClose} sx={{ color: 'text.secondary', mt: -0.5 }}>
					<XIcon sx={{ fontSize: 20 }} />
				</IconButton>
			</DialogTitle>

			<DialogContent dividers sx={{ p: 0 }}>
				{isLoading ? (
					<Box sx={{ display: 'flex', justifyContent: 'center', py: 6 }}>
						<CircularProgress size={28} />
					</Box>
				) : items.length === 0 ? (
					<Box sx={{ py: 6, textAlign: 'center', color: '#6b7280' }}>
						<Typography variant='body2'>Нет данных</Typography>
					</Box>
				) : (
					<>
						{items.map(item => (
							<Box
								key={item.id}
								onClick={() => openItem(item)}
								sx={{
									display: 'flex',
									justifyContent: 'space-between',
									alignItems: 'flex-start',
									gap: 2,
									px: { xs: 2, sm: 2.5 },
									py: 1.75,
									cursor: 'pointer',
									borderBottom: '1px solid #f3f4f6',
									'&:hover': { bgcolor: '#f8fafc' },
									'&:hover .row-title': { color: 'primary.main' },
									'&:last-child': { borderBottom: 0 },
								}}
							>
								<Box sx={{ minWidth: 0, flexGrow: 1 }}>
									<Typography
										variant='body2'
										className='row-title'
										sx={{ fontWeight: 600, color: '#111827' }}
									>
										{item.name}
									</Typography>
									{licenseDetails(item) && (
										<Typography variant='body2' color='text.secondary' sx={{ mt: 0.25 }}>
											{licenseDetails(item)}
										</Typography>
									)}
								</Box>
								<Box sx={{ flexShrink: 0, textAlign: 'right' }}>
									{item.isDefective ? (
										<Typography variant='body2' sx={{ color: '#dc2626', fontWeight: 600 }}>
											Брак{item.expiresAt ? ` · до ${getShortDate(item.expiresAt)}` : ''}
										</Typography>
									) : (
										item.status && (
											<Typography variant='body2' sx={{ color: LICENSE_STATUS_COLOR[item.status] ?? '#616161', fontWeight: 600 }}>
												{LICENSE_STATUS_LABEL[item.status] ?? item.status}
												{item.expiresAt ? ` · до ${getShortDate(item.expiresAt)}` : ''}
											</Typography>
										)
									)}
									{item.totalSeats > 0 ? (
										<Typography variant='body2' color='text.secondary'>
											мест занято: {item.usedSeats}/{item.totalSeats}
										</Typography>
									) : (
										<Typography variant='body2' color='text.secondary'>
											без лимита мест
										</Typography>
									)}
								</Box>
							</Box>
						))}
						{total > items.length && limit < 100 && (
							<Box sx={{ py: 2, textAlign: 'center' }}>
								<Typography
									variant='body2'
									sx={{ cursor: 'pointer', color: '#2196f3' }}
									onClick={() => setLimit(value => value + PAGE_SIZE)}
								>
									Показать ещё ({total - items.length} осталось)
								</Typography>
							</Box>
						)}
					</>
				)}
			</DialogContent>
		</Dialog>
	)
}

// LicensesStatsView — агрегаты статистики лицензий: счётчики статусов и
// мест, прогноз, разрезы (статус, категория, площадка, название) и drill-down.
export const LicensesStatsView: FC = () => {
	const { data, isLoading, isFetching } = useGetLicensesStatisticsQuery({})
	const stats = data?.data
	const [drill, setDrill] = useState<IDrill | null>(null)

	const openDrill = (dim: LicenseStatListDimension, id?: string, name?: string) =>
		setDrill({ dim, id, name: name ?? id ?? '' })
	const openStatus = (id: string) => openDrill('status', id, stats?.byStatus.find(b => b.id === id)?.name ?? id)
	const openCategory = (id: string) => openDrill('category', id, stats?.byCategory.find(b => b.id === id)?.name ?? id)
	const openSite = (id: string) => openDrill('site', id, stats?.bySite.find(b => b.id === id)?.name ?? id)
	const openName = (id: string) => openDrill('name', id, id)
	const openExpireMonth = (month: string) => openDrill('expireMonth', month, formatForecastMonth(month))

	const loading = isLoading || isFetching
	const gridSize = { xs: 12, sm: 6, md: 3 }

	return (
		<Box>
			{/* Карточки: всего, истёкшие, истекающие в 30/90 дней, бессрочные,
			    неактивированные, занятые и свободные места. */}
			<Grid container spacing={2} sx={{ mb: 2 }}>
				<Grid size={gridSize}>
					<StatKpiCard
						label='Всего лицензий'
						value={stats?.total}
						color='#2196f3'
						icon={KeyRoundIcon}
						isLoading={loading}
					/>
				</Grid>
				<Grid size={gridSize}>
					<StatKpiCard
						label='Истекли'
						value={stats?.expired}
						color='#f44336'
						icon={AlertTriangleIcon}
						subtitle={share(stats?.expired, stats?.total)}
						isLoading={loading}
						onClick={() => openDrill('status', 'expired', 'Истекли')}
					/>
				</Grid>
				<Grid size={gridSize}>
					<StatKpiCard
						label='Истекают в 30 дней'
						value={stats?.expiring30}
						color='#ff9800'
						icon={TimerIcon}
						subtitle={share(stats?.expiring30, stats?.total)}
						isLoading={loading}
						onClick={() => openDrill('status', 'expiring', 'Истекают в 30 дней')}
					/>
				</Grid>
				<Grid size={gridSize}>
					<StatKpiCard
						label='Истекают в 90 дней'
						value={stats?.expiring90}
						color='#ef6c00'
						icon={CalendarClockIcon}
						subtitle={share(stats?.expiring90, stats?.total)}
						isLoading={loading}
						onClick={() => openDrill('status', 'expiring90', 'Истекают в 90 дней')}
					/>
				</Grid>
				<Grid size={gridSize}>
					<StatKpiCard
						label='Бессрочные'
						value={stats?.perpetual}
						color='#4caf50'
						icon={CheckCircleIcon}
						subtitle={share(stats?.perpetual, stats?.total)}
						isLoading={loading}
						onClick={() => openDrill('status', 'perpetual', 'Бессрочные')}
					/>
				</Grid>
				<Grid size={gridSize}>
					<StatKpiCard
						label='Не активированы'
						value={stats?.pending}
						color='#9e9e9e'
						icon={PauseIcon}
						subtitle={share(stats?.pending, stats?.total)}
						isLoading={loading}
						onClick={() => openDrill('status', 'pending', 'Не активированы')}
					/>
				</Grid>
				{/* Бракованные — только когда есть что показать. */}
				{(stats?.defective ?? 0) > 0 && (
					<Grid size={gridSize}>
						<StatKpiCard
							label='Бракованные'
							value={stats?.defective}
							color='#dc2626'
							icon={AlertTriangleIcon}
							subtitle='не активируются, в местах и прогнозе не учитываются'
							isLoading={loading}
							onClick={() => openDrill('status', 'defective', 'Бракованные')}
						/>
					</Grid>
				)}
				<Grid size={gridSize}>
					<StatKpiCard
						label='Занятые места'
						value={stats?.usedSeats}
						color='#2196f3'
						icon={UsersIcon}
						isLoading={loading}
						onClick={() => openDrill('seat', 'occupied', 'Занятые места')}
					/>
				</Grid>
				<Grid size={gridSize}>
					<StatKpiCard
						label='Свободные места'
						value={stats?.freeSeats}
						color='#4caf50'
						icon={PackageCheckIcon}
						subtitle={(stats?.pending ?? 0) > 0 ? 'включая места не активированных лицензий' : undefined}
						isLoading={loading}
						onClick={() => openDrill('seat', 'free', 'Свободные места')}
					/>
				</Grid>
			</Grid>

			<Grid container spacing={2}>
				<Grid size={{ xs: 12, md: 6 }}>
					<BreakdownChart
						title='По статусам'
						buckets={stats?.byStatus ?? []}
						isLoading={loading}
						onBarClick={openStatus}
					/>
				</Grid>
				<Grid size={{ xs: 12, md: 6 }}>
					<BreakdownChart
						title='По категориям'
						buckets={stats?.byCategory ?? []}
						color='#27b05c'
						isLoading={loading}
						onBarClick={openCategory}
					/>
				</Grid>
				<Grid size={{ xs: 12, md: 6 }}>
					<BreakdownChart
						title='По площадкам'
						buckets={stats?.bySite ?? []}
						color='#ff9800'
						isLoading={loading}
						onBarClick={openSite}
					/>
				</Grid>
				<Grid size={{ xs: 12, md: 6 }}>
					<BreakdownChart
						title='По названию'
						buckets={stats?.byName ?? []}
						color='#9c27b0'
						isLoading={loading}
						onBarClick={openName}
					/>
				</Grid>
			</Grid>

			<Box sx={{ mt: 2 }}>
				<ForecastChart points={stats?.forecast ?? []} isLoading={loading} onBarClick={openExpireMonth} />
			</Box>

			{drill && <LicensesDrillModal drill={drill} onClose={() => setDrill(null)} />}
		</Box>
	)
}
