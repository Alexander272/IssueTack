import type { FC } from 'react'
import { Box, Typography } from '@mui/material'

import { Switch } from '@/components/Switch/Switch'

// Карточка-переключатель из мокапа: рамка, свитч, заголовок и описание.
export const SwitchCard: FC<{
	title: string
	description: string
	checked: boolean
	onChange: (checked: boolean) => void
}> = ({ title, description, checked, onChange }) => (
	<Box
		sx={{
			display: 'flex',
			alignItems: 'flex-start',
			gap: 1.5,
			p: 1.5,
			border: '1px solid #e5e7eb',
			borderRadius: '10px',
			cursor: 'pointer',
			'&:hover': { bgcolor: '#f9fafb' },
		}}
		onClick={() => onChange(!checked)}
	>
		<Switch checked={checked} onChange={e => onChange(e.target.checked)} sx={{ mt: 0.25, flexShrink: 0 }} />
		<Box>
			<Typography sx={{ fontSize: 13, fontWeight: 600, color: '#111827' }}>{title}</Typography>
			<Typography sx={{ fontSize: 11, color: '#6b7280', mt: 0.25, lineHeight: 1.45 }}>{description}</Typography>
		</Box>
	</Box>
)
