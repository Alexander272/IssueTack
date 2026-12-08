import type { FC, KeyboardEvent } from 'react'
import { Box, Typography } from '@mui/material'

type Props = {
	label: string
	value: string
	hint: string
	valueColor?: string
	onClick?: () => void
}

export const Metric: FC<Props> = ({ label, value, hint, valueColor = '#1f2937', onClick }) => {
	const handleKeyDown = onClick
		? (e: KeyboardEvent<HTMLDivElement>) => {
				if (e.key === 'Enter' || e.key === ' ') {
					e.preventDefault()
					onClick()
				}
			}
		: undefined

	return (
		<Box
			onClick={onClick}
			role={onClick ? 'button' : undefined}
			tabIndex={onClick ? 0 : undefined}
			onKeyDown={handleKeyDown}
			sx={{
				py: 1,
				px: 1.5,
				borderRadius: '10px',
				bgcolor: '#f9fafb',
				border: '1px solid #f0f0f0',
				cursor: onClick ? 'pointer' : 'default',
				transition: 'background-color 0.15s, border-color 0.15s',
				'&:hover': onClick ? { bgcolor: '#f3f4f6', borderColor: '#dbe3ef' } : undefined,
			}}
		>
			<Typography sx={{ fontSize: '0.8125rem', color: '#6b7280', mb: 0.25 }}>
				{label} {hint && `(${hint})`}
			</Typography>
			<Typography sx={{ fontSize: '1.6rem', fontWeight: 700, lineHeight: 1.2, color: valueColor }}>
				{value}
			</Typography>
		</Box>
	)
}
