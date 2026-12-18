import { type FC, useState } from 'react'
import { useNavigate } from 'react-router'
import { Box, CircularProgress, Dialog, DialogContent, DialogTitle, Grid, IconButton, Typography } from '@mui/material'
import { AlertTriangleIcon, BoxesIcon, TimerIcon, XIcon } from 'lucide-mui'

import { useGetEquipmentStatisticsQuery, useGetEquipmentStatisticsListQuery } from '../statisticsApiSlice'
import { BreakdownChart } from './BreakdownChart'
import { StatKpiCard } from './StatKpiCard'
import { equipmentDetailPath } from '@/features/equipment/utils/paths'
import { getEquipmentStatus, type EquipmentStatus } from '@/features/equipment/types/equipment'
import { getShortDate } from '@/utils/date'
import type {
	IEquipmentStatItem,
	IEquipmentStatListParams,
	EquipmentStatListDimension,
} from '../types/statistics'

// IDrill — выбранный разрез для drill-down списка.
interface IDrill {
	dim: EquipmentStatListDimension
	id?: string
	name: string
}

const PAGE_SIZE = 20

const DIMENSION_LABELS: Record<EquipmentStatListDimension, string> = {
	status: 'по статусу',
	type: 'по типу',
	site: 'по площадке',
	responsible: 'по ответственному',
	age: 'по возрасту',
	warranty: 'по гарантии',
}

const share = (part?: number, whole?: number) =>
	part != null && whole != null && whole > 0 ? `${Math.round((part / whole) * 100)}% от всех единиц` : undefined

// warrantySoon — гарантия истекает в ближайшие 90 дней (подсветка в модалке).
const warrantySoon = (warrantyUntil?: string | null) => {
	if (!warrantyUntil) return false
	const d = new Date(warrantyUntil)
	const now = new Date()
	const limit = new Date(now)
	limit.setDate(limit.getDate() + 90)
	return d >= now && d <= limit
}

// equipmentDetails — вторая строка единицы: инвентарный/серийный номера, тип,
// площадка, дата ввода.
const equipmentDetails = (item: IEquipmentStatItem): string => {
	const parts: string[] = []
	if (item.inventoryNumber) parts.push(`инв. № ${item.inventoryNumber}`)
	if (item.serialNumber) parts.push(`s/n ${item.serialNumber}`)
	if (item.typeName) parts.push(item.typeName)
	if (item.siteName) parts.push(item.siteName)
	if (item.commissionedAt) parts.push(`введена ${getShortDate(item.commissionedAt)}`)
	else if (item.ageBucket) parts.push(item.ageBucket)
	return parts.join(' · ')
}

interface IDrillModalProps {
	drill: IDrill
	onClose: () => void
}

