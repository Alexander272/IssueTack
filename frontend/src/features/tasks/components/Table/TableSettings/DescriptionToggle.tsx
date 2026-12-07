import { Box, Typography } from '@mui/material'

import type { TaskTableSettings } from '../tableSettings'
import { Switch } from '@/components/Switch/Switch'

interface Props {
	settings: TaskTableSettings
	onChange: (patch: Partial<TaskTableSettings>) => void
}

export const DescriptionToggle = ({ settings, onChange }: Props) => (
	<Box
		component='label'
		sx={{
			display: 'flex',
			alignItems: 'center',
			justifyContent: 'space-between',
			gap: 2,
			py: 1,
			cursor: 'pointer',
			userSelect: 'none',
		}}
	>
		<Box sx={{ flex: 1 }}>
			<Typography
				sx={{
					fontWeight: 600,
					color: settings.showDescription ? '#111827' : '#6b7280',
					fontSize: '13px',
					lineHeight: 1.4,
					transition: 'color 0.15s',
				}}
			>
				Показывать описание
			</Typography>
			<Typography
				sx={{
					color: '#6b7280',
					fontSize: '12px',
					lineHeight: 1.4,
					mt: 0.25,
				}}
			>
				Стрелка в строке раскрывает описание заявки под ней, кнопка в шапке — все сразу
			</Typography>
		</Box>

		<Switch checked={settings.showDescription} onChange={e => onChange({ showDescription: e.target.checked })} />
	</Box>
)
