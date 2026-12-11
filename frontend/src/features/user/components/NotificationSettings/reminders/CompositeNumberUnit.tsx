import { type FC } from 'react'
import { Box, Divider, FormHelperText, InputBase, MenuItem, Select, Typography } from '@mui/material'
import { Controller, useFormContext, useWatch, type FieldPath } from 'react-hook-form'

import type { PriorityRemindersFormValue, ReminderUnit } from './PriorityReminderCard'
import { minutesBelowMinimum } from './escalationText'

// Композитное поле «число + единица» в одной рамке (приём из PeriodSection
// периодических задач оборудования): сегменты разделены Divider'ом, фокус
// рамки подсвечивается кольцом, клик по сегменту числа ставит в него курсор.

const UNIT_OPTIONS: { value: ReminderUnit; label: string }[] = [
	{ value: 'minutes', label: 'минут' },
	{ value: 'hours', label: 'часов' },
	{ value: 'days', label: 'дней' },
]

interface CompositeNumberUnitProps {
	label?: string
	valuePath: FieldPath<PriorityRemindersFormValue>
	unitPath: FieldPath<PriorityRemindersFormValue>
	min: number
	minMessage: string
	helperText?: string
	errorMessage?: string
}

export const CompositeNumberUnit: FC<CompositeNumberUnitProps> = ({
	label,
	valuePath,
	unitPath,
	min,
	minMessage,
	helperText,
	errorMessage,
}) => {
	const { control } = useFormContext<PriorityRemindersFormValue>()
	const watchedValue = useWatch({ control, name: valuePath })
	const watchedUnit = useWatch({ control, name: unitPath })
	const belowMinimum =
		typeof watchedValue === 'number' &&
		typeof watchedUnit === 'string' &&
		minutesBelowMinimum(watchedValue, watchedUnit as ReminderUnit, min)
	const showError = Boolean(errorMessage) || belowMinimum
	const helperShown = errorMessage ?? (belowMinimum ? 'Минимум 5 минут' : helperText)

	return (
		<Box sx={{ flexGrow: 1 }}>
			{label && (
				<Typography variant='body2' sx={{ fontWeight: 500, mb: 0.75 }}>
					{label}
				</Typography>
			)}
			<Box
				sx={theme => ({
					display: 'flex',
					alignItems: 'stretch',
					height: 40,
					borderRadius: 2,
					border: '1px solid',
					borderColor: showError
						? 'error.main'
						: theme.palette.mode === 'light'
							? 'rgba(0, 0, 0, 0.23)'
							: 'rgba(255, 255, 255, 0.23)',
					bgcolor: 'background.paper',
					transition: theme.transitions.create(['border-color', 'box-shadow']),
					'&:hover': {
						borderColor: showError ? 'error.main' : 'text.primary',
					},
					'&:focus-within': showError
						? {}
						: {
								borderColor: 'primary.main',
								boxShadow: `inset 0 0 0 1px ${theme.palette.primary.main}`,
							},
				})}
			>
				<Box
					onClick={e => {
						e.currentTarget.querySelector('input')?.focus()
					}}
					sx={{
						// Числовой сегмент узкий и прижат к левому краю: широкое поле
						// с правым выравниванием уводило цифру к разделителю вдаль от лейбла.
						width: 106,
						flexShrink: 0,
						display: 'flex',
						alignItems: 'center',
						px: 1.5,
						height: '100%',
						cursor: 'text',
					}}
				>
					<Controller
						name={valuePath}
						control={control}
						rules={{ min: { value: min, message: minMessage } }}
						render={({ field }) => (
							<InputBase
								{...field}
								type='number'
								placeholder='0'
								value={typeof field.value === 'number' && !Number.isNaN(field.value) ? field.value : ''}
								onChange={e => {
									const raw = e.target.value
									field.onChange(raw === '' ? Number.NaN : Number(raw))
								}}
								inputProps={{ min, inputMode: 'numeric' }}
								sx={{
									width: '100%',
									minWidth: 0,
									fontSize: '0.875rem',
									color: 'text.primary',
									'& input': {
										p: 0,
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
				</Box>

				<Divider orientation='vertical' flexItem sx={{ my: 1 }} />

				<Box
					sx={{
						flex: '1 1 auto',
						minWidth: 0,
						display: 'flex',
						bgcolor: 'action.hover',
						borderTopRightRadius: 8,
						borderBottomRightRadius: 8,
						overflow: 'hidden',
					}}
				>
					<Controller
						name={unitPath}
						control={control}
						render={({ field }) => (
							<Select
								{...field}
								variant='standard'
								disableUnderline
								value={typeof field.value === 'string' ? field.value : 'minutes'}
								onChange={e => field.onChange(e.target.value)}
								sx={{
									height: '100%',
									width: '100%',
									fontSize: '0.875rem',
									color: 'text.primary',
									'& .MuiSelect-select': {
										display: 'flex',
										alignItems: 'center',
										height: '100%',
										py: 0,
										px: 1.25,
									},
									'& .MuiSvgIcon-root': { fontSize: 18 },
								}}
							>
								{UNIT_OPTIONS.map(option => (
									<MenuItem key={option.value} value={option.value}>
										{option.label}
									</MenuItem>
								))}
							</Select>
						)}
					/>
				</Box>
			</Box>
			{helperShown && (
				<FormHelperText error={showError} sx={{ ml: 0 }}>
					{helperShown}
				</FormHelperText>
			)}
		</Box>
	)
}
