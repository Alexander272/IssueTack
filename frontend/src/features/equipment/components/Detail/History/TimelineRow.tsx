import type { FC } from 'react'
import { Box, Typography } from '@mui/material'
import dayjs from 'dayjs'
import { ArrowRightIcon } from 'lucide-mui'

import type { Entry, Value } from './historyTypes'

const fmtTime = (d: string) => dayjs(d).format('HH:mm')

export const TimelineRow: FC<{ entry: Entry; last: boolean }> = ({ entry, last }) => (
	<Box sx={{ display: 'flex', gap: 1.5 }}>
		<Box sx={{ display: 'flex', flexDirection: 'column', alignItems: 'center', width: 32, flexShrink: 0 }}>
			<Box
				sx={{
					width: 32,
					height: 32,
					borderRadius: '50%',
					bgcolor: `${entry.color}1a`,
					color: entry.color,
					display: 'flex',
					alignItems: 'center',
					justifyContent: 'center',
					flexShrink: 0,
				}}
			>
				<entry.Icon sx={{ fontSize: 15 }} />
			</Box>
			{!last && <Box sx={{ flex: 1, width: '1px', bgcolor: '#e5e7eb', my: 0.5 }} />}
		</Box>

		<Box sx={{ flex: 1, minWidth: 0, pb: last ? 1.5 : 2.5 }}>
			<Box sx={{ display: 'flex', alignItems: 'baseline', justifyContent: 'space-between', gap: 1 }}>
				<Typography sx={{ fontSize: 14, color: '#374151' }}>
					{entry.actor && (
						<Box component='span' sx={{ fontWeight: 600, color: '#1f2937' }}>
							{entry.actor}{' '}
						</Box>
					)}
					{entry.action}
				</Typography>
				<Typography sx={{ fontSize: 12, color: '#9ca3af', whiteSpace: 'nowrap' }}>
					{fmtTime(entry.date)}
				</Typography>
			</Box>

			{(entry.primary || entry.from || entry.to) && (
				<Box sx={{ display: 'flex', alignItems: 'center', gap: 0.75, mt: 0.75, flexWrap: 'wrap' }}>
					{entry.primary ? (
						<>
							<ValueChip value={entry.primary.value} />
							{entry.primary.comment && (
								<Typography component='span' sx={{ fontSize: 12, color: '#6b7280' }}>
									· {entry.primary.comment}
								</Typography>
							)}
						</>
					) : (
						<>
							{entry.from && <ValueChip value={entry.from} strike />}
							{entry.from && entry.to && <ArrowRightIcon sx={{ fontSize: 14, color: '#9ca3af' }} />}
							{entry.to && <ValueChip value={entry.to} />}
						</>
					)}
				</Box>
			)}

			{entry.note && <Typography sx={{ fontSize: 12, color: '#6b7280', mt: 0.5 }}>{entry.note}</Typography>}
		</Box>
	</Box>
)

const ValueChip: FC<{ value: Value; strike?: boolean }> = ({ value, strike }) => (
	<Box
		sx={{
			display: 'inline-flex',
			alignItems: 'center',
			px: 1,
			py: 0.25,
			borderRadius: '999px',
			fontSize: 12,
			fontWeight: 500,
			bgcolor: `${value.color}1a`,
			color: value.color,
			border: '1px solid',
			borderColor: `${value.color}33`,
			textDecoration: strike ? 'line-through' : 'none',
		}}
	>
		{value.label}
	</Box>
)
