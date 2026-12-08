import type { FC } from 'react'
import { Box, Typography } from '@mui/material'
import { PieChart } from '@mui/x-charts/PieChart'

type DonutItem = {
	id: string
	value: number
	label: string
	color: string
}

type Props = {
	data: DonutItem[]
	isLoading: boolean
	onBarClick?: (status: string) => void
}

export const StatusDonutView: FC<Props> = ({ data, isLoading, onBarClick }) => {
	const handleItemClick = (_event: unknown, item: { dataIndex: number }) => {
		if (!onBarClick || item.dataIndex == null) return
		const sector = data[item.dataIndex]
		if (!sector) return
		onBarClick(sector.id)
	}

	if (data.length === 0 && !isLoading) {
		return (
			<Box sx={{ py: 6, textAlign: 'center', color: '#6b7280' }}>
				<Typography variant='body2'>Нет данных за выбранный период</Typography>
			</Box>
		)
	}

	return (
		<PieChart
			height={320}
			series={[
				{
					data,
					innerRadius: '55%',
					paddingAngle: 3,
					cornerRadius: 8,
					arcLabel: 'value',
					arcLabelMinAngle: 10,
					highlightScope: { fade: 'global', highlight: 'item' },
				},
			]}
			margin={{ top: 8, bottom: 8, left: 8, right: 8 }}
			onItemClick={handleItemClick}
		/>
	)
}
