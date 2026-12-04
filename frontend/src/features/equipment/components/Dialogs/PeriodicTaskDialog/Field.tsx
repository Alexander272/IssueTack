import { Box, Divider, Typography } from '@mui/material'
import type { SxProps, Theme } from '@mui/material'
import type { FC, ReactNode } from 'react'
import { FIELD_LABEL_SX } from './types'

type Props = {
	label: string
	required?: boolean
	hint?: string
	sx?: SxProps<Theme>
	children: ReactNode
}

export const Field: FC<Props> = ({ label, required, hint, sx, children }) => (
	<Box sx={sx}>
		<Typography variant='caption' sx={FIELD_LABEL_SX}>
			{label}
			{required ? ' *' : ''}
		</Typography>
		{children}
		{hint && (
			<Typography variant='caption' sx={{ color: '#6b7280', mt: 0.75, display: 'block', fontSize: '12px' }}>
				{hint}
			</Typography>
		)}
	</Box>
)

const SECTION_LABEL_SX = {
	display: 'block',
	fontWeight: 600,
	textTransform: 'uppercase',
	letterSpacing: '0.05em',
	color: '#6b7280',
	mb: 1.5,
	fontSize: '12px',
} as const

// Заголовок секции формы: единый стиль для всех блоков диалога.
export const SectionLabel: FC<{ children: ReactNode }> = ({ children }) => (
	<Typography variant='caption' sx={SECTION_LABEL_SX}>
		{children}
	</Typography>
)

// Разделитель между секциями формы.
export const SectionDivider: FC = () => <Divider sx={{ borderColor: '#f3f4f6', my: 2 }} />
