import type { FC } from 'react'
import { ToggleButton, ToggleButtonGroup } from '@mui/material'

import { GROUPS, type Group } from './historyTypes'

type Props = {
	value: Group | 'all'
	onChange: (value: Group | 'all') => void
}

export const HistoryFilter: FC<Props> = ({ value, onChange }) => (
	<ToggleButtonGroup
		size='small'
		exclusive
		value={value}
		onChange={(_e, next: Group | 'all' | null) => next && onChange(next)}
		sx={{
			alignSelf: 'flex-start',
			bgcolor: '#f1f5f9',
			borderRadius: '12px',
			p: 0.5,
			gap: 0.5,
			'& .MuiToggleButton-root': {
				border: 0,
				borderRadius: '9px',
				textTransform: 'none',
				fontSize: 12,
				fontWeight: 600,
				color: '#64748b',
				px: 1.5,
				py: 0.5,
				'&:hover': { bgcolor: '#e2e8f0' },
				'&.Mui-selected': {
					bgcolor: '#fff',
					color: '#1f2937',
					boxShadow: '0 1px 2px rgba(16, 24, 40, 0.08)',
					'&:hover': { bgcolor: '#fff' },
				},
			},
		}}
	>
		{GROUPS.map(g => (
			<ToggleButton key={g.value} value={g.value}>
				{g.label}
			</ToggleButton>
		))}
	</ToggleButtonGroup>
)
