import type { FC } from 'react'
import { Box, Typography } from '@mui/material'

import { BalanceSparkline } from './BalanceSparkline'
import { Metric } from './Metric'
import type { PeriodStats } from './model'
import { formatShort } from './utils'

type Props = {
	stats: PeriodStats
	onCreatedDayClick?: (date: string) => void
	onResolvedDayClick?: (date: string) => void
}

const toneStyles = {
	up: { bg: '#fff7f7', border: '#fde2e2', value: '#d32f2f' },
	down: { bg: '#f3fbf5', border: '#d8efe0', value: '#2e7d32' },
	neutral: { bg: '#f9fafb', border: '#e5e7eb', value: '#374151' },
} as const

const formatWorkDays = (value: number) => `${Math.round(Math.abs(value) * 10) / 10} раб. дн.`

const getNetExplanation = (stats: PeriodStats) => {
	if (stats.netTone === 'neutral') return 'баланс почти не изменился'

	const direction = stats.net > 0 ? 'создано больше, чем решено и отменено' : 'решено и отменено больше, чем создано'
	const hasWorkDayEstimate = Number.isFinite(stats.netWorkDays) && Math.abs(stats.netWorkDays) <= 30
	if (!hasWorkDayEstimate) return direction

	return `${direction} (≈ ${formatWorkDays(stats.netWorkDays)})`
}

export const PeriodView: FC<Props> = ({ stats, onCreatedDayClick, onResolvedDayClick }) => {
	const tone = toneStyles[stats.netTone]

	return (
		<Box sx={{ minHeight: 320, display: 'flex', flexDirection: 'column', gap: 1, mt: 1 }}>
			<Box sx={{ display: 'grid', gridTemplateColumns: 'repeat(2, minmax(0, 1fr))', gap: 1 }}>
				<Metric
					label='Максимум создано за день'
					value={stats.maxCreatedDay ? String(stats.maxCreated) : '—'}
					hint={stats.maxCreatedDay ? formatShort(stats.maxCreatedDay) : 'нет данных'}
					valueColor='#1976d2'
					onClick={
						onCreatedDayClick && stats.maxCreatedDay ? () => onCreatedDayClick(stats.maxCreatedDay) : undefined
					}
				/>
				<Metric
					label='Максимум решено за день'
					value={stats.maxResolvedDay ? String(stats.maxResolved) : '—'}
					hint={stats.maxResolvedDay ? formatShort(stats.maxResolvedDay) : 'нет данных'}
					valueColor='#2e7d32'
					onClick={
						onResolvedDayClick && stats.maxResolvedDay ? () => onResolvedDayClick(stats.maxResolvedDay) : undefined
					}
				/>
			</Box>

			<Box sx={{ p: 1.5, borderRadius: '10px', bgcolor: tone.bg, border: '1px solid', borderColor: tone.border }}>
				<Box sx={{ display: 'flex', justifyContent: 'space-between', gap: 2, alignItems: 'flex-start', mb: 1 }}>
					<Box>
						<Typography sx={{ fontSize: '0.8125rem', color: '#6b7280', mb: 0.25 }}>
							Создано − решено − отменено за период
						</Typography>
						<Typography sx={{ fontSize: '1.6rem', fontWeight: 700, lineHeight: 1.2, color: tone.value }}>
							{stats.net > 0 ? '+' : ''}
							{stats.net}
						</Typography>
						<Typography sx={{ fontSize: '0.8125rem', color: '#6b7280', mt: 0.5 }}>
							{getNetExplanation(stats)}
						</Typography>
					</Box>
					<Box sx={{ textAlign: 'right', flexShrink: 0 }}>
						<Typography sx={{ fontSize: '0.75rem', color: '#9ca3af' }}>создано / решено / отменено</Typography>
						<Typography sx={{ fontSize: '0.9375rem', fontWeight: 600, color: '#374151', mt: 0.25 }}>
							{stats.total} / {stats.resolved} / {stats.cancelled}
						</Typography>
					</Box>
				</Box>
				<BalanceSparkline points={stats.balance} toneColor={tone.value} />
			</Box>
		</Box>
	)
}
