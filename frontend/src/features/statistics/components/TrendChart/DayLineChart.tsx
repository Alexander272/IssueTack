import type { FC } from 'react'
import { LineChart } from '@mui/x-charts/LineChart'
import dayjs from 'dayjs'

import { ChartLegend } from './ChartLegend'
import { DayTooltip } from './DayTooltip'
import { OffDayBands } from './OffDayBands'
import type { DayTrendData } from './model'
import type { OffDay, OffKind } from './utils'

type Props = {
	data: DayTrendData
	offDays: OffDay[]
	offDayByKey: Map<string, OffKind>
	labelsByKey: Map<string, string>
	hasHoliday: boolean
	onAxisClick: (_event: unknown, params: { dataIndex?: number | null } | null) => void
}

export const DayLineChart: FC<Props> = ({ data, offDays, offDayByKey, labelsByKey, hasHoliday, onAxisClick }) => (
	<>
		<LineChart
			height={320}
			hideLegend
			grid={{ horizontal: true }}
			xAxis={[
				{
					scaleType: 'point',
					data: data.keys,
					valueFormatter: v => dayjs(String(v)).format('DD.MM'),
					tickLabelInterval: value => dayjs(String(value)).day() === 1,
				},
			]}
			yAxis={[{ min: 0 }]}
			series={[
				{
					id: 'created',
					data: data.created,
					label: 'Создано',
					color: '#2196f3',
					curve: 'monotoneX',
					showMark: ({ value }) => Number(value ?? 0) > 0,
					valueFormatter: (v: number | null) => (v == null ? '' : String(v)),
				},
				{
					id: 'resolved',
					data: data.resolved,
					label: 'Решено',
					color: '#4caf50',
					curve: 'monotoneX',
					showMark: ({ value }) => Number(value ?? 0) > 0,
					valueFormatter: (v: number | null) => (v == null ? '' : String(v)),
				},
			]}
			onAxisClick={onAxisClick}
			margin={{ left: 16, right: 24 }}
			slots={{ tooltip: () => <DayTooltip offDayByKey={offDayByKey} labelsByKey={labelsByKey} /> }}
			slotProps={{ tooltip: { trigger: 'axis' } }}
		>
			<OffDayBands days={offDays} />
		</LineChart>
		<ChartLegend showWeekends={offDays.length > 0} showHolidays={hasHoliday} />
	</>
)
