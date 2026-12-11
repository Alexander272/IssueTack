import { type FC } from 'react'
import { Box, TextField, Typography } from '@mui/material'
import { InfoIcon } from 'lucide-mui'
import { Controller, useFormContext } from 'react-hook-form'

import { Switch } from '@/components/Switch/Switch'
import { CompositeNumberUnit } from './CompositeNumberUnit'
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
	const { control, register, formState } = useFormContext<PriorityRemindersFormValue>()
	const errors = formState.errors.reminders?.[index]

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

				<Box sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr', sm: '1fr 1fr' }, gap: 2 }}>
					<TextField
						label='Эскалация менеджеру после, дней'
						type='number'
						size='small'
						fullWidth
						error={Boolean(errors?.overdueEscalationAfterDays)}
						helperText={
							errors?.overdueEscalationAfterDays?.message ??
							'Со скольких дней просрочки дополнительно уведомлять менеджера; 0 — со следующего дня'
						}
						{...register(`reminders.${index}.overdueEscalationAfterDays`, {
							valueAsNumber: true,
							min: { value: 0, message: 'Минимум 0' },
							max: { value: 365, message: 'Максимум 365' },
						})}
					/>
					<TextField
						label='Эскалация каждые, дней'
						type='number'
						size='small'
						fullWidth
						error={Boolean(errors?.overdueEscalationDays)}
						helperText={errors?.overdueEscalationDays?.message ?? '0 — эскалация выключена'}
						{...register(`reminders.${index}.overdueEscalationDays`, {
							valueAsNumber: true,
							min: { value: 0, message: 'Минимум 0' },
							max: { value: 30, message: 'Максимум 30' },
						})}
					/>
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
