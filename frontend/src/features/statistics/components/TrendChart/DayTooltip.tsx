import type { FC } from 'react'
import { Box, Paper, Typography } from '@mui/material'
import { ChartsTooltipContainer, useAxesTooltip } from '@mui/x-charts/ChartsTooltip'

import type { OffKind } from './utils'

type DayTooltipProps = {
	offDayByKey: Map<string, OffKind>
	labelsByKey: Map<string, string>
}

export const DayTooltip: FC<DayTooltipProps> = ({ offDayByKey, labelsByKey }) => {
	const tooltipData = useAxesTooltip()
	const axis = tooltipData?.[0]
	if (!axis || axis.seriesItems.length === 0) return null

	const key = String(axis.axisValue ?? '')
	const off = offDayByKey.get(key)
	const status = off === 'holiday' ? 'Праздник / нерабочий день' : off === 'weekend' ? 'Выходной' : 'Рабочий день'

	return (
		<ChartsTooltipContainer trigger='axis'>
			<Paper
				elevation={0}
				sx={{
					border: '1px solid #e5e7eb',
					borderRadius: '8px',
					p: 1,
					minWidth: 180,
					boxShadow: '0 6px 18px rgba(0,0,0,0.08)',
				}}
			>
				<Typography sx={{ fontSize: '0.75rem', fontWeight: 600, color: '#374151', mb: 0.25 }}>
					{labelsByKey.get(key) ?? key}
				</Typography>
				<Typography sx={{ fontSize: '0.6875rem', color: '#6b7280', mb: 0.75 }}>{status}</Typography>
				{axis.seriesItems.map(seriesItem => (
					<Box
						key={String(seriesItem.seriesId)}
						sx={{ display: 'flex', justifyContent: 'space-between', gap: 2, fontSize: '0.75rem' }}
					>
						<Box sx={{ display: 'flex', alignItems: 'center', gap: 0.75, color: '#4b5563' }}>
							<Box sx={{ width: 8, height: 8, borderRadius: '2px', bgcolor: seriesItem.color }} />
							{seriesItem.formattedLabel ?? String(seriesItem.seriesId)}
						</Box>
						<Box sx={{ fontWeight: 600, color: '#111827' }}>{String(seriesItem.formattedValue ?? '')}</Box>
					</Box>
				))}
			</Paper>
		</ChartsTooltipContainer>
	)
}
