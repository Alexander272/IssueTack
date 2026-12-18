import { type FC } from 'react'
import { Box, Paper, Typography } from '@mui/material'
import { BarChart } from '@mui/x-charts/BarChart'
import type { IForecastPoint } from '../types/statistics'
import { CustomBarLabel } from './BarLabel'
import { formatForecastMonth } from './forecastMonth'

interface Props {
	points: IForecastPoint[]
	isLoading: boolean
	onBarClick?: (month: string) => void
}

// Прогноз истечения лицензий: 12 календарных месяцев (начиная с текущего),
// столбец на месяц — сколько лицензий истекает в нём. В текущем месяце
// учитываются только не истёкшие (expires_at >= сегодня).
export const ForecastChart: FC<Props> = ({ points, isLoading, onBarClick }) => {
	const labels = points.map(p => formatForecastMonth(p.month))
	const values = points.map(p => p.count)
	const total = points.reduce((acc, p) => acc + p.count, 0)
	const height = Math.max(160, points.length * 44 + 48)

	const handleItemClick = (_event: unknown, item: { dataIndex: number }) => {
		if (!onBarClick || item.dataIndex == null) return
		const point = points[item.dataIndex]
		if (!point) return
		onBarClick(point.month)
	}

	return (
		<Paper sx={{ p: 3, border: '1px solid #e5e7eb', borderRadius: '12px', height: '100%' }} elevation={0}>
			<Typography variant='h6' sx={{ fontWeight: 600 }}>
				Прогноз истечения лицензий
			</Typography>
			<Typography variant='body2' color='text.secondary' sx={{ mb: 2 }}>
				Сколько лицензий истекает в каждом месяце ближайшего года
				{total > 0 ? ` · всего за 12 месяцев: ${total}` : ''}
			</Typography>
			{points.length === 0 ? (
				isLoading ? (
					<Box sx={{ py: 6 }} />
				) : (
					<Box sx={{ py: 6, textAlign: 'center', color: '#6b7280' }}>
						<Typography variant='body2'>Нет данных</Typography>
					</Box>
				)
			) : (
				<BarChart
					layout='horizontal'
					height={height}
					yAxis={[{ scaleType: 'band', data: labels, width: 110, tickLabelStyle: { fontSize: 11 } }]}
					xAxis={[{ tickLabelStyle: { fontSize: 11 } }]}
					series={[{ data: values, color: '#2196f3', barLabel: 'value' as const }]}
					onItemClick={handleItemClick}
					margin={{ right: 24, top: 8, bottom: 24 }}
					borderRadius={8}
					slots={{ barLabel: CustomBarLabel }}
				/>
			)}
		</Paper>
	)
}
