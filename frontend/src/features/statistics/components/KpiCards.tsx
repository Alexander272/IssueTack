import type { FC, ReactNode } from 'react'
import { alpha } from '@mui/material/styles'
import { Box, Grid, Paper, Skeleton, Typography } from '@mui/material'
import {
	AlertTriangleIcon,
	CheckCircleIcon,
	MinusIcon,
	SendIcon,
	TimerIcon,
	TrendingDownIcon,
	TrendingUpIcon,
} from 'lucide-mui'

import type { IStatisticsSubtasks, IStatisticsSummary } from '../types/statistics'

interface Props {
	summary?: IStatisticsSummary
	isLoading: boolean
	onCardClick?: (cardKey: 'total' | 'active' | 'overdue' | 'resolved') => void
	showOverdue?: boolean
	from?: string
	to?: string
	workingDays?: number
}

type DeltaTone = 'up' | 'down' | 'flat'
interface Delta {
	pct: number
	tone: DeltaTone
}

const TONE_COLOR: Record<DeltaTone, string> = {
	up: '#16a34a',
	down: '#dc2626',
	flat: '#6b7280',
}

const DELTA_ICON = {
	up: TrendingUpIcon,
	down: TrendingDownIcon,
	flat: MinusIcon,
}

const percent = (value: number) => `${Math.round(value)}%`

const share = (part: number, whole: number) => (whole > 0 ? percent((part / whole) * 100) : null)

const delta = (current: number, previous: number): Delta | null => {
	if (previous <= 0) return null
	const pct = Math.round(((current - previous) / previous) * 100)
	return { pct, tone: pct > 0 ? 'up' : pct < 0 ? 'down' : 'flat' }
}

const Subtitle: FC<{ children: ReactNode; color?: string }> = ({ children, color = '#6b7280' }) => (
	<Box
		sx={{
			display: 'flex',
			alignItems: 'center',
			gap: 0.5,
			fontSize: 13,
			lineHeight: 1.4,
			color,
			mt: 0.5,
			flexWrap: 'wrap',
		}}
	>
		{children}
	</Box>
)

const SubtaskInfo: FC<{ stats?: IStatisticsSubtasks; baseValue: number }> = ({ stats, baseValue }) => {
	const withSubtasks = stats?.withSubtasks ?? 0
	const totalSubtasks = stats?.totalSubtasks ?? 0
	const pct = baseValue > 0 ? Math.round((withSubtasks / baseValue) * 100) : 0

	return (
		<Box
			sx={{
				borderTop: '1px solid #f3f4f6',
				mt: 1,
				pt: 1,
				fontSize: '0.75rem',
				lineHeight: 1.5,
			}}
		>
			<Box sx={{ color: '#4b5563' }}>
				<Box component='span' sx={{ color: '#6b7280' }}>
					с подзадачами:
				</Box>{' '}
				<Box component='span' sx={{ fontWeight: 600, color: '#111827' }}>
					{withSubtasks}
				</Box>{' '}
				<Box component='span' sx={{ color: '#6b7280' }}>
					({pct}%)
				</Box>
			</Box>
			<Box sx={{ color: '#4b5563' }}>
				<Box component='span' sx={{ color: '#6b7280' }}>
					всего подзадач:
				</Box>{' '}
				<Box component='span' sx={{ fontWeight: 600, color: '#1d4ed8' }}>
					{totalSubtasks}
				</Box>
			</Box>
		</Box>
	)
}

const daysBetween = (from?: string, to?: string) => {
	if (!from || !to) return 0
	const [y1, m1, d1] = from.split('-').map(Number)
	const [y2, m2, d2] = to.split('-').map(Number)
	const a = new Date(y1, (m1 ?? 1) - 1, d1 ?? 1)
	const b = new Date(y2, (m2 ?? 1) - 1, d2 ?? 1)
	return Math.max(1, Math.round((b.getTime() - a.getTime()) / 86400000) + 1)
}

const formatAvg = (value: number) => {
	if (value > 0 && value < 0.1) return '<0,1'
	const rounded = Math.round(value * 10) / 10
	return Number.isInteger(rounded) ? String(rounded) : rounded.toString().replace('.', ',')
}

