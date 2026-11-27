import { useMemo, type FC } from 'react'
import {
	Chip,
	InputAdornment,
	Stack,
	TextField,
	ToggleButton,
	ToggleButtonGroup,
	Tooltip,
	Typography,
} from '@mui/material'
import { Controller, useFormContext, useWatch } from 'react-hook-form'

import type { IEquipmentDTO } from '../../../types/equipment'
import { Field } from '../UnitForm/Field'
import { inputProps } from '../UnitForm/consts'
import { calcDurationUntil, DURATION_UNIT_OPTIONS, type DurationPreset, type DurationUnit } from './form'
import { CircleQuestionMarkIcon } from 'lucide-mui'

type Props = {
	label: string
	valueName: 'warrantyDurationValue' | 'serviceLifeDurationValue'
	unitName: 'warrantyDurationUnit' | 'serviceLifeDurationUnit'
	baseName: 'purchaseDate' | 'commissionedAt'
	hint: string
	presets?: DurationPreset[]
}

const toMonths = (val: number, u: DurationUnit) => (u === 'years' ? val * 12 : val)

export const DurationField: FC<Props> = ({ label, valueName, unitName, baseName, hint, presets }) => {
	const { control, setValue } = useFormContext<IEquipmentDTO>()

	const [rawValue, rawUnit, baseDate] = useWatch({
		control,
		name: [valueName, unitName, baseName] as const,
	})

	const value = Number(rawValue) || 0
	const unit = (rawUnit as DurationUnit) || 'years'
	const calculatedUntil = calcDurationUntil(value, unit, baseDate)

	const summaryText = useMemo(() => {
		if (calculatedUntil) return `До: ${calculatedUntil}`
		if (value > 0) {
			return unit === 'years' ? `≈ ${value * 12} мес.` : `${value} мес.`
		}
		return null
	}, [calculatedUntil, value, unit])

	const applyPreset = (preset: DurationPreset) => {
		setValue(valueName, preset.value, { shouldDirty: true, shouldValidate: true })
		setValue(unitName, preset.unit, { shouldDirty: true, shouldValidate: true })
	}

	return (
		<Field
			label={label}
			headerEnd={
				<Tooltip title={hint}>
					<Stack direction={'row'} spacing={1} sx={{ alignItems: 'center' }}>
						{summaryText && (
							<Typography
								variant='caption'
								sx={{
									color: calculatedUntil ? 'text.primary' : 'text.secondary',
									fontWeight: calculatedUntil ? 700 : 500,
									whiteSpace: 'nowrap',
									cursor: 'help',
								}}
							>
								{summaryText}
							</Typography>
						)}
						{!summaryText && <CircleQuestionMarkIcon sx={{ fontSize: 12, cursor: 'help' }} />}
					</Stack>
				</Tooltip>
			}
		>
			<Controller
				control={control}
				name={valueName}
				render={({ field }) => (
					<TextField
						{...field}
						{...inputProps}
						fullWidth
						type='number'
						placeholder='Не задано'
						value={field.value ?? ''}
						onChange={e => {
							const val = e.target.value
							field.onChange(val === '' ? '' : Math.max(0, Number(val)))
						}}
						sx={{
							'.MuiOutlinedInput-root': { pr: 1 },
						}}
						slotProps={{
							htmlInput: { min: 0 },
							input: {
								endAdornment: (
									<InputAdornment position='end' sx={{ mr: -0.5 }}>
										<Controller
											control={control}
											name={unitName}
											render={({ field: unitField }) => (
												<ToggleButtonGroup
													exclusive
													size='small'
													value={(unitField.value as DurationUnit) ?? 'years'}
													onChange={(_, newValue) => {
														if (newValue !== null) unitField.onChange(newValue)
													}}
													sx={{
														bgcolor: 'action.hover',
														p: 0.25,
														borderRadius: 1.5,
														'& .MuiToggleButtonGroup-grouped': {
															border: 0,
															borderRadius: '6px !important',
															py: 0.5,
															px: 1.5,
															fontSize: '0.75rem',
															lineHeight: 1.4,
															textTransform: 'none',
															color: 'text.secondary',
															'&.Mui-selected': {
																bgcolor: 'rowActive.light',
																color: 'primary.main',
																fontWeight: 600,
																'&:hover': {
																	bgcolor: 'rowActive.main',
																},
															},
														},
													}}
												>
													{DURATION_UNIT_OPTIONS.map(option => (
														<ToggleButton key={option.value} value={option.value}>
															{option.label}
														</ToggleButton>
													))}
												</ToggleButtonGroup>
											)}
										/>
									</InputAdornment>
								),
							},
						}}
					/>
				)}
			/>
			{presets && presets.length > 0 && (
				<Stack direction='row' spacing={0.75} sx={{ mt: 0.75, flexWrap: 'wrap', gap: 0.5 }}>
					{presets.map(preset => {
						const isSelected = value > 0 && toMonths(value, unit) === toMonths(preset.value, preset.unit)

						return (
							<Chip
								key={`${preset.value}-${preset.unit}`}
								label={preset.label}
								size='small'
								variant='outlined'
								onClick={() => applyPreset(preset)}
								sx={{
									borderRadius: 1.5,
									height: 24,
									fontSize: '0.75rem',
									fontWeight: isSelected ? 500 : 400,
									borderColor: isSelected ? 'rowActive.light' : 'divider',
									bgcolor: isSelected ? 'rowActive.light' : 'transparent',
									color: isSelected ? 'primary.main' : 'text.secondary',
									transition: 'all 0.15s ease',
									'& .MuiChip-label': {
										px: 1,
									},
									'&.MuiChip-clickable:hover, &.Mui-focusVisible': {
										bgcolor: isSelected ? 'rowActive.light' : 'action.hover',
										borderColor: isSelected ? 'primary.main' : 'text.disabled',
									},
								}}
							/>
						)
					})}
				</Stack>
			)}
		</Field>
	)
}
