import { ToggleButton, ToggleButtonGroup } from '@mui/material'

import { presetHiddenFields, TASK_TABLE_PRESETS, type TaskTableSettings } from '../tableSettings'

interface Props {
	settings: TaskTableSettings
	onChange: (patch: Partial<TaskTableSettings>) => void
}

export const PresetButtons = ({ settings, onChange }: Props) => {
	const hidden = new Set(settings.hidden)

	const activePreset = TASK_TABLE_PRESETS.find(preset => {
		const fields = presetHiddenFields(preset)
		return fields.length === settings.hidden.length && fields.every(field => hidden.has(field))
	})

	return (
		<ToggleButtonGroup
			value={activePreset?.id ?? null}
			exclusive
			fullWidth
			size='small'
			onChange={(_, newPresetId) => {
				if (!newPresetId) return
				const preset = TASK_TABLE_PRESETS.find(p => p.id === newPresetId)
				if (preset) {
					onChange({ hidden: presetHiddenFields(preset) })
				}
			}}
			sx={{
				mb: 2,
				bgcolor: '#f8fafc',
				border: '1px solid #e2e8f0',
				borderRadius: 2,
				p: 0.5,
				gap: 0.5,
				'& .MuiToggleButtonGroup-grouped': {
					border: 0,
					borderRadius: '6px !important',
					textTransform: 'none',
					fontSize: 12,
					fontWeight: 500,
					py: 0.5,
					color: '#475569',
					transition: 'all 0.15s ease',
					'&:hover': {
						bgcolor: 'rgba(25, 118, 210, 0.08)',
						color: 'primary.main',
					},
					'&.Mui-selected': {
						bgcolor: 'primary.main',
						color: '#ffffff',
						fontWeight: 600,
						boxShadow: '0 1px 2px rgba(25, 118, 210, 0.25)',
						'&:hover': {
							bgcolor: 'primary.dark',
						},
					},
				},
			}}
		>
			{TASK_TABLE_PRESETS.map(preset => (
				<ToggleButton key={preset.id} value={preset.id}>
					{preset.label}
				</ToggleButton>
			))}
		</ToggleButtonGroup>
	)
}

// export const PresetButtons = ({ settings, onChange }: Props) => {
// 	const hidden = new Set(settings.hidden)
// 	// Активный пресет — тот, чьё скрытие совпадает с текущим.
// 	const activePreset = TASK_TABLE_PRESETS.find(preset => {
// 		const fields = presetHiddenFields(preset)
// 		return fields.length === settings.hidden.length && fields.every(field => hidden.has(field))
// 	})

// 	return (
// 		<Stack direction='row' spacing={0.75} sx={{ mb: 1.5 }}>
// 			{TASK_TABLE_PRESETS.map(preset => {
// 				const active = activePreset?.id === preset.id
// 				return (
// 					<Button
// 						key={preset.id}
// 						size='small'
// 						variant={active ? 'contained' : 'outlined'}
// 						color={active ? 'primary' : 'inherit'}
// 						disableElevation
// 						aria-pressed={active}
// 						onClick={() => onChange({ hidden: presetHiddenFields(preset) })}
// 						sx={{
// 							...PRESET_BUTTON_SX,
// 							borderColor: active ? undefined : '#d1d5db',
// 							color: active ? undefined : '#4b5563',
// 						}}
// 					>
// 						{preset.label}
// 					</Button>
// 				)
// 			})}
// 		</Stack>
// 	)
// }