const resolveSubtitle = (
	key: 'total' | 'active' | 'overdue' | 'resolved',
	s: IStatisticsSummary,
	from?: string,
	to?: string,
	workingDays?: number,
): ReactNode => {
	const days = daysBetween(from, to)
	const avgDays = workingDays && workingDays > 0 ? workingDays : days
	const avgLabel = workingDays && workingDays > 0 ? 'в раб. день' : 'в день'
	const avg = (value: number) => (avgDays > 0 ? ` · ${formatAvg(value / avgDays)} ${avgLabel}` : '')
	switch (key) {
		case 'total': {
			const d = delta(s.total, s.totalPrev)
			if (!d) return <Subtitle>нет данных за прошлый период{avg(s.total)}</Subtitle>
			const Icon = DELTA_ICON[d.tone]
			const text = `${d.pct > 0 ? '+' : ''}${d.pct}%`
			return (
				<Subtitle>
					<Icon sx={{ fontSize: 14, color: '#6b7280' }} />
					<span style={{ color: '#6b7280' }}>
						{text} к прошлому периоду
						{avg(s.total)}
					</span>
				</Subtitle>
			)
		}
		case 'resolved': {
			const d = delta(s.resolved, s.resolvedPrev)
			return (
				<Subtitle>
					{d ? (
						<span style={{ color: TONE_COLOR[d.tone] }}>
							{d.pct > 0 ? '+' : ''}
							{d.pct}% к прошлому периоду
						</span>
					) : (
						<span>за выбранный период</span>
					)}
					{avg(s.resolved) && <span style={{ color: '#6b7280' }}>{avg(s.resolved)}</span>}
				</Subtitle>
			)
		}
		case 'active': {
			// Активные — текущий снимок очереди, не подмножество "созданных в периоде".
			return <Subtitle>открыто сейчас</Subtitle>
		}
		case 'overdue': {
			const overdueShare = share(s.overdue, s.active)
			return <Subtitle>{overdueShare ? `${overdueShare} от активных` : 'активных нет'}</Subtitle>
		}
	}
}

const cards = [
	{ key: 'total', label: 'Новых заявок', color: '#2196f3', icon: SendIcon },
	{ key: 'active', label: 'Активные', color: '#ff9800', icon: TimerIcon },
	{ key: 'overdue', label: 'Просроченные', color: '#f44336', icon: AlertTriangleIcon },
	{ key: 'resolved', label: 'Решено', color: '#4caf50', icon: CheckCircleIcon },
] as const

export const KpiCards: FC<Props> = ({ summary, isLoading, onCardClick, showOverdue = false, from, to, workingDays }) => {
	const visibleCards = cards.filter(card => showOverdue || card.key !== 'overdue')
	const gridSizes = visibleCards.length === 3 ? { xs: 12, sm: 4, md: 4 } : { xs: 12, sm: 6, md: 3 }

	return (
		<Grid container spacing={2} sx={{ mb: 2 }}>
			{visibleCards.map(card => {
				const Icon = card.icon
				const value = summary?.[card.key] ?? 0
				const hasData = summary && value > 0
				return (
					<Grid key={card.key} size={gridSizes}>
						<Paper
							sx={{
								py: 2,
								px: 3,
								border: '1px solid #e5e7eb',
								borderRadius: '12px',
								cursor: hasData && onCardClick ? 'pointer' : 'default',
								transition: 'box-shadow 0.2s, transform 0.2s',
								...(hasData &&
									onCardClick && {
										'&:hover': {
											boxShadow: '0 4px 12px rgba(0,0,0,0.1)',
											transform: 'translateY(-2px)',
										},
									}),
							}}
							elevation={0}
							onClick={() => hasData && onCardClick?.(card.key)}
						>
							<Box
								sx={{
									display: 'flex',
									alignItems: 'flex-start',
									justifyContent: 'space-between',
									gap: 2,
								}}
							>
								<Box sx={{ minWidth: 0 }}>
									<Typography sx={{ display: 'block', mb: 0.5, color: '#4b5563' }}>
										{card.label}
									</Typography>
									{isLoading ? (
										<Skeleton variant='text' width={64} height={40} />
									) : (
										<Typography variant='h4' sx={{ color: card.color, fontWeight: 'bold' }}>
											{value}
										</Typography>
									)}
									{!isLoading && summary && resolveSubtitle(card.key, summary, from, to, workingDays)}
								</Box>
								<Box
									sx={{
										flexShrink: 0,
										width: 48,
										height: 48,
										borderRadius: 2,
										display: 'flex',
										alignItems: 'center',
										justifyContent: 'center',
										bgcolor: alpha(card.color, 0.12),
									}}
								>
									<Icon sx={{ color: card.color, fontSize: 26 }} />
								</Box>
							</Box>
							{!isLoading && summary && (
								<SubtaskInfo stats={summary.subtasks?.[card.key]} baseValue={value} />
							)}
						</Paper>
					</Grid>
				)
			})}
		</Grid>
	)
}
