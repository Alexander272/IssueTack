import { Box, Chip, Divider, InputBase, Typography } from '@mui/material'
import { Controller, useFormContext, useWatch } from 'react-hook-form'
import { Fragment, useState, type FC } from 'react'

import type { IEquipmentTypePeriodicTaskDTO } from '../../../types/equipment'
import type { PeriodPresetValue } from './types'
import { PERIOD_PRESETS, matchPreset } from './types'

const SEGMENTS: {
	name: 'periodYears' | 'periodMonths' | 'periodDays'
	unit: string
}[] = [
	{ name: 'periodYears', unit: 'лет' },
	{ name: 'periodMonths', unit: 'мес' },
	{ name: 'periodDays', unit: 'дн' },
]

export const PeriodSection: FC = () => {
	const { control, setValue } = useFormContext<IEquipmentTypePeriodicTaskDTO>()

	const years = useWatch({ control, name: 'periodYears' })
	const months = useWatch({ control, name: 'periodMonths' })
	const days = useWatch({ control, name: 'periodDays' })

	const y = Number(years) || 0
	const m = Number(months) || 0
	const d = Number(days) || 0

	const [customMode, setCustomMode] = useState(false)
	const matched = matchPreset(y, m, d)
	const showCustom = customMode || matched === 'custom'

	const applyPreset = (preset: PeriodPresetValue) => {
		const found = PERIOD_PRESETS.find(p => p.value === preset)
		if (!found) return

		setCustomMode(false)
		setValue('periodYears', found.years, { shouldDirty: true, shouldValidate: true })
		setValue('periodMonths', found.months, { shouldDirty: true, shouldValidate: true })
		setValue('periodDays', found.days, { shouldDirty: true, shouldValidate: true })
	}

	const chipSx = (selected: boolean) => ({
		height: 32,
		borderRadius: '8px',
		fontWeight: 500,
		fontSize: '13px',
		border: '1px solid',
		borderColor: selected ? '#bfdbfe' : '#e5e7eb',
		bgcolor: selected ? '#eff6ff' : '#fff',
		color: selected ? '#1e40af' : '#374151',
		'&:hover': { bgcolor: selected ? '#eff6ff' : '#f9fafb' },
	})

	return (
		<Box>
			<Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 1, mb: 1.5 }}>
				{PERIOD_PRESETS.map(preset => (
					<Chip
						key={preset.value}
						label={preset.label}
						clickable
						size='small'
						variant='outlined'
						onClick={() => applyPreset(preset.value)}
						sx={chipSx(!showCustom && matched === preset.value)}
					/>
				))}
				<Chip
					label='Свой'
					clickable
					size='small'
					variant='outlined'
					onClick={() => setCustomMode(true)}
					sx={chipSx(showCustom)}
				/>
			</Box>

			{showCustom && (
				<Box
					sx={theme => ({
						display: 'flex',
						alignItems: 'center',
						height: 40,
						borderRadius: 2,
						border: '1px solid',
						borderColor:
							theme.palette.mode === 'light' ? 'rgba(0, 0, 0, 0.23)' : 'rgba(255, 255, 255, 0.23)',
						bgcolor: 'background.paper',
						mb: 1.5,
						transition: theme.transitions.create(['border-color']),
						'&:hover': {
							borderColor: 'text.primary',
						},
						'&:focus-within': {
							borderColor: 'primary.main',
							boxShadow: `inset 0 0 0 1px ${theme.palette.primary.main}`,
						},
					})}
				>
					{SEGMENTS.map((seg, idx) => (
						<Fragment key={seg.name}>
							{idx > 0 && <Divider orientation='vertical' flexItem sx={{ my: 1 }} />}

							<Box
								onClick={e => {
									e.currentTarget.querySelector('input')?.focus()
								}}
								sx={{
									flex: 1,
									display: 'flex',
									alignItems: 'center',
									gap: 0.75,
									px: 1.5,
									height: '100%',
									minWidth: 0,
									cursor: 'text',
								}}
							>
								<Controller
									name={seg.name}
									control={control}
									render={({ field }) => (
										<InputBase
											{...field}
											type='number'
											placeholder='0'
											value={field.value === 0 ? '' : (field.value ?? '')}
											onChange={e => {
												const raw = e.target.value
												field.onChange(raw === '' ? 0 : Number(raw))
											}}
											inputProps={{
												min: 0,
												inputMode: 'numeric',
											}}
											sx={{
												width: '100%',
												minWidth: 0,
												fontSize: '0.875rem',
												color: 'text.primary',
												'& input': {
													p: 0,
													textAlign: 'right',
													MozAppearance: 'textfield',
													'&::-webkit-outer-spin-button, &::-webkit-inner-spin-button': {
														WebkitAppearance: 'none',
														margin: 0,
													},
													'&::placeholder': {
														color: 'text.disabled',
														opacity: 1,
													},
												},
											}}
										/>
									)}
								/>
								<Typography
									variant='body2'
									color='text.secondary'
									component='span'
									sx={{ flex: 'none', userSelect: 'none' }}
								>
									{seg.unit}
								</Typography>
							</Box>
						</Fragment>
					))}
				</Box>
			)}
		</Box>
	)
}
