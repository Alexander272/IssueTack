import { type FC } from 'react'
import { Box, TextField, Typography } from '@mui/material'
import { InfoIcon } from 'lucide-mui'
import { Controller, useFormContext } from 'react-hook-form'

import { Switch } from '@/components/Switch/Switch'
import { CompositeNumberUnit } from './CompositeNumberUnit'
import { pluralize } from '@/utils/plural'

import { escalationSummaryText } from './escalationText'
import { ReminderTitleField } from './ReminderTitleField'
import type { PriorityRemindersFormValue, ReminderFormValue } from './PriorityReminderCard'

// Блок «Просроченные заявки» внутри карточки приоритета: свитч, интервал
// повторных напоминаний и заголовок DM. При выключении тело секции
// затемняется (значения формы сохраняются).

interface OverdueReminderSectionProps {
	index: number
	value: ReminderFormValue
}

export const OverdueReminderSection: FC<OverdueReminderSectionProps> = ({ index, value }) => {
	const { control, register, setValue, formState } = useFormContext<PriorityRemindersFormValue>()
	const errors = formState.errors.reminders?.[index]

	// Включённость эскалации — отдельное булево поле формы, а не «периодичность > 0»:
	// иначе пустое поле при вводе (NaN) и 0 при выключении выглядели бы одинаково
	// и RHF рисовал «Минимум 1» под затемнённым конструктором.
	const escalationEnabled = value.overdueEscalationEnabled
	const afterDays = Number.isFinite(value.overdueEscalationAfterDays)
		? Math.round(value.overdueEscalationAfterDays)
		: 0
	const everyDays = Number.isFinite(value.overdueEscalationDays) ? Math.round(value.overdueEscalationDays) : 0

	const inlineInputSx = {
		width: 76,
		'& .MuiInputBase-input': { textAlign: 'center', py: 0.75 },
	}

	return (
		<Box sx={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
			<Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 2 }}>
				<Typography variant='subtitle2' sx={{ fontWeight: 600 }}>
					Просроченные заявки
				</Typography>
				<Box sx={{ display: 'flex', alignItems: 'center', gap: 1.25, flexShrink: 0 }}>
					<Typography variant='body2' sx={{ fontWeight: 500 }}>
						{value.overdueEnabled ? 'Включено' : 'Выключено'}
					</Typography>
					<Controller
						control={control}
						name={`reminders.${index}.overdueEnabled`}
						render={({ field }) => <Switch checked={field.value} onChange={(_, v) => field.onChange(v)} />}
					/>
				</Box>
			</Box>

			<Box
				sx={{
					display: 'flex',
					flexDirection: 'column',
					gap: 2,
					opacity: value.overdueEnabled ? 1 : 0.45,
					pointerEvents: value.overdueEnabled ? 'auto' : 'none',
					transition: 'opacity 0.2s ease',
				}}
			>
				{!value.overdueConfigured && (
					<Box
						sx={{
							display: 'inline-flex',
							alignItems: 'center',
							gap: 0.75,
							alignSelf: 'flex-start',
							bgcolor: '#f1f5f9',
							color: '#475569',
							borderRadius: '6px',
							px: 1.25,
							py: 0.5,
							fontSize: 12,
						}}
					>
						<InfoIcon sx={{ fontSize: 14 }} />
						Сейчас действуют значения из конфига — сохраните, чтобы задать свои для этой области
					</Box>
				)}

				<CompositeNumberUnit
					label='Повторять каждые'
					valuePath={`reminders.${index}.overdueIntervalValue`}
					unitPath={`reminders.${index}.overdueIntervalUnit`}
					min={value.overdueIntervalUnit === 'minutes' ? 5 : 1}
					minMessage={value.overdueIntervalUnit === 'minutes' ? 'Минимум 5 минут' : 'Минимум 1'}
					helperText='Не чаще чем раз в 5 минут'
					errorMessage={errors?.overdueIntervalValue?.message}
				/>

				<Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5 }}>
					<Box sx={{ display: 'flex', alignItems: 'flex-start', justifyContent: 'space-between', gap: 2 }}>
						<Box>
							<Typography variant='subtitle2' sx={{ fontWeight: 600 }}>
								Подключать руководителя при долгой просрочке
							</Typography>
							<Typography variant='body2' sx={{ color: '#646a73' }}>
								Отправлять дополнительное напоминание менеджеру, пока заявка просрочена
							</Typography>
						</Box>
						<Box sx={{ display: 'flex', alignItems: 'center', gap: 1.25, flexShrink: 0 }}>
							<Typography variant='body2' sx={{ fontWeight: 500 }}>
								{escalationEnabled ? 'Включено' : 'Выключено'}
							</Typography>
							<Controller
								control={control}
								name={`reminders.${index}.overdueEscalationEnabled`}
								render={({ field }) => (
									<Switch
										checked={field.value}
										onChange={(_, v) => {
											field.onChange(v)
											if (v && !(value.overdueEscalationDays >= 1)) {
												setValue(`reminders.${index}.overdueEscalationDays`, 2, {
													shouldDirty: true,
													shouldValidate: true,
												})
											}
										}}
									/>
								)}
							/>
						</Box>
					</Box>

					<Box
						sx={{
							display: 'flex',
							flexWrap: 'wrap',
							alignItems: 'center',
							gap: 1.25,
							bgcolor: escalationEnabled ? '#fafafa' : '#f5f5f5',
							border: '1px solid #e5e6eb',
							borderRadius: '8px',
							px: 2,
							py: 1.75,
							opacity: escalationEnabled ? 1 : 0.5,
							pointerEvents: escalationEnabled ? 'auto' : 'none',
							transition: 'opacity 0.2s ease',
						}}
					>
						<Typography variant='body2'>Начинать через</Typography>
						<TextField
							type='number'
							size='small'
							sx={inlineInputSx}
							error={Boolean(errors?.overdueEscalationAfterDays)}
							{...register(`reminders.${index}.overdueEscalationAfterDays`, {
								valueAsNumber: true,
								min: { value: 0, message: 'Минимум 0' },
								max: { value: 365, message: 'Максимум 365' },
							})}
						/>
						<Typography variant='body2'>{pluralize(afterDays, ['день', 'дня', 'дней'])}</Typography>
						<Typography variant='body2'>просрочки и повторять каждые</Typography>
						<TextField
							type='number'
							size='small'
							sx={inlineInputSx}
							error={Boolean(errors?.overdueEscalationDays)}
							{...register(`reminders.${index}.overdueEscalationDays`, {
								valueAsNumber: true,
								// 0 допустим в форме (выключенная эскалация); диапазон ≥1 при включённой проверяет сохранение.
								min: { value: 0, message: 'Минимум 0' },
								max: { value: 30, message: 'Максимум 30' },
							})}
						/>
						<Typography variant='body2'>{pluralize(everyDays, ['день', 'дня', 'дней'])}</Typography>
					</Box>
					{(errors?.overdueEscalationAfterDays?.message || errors?.overdueEscalationDays?.message) && (
						<Typography variant='caption' sx={{ color: 'error.main' }}>
							{errors?.overdueEscalationAfterDays?.message ?? errors?.overdueEscalationDays?.message}
						</Typography>
					)}

					<Box
						sx={{
							display: 'flex',
							gap: 1.25,
							alignItems: 'flex-start',
							borderRadius: '8px',
							px: 2,
							py: 1.5,
							bgcolor: escalationEnabled ? '#f0f7ff' : '#f7f8fa',
							border: escalationEnabled ? '1px solid #bae0ff' : '1px solid #e5e6eb',
							color: escalationEnabled ? '#1f2329' : '#646a73',
						}}
					>
						<InfoIcon sx={{ fontSize: 16, mt: 0.25, flexShrink: 0, color: escalationEnabled ? '#1976d2' : '#9ca3af' }} />
						<Typography variant='body2'>
							<Box component='span' sx={{ fontWeight: 600 }}>
								Как это сработает:
							</Box>{' '}
							{escalationSummaryText(escalationEnabled, afterDays, everyDays)}
						</Typography>
					</Box>
				</Box>

				<ReminderTitleField
					name={`reminders.${index}.overdueTitle`}
					label='Заголовок сообщения'
					errorMessage={errors?.overdueTitle?.message}
				/>
			</Box>
		</Box>
	)
}
