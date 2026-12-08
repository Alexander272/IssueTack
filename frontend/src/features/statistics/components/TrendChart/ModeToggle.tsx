import type { FC } from 'react'
import { Box, Button } from '@mui/material'

import type { ChartMode } from './utils'

type Props = {
	value: ChartMode
	onChange: (mode: ChartMode) => void
}

const OPTIONS: Array<[ChartMode, string]> = [
	['line', 'Линия'],
	['bar', 'Столбцы'],
]

export const ModeToggle: FC<Props> = ({ value, onChange }) => (
	<Box sx={{ display: 'flex', gap: 0.5 }}>
		{OPTIONS.map(([key, label]) => (
			<Button
				key={key}
				size='small'
				onClick={() => onChange(key)}
				sx={{
					textTransform: 'none',
					fontSize: '0.75rem',
					minWidth: 0,
					px: 1.25,
					py: 0.25,
					borderRadius: '6px',
					color: value === key ? 'primary.main' : '#6b7280',
					fontWeight: value === key ? 600 : 400,
					bgcolor: value === key ? '#eff6ff' : 'transparent',
					'&:hover': { bgcolor: value === key ? '#eff6ff' : '#f3f4f6' },
				}}
			>
				{label}
			</Button>
		))}
	</Box>
)
