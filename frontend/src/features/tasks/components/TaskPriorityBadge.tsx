import { Box, Typography, type SxProps, type Theme } from '@mui/material'
import type { Priority } from '../types/task'
import { PRIORITY_MAP } from '../constants/taskMaps'
import { UrgencyBars } from './UrgencyBars'

interface Props {
	priority: Priority
	sx?: SxProps<Theme>
}

export const TaskPriorityBadge = ({ priority, sx }: Props) => {
	const info = PRIORITY_MAP[priority]

	return (
		<Box
			sx={{
				display: 'inline-flex',
				alignItems: 'center',
				gap: 1,
				minWidth: 0,
				maxWidth: '100%',
				bgcolor: info.bgColor,
				color: info.textColor,
				px: 2,
				py: 0.75,
				borderRadius: '16px',
				fontSize: '0.875rem',
				fontWeight: 500,
				...sx,
			}}
		>
			<UrgencyBars level={info.barCount} color={info.barColor} />
			<Typography
				component='span'
				sx={{
					fontSize: '0.875rem',
					fontWeight: 500,
					minWidth: 0,
					overflow: 'hidden',
					textOverflow: 'ellipsis',
					whiteSpace: 'nowrap',
				}}
			>
				{info.label}
			</Typography>
		</Box>
	)
}
