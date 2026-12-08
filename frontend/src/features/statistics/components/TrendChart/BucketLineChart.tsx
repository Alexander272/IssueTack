import type { FC } from 'react'
import { LineChart } from '@mui/x-charts/LineChart'

import type { BucketTrendData } from './model'
import { formatLabel } from './utils'

export const BucketLineChart: FC<{ data: BucketTrendData }> = ({ data }) => (
	<LineChart
		height={320}
		grid={{ horizontal: true }}
		xAxis={[
			{
				scaleType: 'time',
				data: data.dates,
				valueFormatter: (value: Date) => formatLabel(value),
				tickMinStep: 24 * 3600 * 1000,
			},
		]}
		yAxis={[{ min: 0 }]}
		series={[
			{
				data: data.created,
				label: 'Создано',
				color: '#2196f3',
				curve: 'monotoneX',
				showMark: ({ value }) => Number(value ?? 0) > 0,
				connectNulls: false,
			},
			{
				data: data.resolved,
				label: 'Решено',
				color: '#4caf50',
				curve: 'monotoneX',
				showMark: ({ value }) => Number(value ?? 0) > 0,
				connectNulls: false,
			},
		]}
		margin={{ left: 40, right: 32, top: 16, bottom: 30 }}
	/>
)
