import type { FC, ReactNode } from 'react'
import { Typography } from '@mui/material'

export const SectionLabel: FC<{ children: ReactNode }> = ({ children }) => (
	<Typography
		variant='caption'
		sx={{
			display: 'block',
			color: 'text.secondary',
			fontWeight: 600,
			textTransform: 'uppercase',
			letterSpacing: '0.04em',
			mb: 1.5,
		}}
	>
		{children}
	</Typography>
)