// EquipmentDrillModal — модальный список единиц выбранного разреза, как
// StatisticsTicketsModal у заявок: «Показать ещё» растит limit, клик по
// строке закрывает модалку и уводит в карточку единицы.
const EquipmentDrillModal: FC<IDrillModalProps> = ({ drill, onClose }) => {
	const navigate = useNavigate()
	const [limit, setLimit] = useState(PAGE_SIZE)
	const params: IEquipmentStatListParams = {
		dim: drill.dim,
		...(drill.id ? { id: drill.id } : {}),
		limit,
		offset: 0,
	}
	const { data, isLoading } = useGetEquipmentStatisticsListQuery(params)
	const items = data?.data ?? []
	const total = data?.total ?? 0

	const openItem = (item: IEquipmentStatItem) => {
		onClose()
		navigate(equipmentDetailPath(item.id))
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
						{items.map(item => {
							const st = getEquipmentStatus(item.status as EquipmentStatus)
							const details = equipmentDetails(item)
							const soon = warrantySoon(item.warrantyUntil)
							return (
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
										<Typography variant='body2' className='row-title' sx={{ fontWeight: 600, color: '#111827' }}>
											{item.name}
										</Typography>
										{details && (
											<Typography variant='body2' color='text.secondary' sx={{ mt: 0.25 }}>
												{details}
											</Typography>
										)}
									</Box>
									<Box sx={{ flexShrink: 0, textAlign: 'right' }}>
										<Typography variant='body2' sx={{ color: st.color, fontWeight: 600 }}>
											{st.label}
										</Typography>
										<Typography variant='body2' color='text.secondary'>
											{item.responsible}
										</Typography>
										{item.warrantyUntil && (
											<Typography variant='body2' sx={{ color: soon ? '#ea580c' : '#6b7280', fontWeight: soon ? 600 : 400 }}>
												гарантия до {getShortDate(item.warrantyUntil)}
												{soon ? ' · скоро истекает' : ''}
											</Typography>
										)}
									</Box>
								</Box>
							)
						})}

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

// EquipmentStatsView — агрегаты статистики оборудования: карточки, разрезы
// (статус, площадка, тип, топ ответственных, возраст, гарантия) и drill-down.
export const EquipmentStatsView: FC = () => {
	const { data, isLoading, isFetching } = useGetEquipmentStatisticsQuery({})
	const stats = data?.data
	const [drill, setDrill] = useState<IDrill | null>(null)

	const openDrill = (dim: EquipmentStatListDimension, id?: string, name?: string) =>
		setDrill({ dim, id, name: name ?? id ?? '' })
	const openStatus = (id: string) =>
		openDrill('status', id, stats?.byStatus.find(b => b.id === id)?.name ?? id)
	const openSite = (id: string) => openDrill('site', id, stats?.bySite.find(b => b.id === id)?.name ?? id)
	const openType = (id: string) => openDrill('type', id, stats?.byType.find(b => b.id === id)?.name ?? id)
	const openResponsible = (id: string) =>
		openDrill('responsible', id, stats?.byResponsible.find(b => b.id === id)?.name ?? id)
	const openAge = (id: string) => openDrill('age', id, id)

	const loading = isLoading || isFetching

	return (
		<Box>
			{/* Карточки: всего, гарантия в ближайшие 90 дней, без гарантии. */}
			<Grid container spacing={2} sx={{ mb: 2 }}>
				<Grid size={{ xs: 12, sm: 4 }}>
					<StatKpiCard label='Всего единиц' value={stats?.total} color='#2196f3' icon={BoxesIcon} isLoading={loading} />
				</Grid>
				<Grid size={{ xs: 12, sm: 4 }}>
					<StatKpiCard
						label='Гарантия в ближайшие 90 дней'
						value={stats?.warrantySoon}
						color='#ff9800'
						icon={TimerIcon}
						subtitle={share(stats?.warrantySoon, stats?.total)}
						isLoading={loading}
						onClick={() => openDrill('warranty', 'soon', 'Гарантия в ближайшие 90 дней')}
					/>
				</Grid>
				<Grid size={{ xs: 12, sm: 4 }}>
					<StatKpiCard
						label='Без гарантии'
						value={stats?.warrantyNotSpecified}
						color='#f44336'
						icon={AlertTriangleIcon}
						subtitle={share(stats?.warrantyNotSpecified, stats?.total)}
						isLoading={loading}
						onClick={() => openDrill('warranty', 'none', 'Без гарантии')}
					/>
				</Grid>
			</Grid>

			<Typography variant='body2' color='text.secondary' sx={{ mb: 2 }}>
				Количественный учёт (quantity tracked) в этой статистике не учитывается; списанная техника исключена.
			</Typography>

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
						title='По площадкам'
						buckets={stats?.bySite ?? []}
						color='#ff9800'
						isLoading={loading}
						onBarClick={openSite}
					/>
				</Grid>
				<Grid size={{ xs: 12, md: 6 }}>
					<BreakdownChart
						title='По типам'
						buckets={stats?.byType ?? []}
						color='#27b05c'
						isLoading={loading}
						onBarClick={openType}
					/>
				</Grid>
				<Grid size={{ xs: 12, md: 6 }}>
					<BreakdownChart
						title='Топ ответственных'
						buckets={stats?.byResponsible ?? []}
						color='#9c27b0'
						isLoading={loading}
						onBarClick={openResponsible}
					/>
				</Grid>
				<Grid size={{ xs: 12, md: 6 }}>
					<BreakdownChart
						title='По возрасту'
						buckets={stats?.byAge ?? []}
						color='#0288d1'
						isLoading={loading}
						onBarClick={openAge}
					/>
				</Grid>
			</Grid>

			{drill && <EquipmentDrillModal drill={drill} onClose={() => setDrill(null)} />}
		</Box>
	)
}
