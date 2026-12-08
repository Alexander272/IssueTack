import { useState, type FC } from 'react'
import { Box, Button, Paper, Typography } from '@mui/material'

import { PeriodView } from './PeriodView'
import { StatusDonutView } from './StatusDonutView'
import type { StatusChartProps, View } from './model'
import { useStatusChart } from './useStatusChart'
import { formatRange } from './utils'

export const StatusChart: FC<StatusChartProps> = ({
	buckets,
	summary,
	trend,
	from,
	to,
	isLoading,
	workingDays,
	onBarClick,
	onCreatedDayClick,
	onResolvedDayClick,
}) => {
	const [view, setView] = useState<View>('status')
	const { data, stats } = useStatusChart({ buckets, summary, trend, from, to, workingDays })

	return (
		<Paper sx={{ p: 3, border: '1px solid #e5e7eb', borderRadius: '12px', height: '100%' }} elevation={0}>
			<Box
				sx={{
					display: 'flex',
					alignItems: 'flex-start',
					justifyContent: 'space-between',
					gap: 1,
					mb: 0.5,
					flexWrap: 'wrap',
				}}
			>
				<Box sx={{ flex: 1, minWidth: 220 }}>
					<Typography variant='h6' sx={{ fontWeight: 600, lineHeight: 1.25 }}>
						Заявки
					</Typography>
					<Typography sx={{ fontSize: '0.8125rem', color: '#6b7280', mt: 0.5, minHeight: 20 }}>
						{view === 'status' ? 'Созданные за период, текущий статус · ' : ''}
						{formatRange(from, to)} · {stats.days} дн.
						{stats.workingDays > 0 ? ` (${stats.workingDays} раб.)` : ''}
					</Typography>
				</Box>
				<Box sx={{ display: 'flex', gap: 0.5, flexShrink: 0, alignSelf: 'flex-start' }}>
					{(
						[
							['status', 'По статусам'],
							['period', 'За период'],
						] as const
					).map(([key, label]) => (
						<Button
							key={key}
							size='small'
							onClick={() => setView(key)}
							sx={{
								textTransform: 'none',
								fontSize: '0.75rem',
								minWidth: 96,
								px: 1.5,
								py: 0.25,
								borderRadius: '6px',
								color: view === key ? 'primary.main' : '#6b7280',
								fontWeight: view === key ? 600 : 400,
								bgcolor: view === key ? '#eff6ff' : 'transparent',
								'&:hover': { bgcolor: view === key ? '#eff6ff' : '#f3f4f6' },
							}}
						>
							{label}
						</Button>
					))}
				</Box>
			</Box>

			{view === 'status' ? (
				<StatusDonutView data={data} isLoading={isLoading} onBarClick={onBarClick} />
			) : (
				<PeriodView
					stats={stats}
					onCreatedDayClick={onCreatedDayClick}
					onResolvedDayClick={onResolvedDayClick}
				/>
			)}
		</Paper>
	)
}
