import { type FC } from 'react'
import { Box, TextField, Typography } from '@mui/material'
import { InfoIcon } from 'lucide-mui'
import { Controller, useFormContext } from 'react-hook-form'

import type { OverdueReminderPriority } from '@/features/realms/types/priorityReminders'
import { pluralize } from '@/utils/plural'
import { Switch } from '@/components/Switch/Switch'
import { CompositeNumberUnit } from './CompositeNumberUnit'
import { ReminderTitleField } from './ReminderTitleField'
import { overdueTableSummary } from './escalationText'
import type { PriorityRemindersFormValue, ReminderFormValue } from './PriorityReminderCard'

// Строка таблицы просрочки одного приоритета: свитч секции + имя, композит
// интервала, свитч эскалации руководителю; при включённой эскалации —
// вложенный блок «Начать через / Повторять каждые» с живой сводкой, ниже —
// заголовок сообщения с предпросмотром.

const PRIORITY_NAMES: Record<OverdueReminderPriority, string> = {
	low: 'Низкий',
	medium: 'Средний',
	high: 'Высокий',
	urgent: 'Критичный',
}

const DAY_FORMS: [string, string, string] = ['день', 'дня', 'дней']

interface OverduePriorityRowProps {
	index: number
	value: ReminderFormValue
}

export const OverduePriorityRow: FC<OverduePriorityRowProps> = ({ index, value }) => {
	const { control, register, setValue, formState } = useFormContext<PriorityRemindersFormValue>()
	const errors = formState.errors.reminders?.[index]
	const enabled = value.overdueEnabled
	const escalationEnabled = value.overdueEscalationEnabled
	const afterDays = Number.isFinite(value.overdueEscalationAfterDays)
		? Math.round(value.overdueEscalationAfterDays)
		: 0
	const everyDays = Number.isFinite(value.overdueEscalationDays) ? Math.round(value.overdueEscalationDays) : 0

	const dimSx = {
		opacity: enabled ? 1 : 0.45,
		pointerEvents: enabled ? ('auto' as const) : ('none' as const),
		transition: 'opacity 0.2s ease',
	}

	return (
		<Box sx={{ px: 2.5, py: 2, borderTop: '1px solid #e5e6eb', '&:first-of-type': { borderTop: 0 } }}>
			<Box
				sx={{
					display: 'grid',
					gridTemplateColumns: { xs: '1fr', md: '200px 1fr 190px' },
					gap: 2,
					alignItems: 'center',
				}}
			>
				<Box sx={{ display: 'flex', alignItems: 'center', gap: 1.25 }}>
					<Controller
						control={control}
						name={`reminders.${index}.overdueEnabled`}
						render={({ field }) => <Switch checked={field.value} onChange={(_, v) => field.onChange(v)} />}
					/>
					<Typography variant='body2' sx={{ fontWeight: 600 }}>
						{PRIORITY_NAMES[value.priority]}
					</Typography>
				</Box>

				<Box sx={dimSx}>
					<CompositeNumberUnit
						valuePath={`reminders.${index}.overdueIntervalValue`}
						unitPath={`reminders.${index}.overdueIntervalUnit`}
						min={value.overdueIntervalUnit === 'minutes' ? 5 : 1}
						minMessage={value.overdueIntervalUnit === 'minutes' ? 'Минимум 5 минут' : 'Минимум 1'}
						helperText='Не чаще чем раз в 5 минут'
						errorMessage={errors?.overdueIntervalValue?.message}
					/>
				</Box>

				<Box sx={{ ...dimSx, display: 'flex', alignItems: 'center', gap: 1.25 }}>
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
					<Typography variant='body2' sx={{ fontWeight: 500 }}>
						{escalationEnabled ? 'Подключать' : 'Не подключать'}
					</Typography>
				</Box>
			</Box>

			{enabled && escalationEnabled && (
				<Box
					sx={{
						mt: 2,
						bgcolor: '#fafafa',
						border: '1px solid #e5e6eb',
						borderRadius: '8px',
						p: 2,
						display: 'flex',
						flexDirection: 'column',
						gap: 1.25,
					}}
				>
					<Box sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr', sm: '1fr 1fr' }, gap: 2 }}>
						<Box>
							<Typography variant='body2' sx={{ fontWeight: 500, mb: 0.75 }}>
								Начать через
							</Typography>
							<Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
								<TextField
									type='number'
									size='small'
									sx={{ width: 84, '& .MuiInputBase-input': { textAlign: 'center' } }}
									error={Boolean(errors?.overdueEscalationAfterDays)}
									{...register(`reminders.${index}.overdueEscalationAfterDays`, {
										valueAsNumber: true,
										min: { value: 0, message: 'Минимум 0' },
										max: { value: 365, message: 'Максимум 365' },
									})}
								/>
								<Typography variant='body2'>{pluralize(afterDays, DAY_FORMS)}</Typography>
							</Box>
							<Typography variant='caption' sx={{ color: '#646a73' }}>
								после наступления срока
							</Typography>
						</Box>
						<Box>
							<Typography variant='body2' sx={{ fontWeight: 500, mb: 0.75 }}>
								Повторять каждые
							</Typography>
							<Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
								<TextField
									type='number'
									size='small'
									sx={{ width: 84, '& .MuiInputBase-input': { textAlign: 'center' } }}
									error={Boolean(errors?.overdueEscalationDays)}
									{...register(`reminders.${index}.overdueEscalationDays`, {
										valueAsNumber: true,
										// 0 допустим в форме (выключенная эскалация); ≥1 при включённой проверяет сохранение.
										min: { value: 0, message: 'Минимум 0' },
										max: { value: 30, message: 'Максимум 30' },
									})}
								/>
								<Typography variant='body2'>{pluralize(everyDays, DAY_FORMS)}</Typography>
							</Box>
							{errors?.overdueEscalationDays?.message && (
								<Typography variant='caption' sx={{ color: 'error.main' }}>
									{errors.overdueEscalationDays.message}
								</Typography>
							)}
						</Box>
					</Box>
					<Typography variant='body2' sx={{ color: '#374151' }}>
						{overdueTableSummary(value.overdueIntervalValue, value.overdueIntervalUnit, afterDays, everyDays)}
					</Typography>
				</Box>
			)}

			<Box sx={{ ...dimSx, mt: 2, display: 'flex', flexDirection: 'column', gap: 1.5 }}>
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
				<ReminderTitleField
					name={`reminders.${index}.overdueTitle`}
					label='Заголовок сообщения'
					errorMessage={errors?.overdueTitle?.message}
				/>
			</Box>
		</Box>
	)
}
