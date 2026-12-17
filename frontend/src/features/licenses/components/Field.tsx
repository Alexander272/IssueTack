import type { FC, ReactNode } from 'react'
import { Box, Tooltip, Typography } from '@mui/material'
import { InfoIcon } from 'lucide-mui'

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

// Подпись поля формы лицензии — как в формах оборудования. hint — необязательная
// подсказка у подписи («?» с тултипом): не занимает строку под полем, поэтому
// соседние поля в одной строке сетки остаются равной высоты.
export const Field: FC<{ label: string; required?: boolean; hint?: string; children: ReactNode }> = ({
	label,
	required,
	hint,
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
			{hint && (
				<Tooltip title={hint} placement='top'>
					<Box
						component='span'
						sx={{
							display: 'inline-flex',
							ml: 0.5,
							verticalAlign: '-2px',
							color: 'text.secondary',
							cursor: 'help',
						}}
					>
						<InfoIcon sx={{ fontSize: 13 }} />
					</Box>
				</Tooltip>
			)}
		</Typography>
		{children}
	</Box>
)
