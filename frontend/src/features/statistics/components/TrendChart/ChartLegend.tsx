import type { FC } from 'react'
import { Box, Typography, alpha, useTheme } from '@mui/material'

export const ChartLegend: FC<{ showWeekends: boolean; showHolidays: boolean }> = ({ showWeekends, showHolidays }) => {
	const theme = useTheme()
	return (
		<Box sx={{ display: 'flex', gap: 2, mt: 1, flexWrap: 'wrap', alignItems: 'center' }}>
			<LegendSwatch color='#2196f3' border='#2196f3' label='Создано' kind='line' />
			<LegendSwatch color='#4caf50' border='#4caf50' label='Решено' kind='line' />
			{showWeekends && (
				<LegendSwatch
					color={alpha(theme.palette.text.primary, 0.07)}
					border={alpha(theme.palette.text.primary, 0.16)}
					label='Выходные'
				/>
			)}
			{showHolidays && (
				<LegendSwatch
					color={alpha(theme.palette.warning.main, 0.14)}
					border={alpha(theme.palette.warning.main, 0.35)}
					label='Праздники / нерабочие'
				/>
			)}
		</Box>
	)
}

const LegendSwatch: FC<{ color: string; border: string; label: string; kind?: 'box' | 'line' }> = ({
	color,
	border,
	label,
	kind = 'box',
}) => (
	<Box sx={{ display: 'flex', alignItems: 'center', gap: 0.75 }}>
		{kind === 'line' ? (
			<Box sx={{ width: 14, height: 0, borderTop: '2px solid', borderColor: color }} />
		) : (
			<Box
				sx={{
					width: 14,
					height: 10,
					borderRadius: '2px',
					bgcolor: color,
					border: '1px solid',
					borderColor: border,
				}}
			/>
		)}
		<Typography sx={{ fontSize: '0.75rem', color: '#6b7280' }}>{label}</Typography>
	</Box>
)
