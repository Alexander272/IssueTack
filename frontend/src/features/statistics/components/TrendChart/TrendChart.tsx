import type { FC } from 'react'
import { Box, Paper, Typography } from '@mui/material'

import type { ITrendPoint } from '../../types/statistics'
import type { IProductionCalendar } from '@/features/calendar/types'
import { BucketLineChart } from './BucketLineChart'
import { DayBarChart } from './DayBarChart'
import { DayLineChart } from './DayLineChart'
import { ModeToggle } from './ModeToggle'
import { useTrendChart } from './useTrendChart'

interface Props {
	points: ITrendPoint[]
	from: string
	to: string
	isLoading: boolean
	calendar?: IProductionCalendar | null
	onCreatedDayClick?: (date: string) => void
	onResolvedDayClick?: (date: string) => void
}

export const TrendChart: FC<Props> = ({ points, from, to, isLoading, calendar, onCreatedDayClick, onResolvedDayClick }) => {
	const {
		data,
		offDays,
		offDayByKey,
		labelsByKey,
		isDayMode,
		isEmpty,
		hasHoliday,
		effectiveMode,
		setMode,
		handleBarClick,
		handleAxisClick,
	} = useTrendChart({ points, from, to, calendar, onCreatedDayClick, onResolvedDayClick })

	return (
		<Paper sx={{ p: 3, border: '1px solid #e5e7eb', borderRadius: '12px', height: '100%' }} elevation={0}>
			<Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 1, mb: 2, flexWrap: 'wrap' }}>
				<Typography variant='h6' sx={{ fontWeight: 600 }}>
					Динамика заявок
				</Typography>
				{isDayMode && <ModeToggle value={effectiveMode} onChange={setMode} />}
			</Box>

			{isEmpty && !isLoading ? (
				<Box sx={{ py: 6, textAlign: 'center', color: '#6b7280' }}>
					<Typography variant='body2'>Нет данных за выбранный период</Typography>
				</Box>
			) : data.mode === 'day' && effectiveMode === 'bar' ? (
				<DayBarChart
					data={data}
					offDays={offDays}
					offDayByKey={offDayByKey}
					labelsByKey={labelsByKey}
					hasHoliday={hasHoliday}
					onBarClick={handleBarClick}
				/>
			) : data.mode === 'day' ? (
				<DayLineChart
					data={data}
					offDays={offDays}
					offDayByKey={offDayByKey}
					labelsByKey={labelsByKey}
					hasHoliday={hasHoliday}
					onAxisClick={handleAxisClick}
				/>
			) : (
				<BucketLineChart data={data} />
			)}
		</Paper>
	)
}
