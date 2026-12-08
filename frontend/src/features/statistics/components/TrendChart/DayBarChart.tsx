import type { FC } from 'react'
import { BarChart } from '@mui/x-charts/BarChart'
import dayjs from 'dayjs'

import { OutsideBarLabel } from '../BarLabel'
import { ChartLegend } from './ChartLegend'
import { DayTooltip } from './DayTooltip'
import { OffDayBands } from './OffDayBands'
import { PeakHighlight } from './PeakHighlight'
import type { DayTrendData } from './model'
import type { OffDay, OffKind } from './utils'

type Props = {
	data: DayTrendData
	offDays: OffDay[]
	offDayByKey: Map<string, OffKind>
	labelsByKey: Map<string, string>
	hasHoliday: boolean
	onBarClick: (_event: unknown, item: { dataIndex?: number; seriesId?: string | number }) => void
}

export const DayBarChart: FC<Props> = ({ data, offDays, offDayByKey, labelsByKey, hasHoliday, onBarClick }) => (
	<>
		<BarChart
			height={320}
			hideLegend
			grid={{ horizontal: true }}
			xAxis={[
				{
					scaleType: 'band',
					data: data.keys,
					valueFormatter: v => dayjs(String(v)).format('DD.MM'),
					// Метки по понедельникам: перед каждой рабочей неделей, совпадает с ритмом выходных.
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
					valueFormatter: (v: number | null) => (v == null ? '' : String(v)),
					barLabel: 'value',
					barLabelPlacement: 'outside',
				},
				{
					id: 'resolved',
					data: data.resolved,
					label: 'Решено',
					color: '#4caf50',
					valueFormatter: (v: number | null) => (v == null ? '' : String(v)),
					barLabel: 'value',
					barLabelPlacement: 'outside',
				},
			]}
			onItemClick={onBarClick}
			margin={{ left: 16, right: 16 }}
			slots={{
				barLabel: OutsideBarLabel,
				tooltip: () => <DayTooltip offDayByKey={offDayByKey} labelsByKey={labelsByKey} />,
			}}
			slotProps={{ tooltip: { trigger: 'axis' } }}
		>
			<OffDayBands days={offDays} />
			<PeakHighlight keys={data.keys} values={data.created} color='#1976d2' />
		</BarChart>
		<ChartLegend showWeekends={offDays.length > 0} showHolidays={hasHoliday} />
	</>
)
