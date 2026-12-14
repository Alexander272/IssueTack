import type { FC, ReactNode } from 'react'
import { Box, Typography } from '@mui/material'

// Заголовок секции формы — как SectionLabel у оборудования: капс, приглушённо.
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

// Подпись поля формы лицензии — как в формах оборудования.
export const Field: FC<{ label: string; required?: boolean; children: ReactNode }> = ({
	label,
	required,
	children,
}) => (
	<Box sx={{ width: '100%' }}>
		<Typography variant='caption' sx={{ fontWeight: 600, mb: 0.5, display: 'block' }}>
			{label}
			{required && (
				<Typography component='span' color='error' sx={{ lineHeight: '1' }}>
					{' '}
					*
				</Typography>
			)}
		</Typography>
		{children}
	</Box>
)
