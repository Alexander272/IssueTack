import { type FC } from 'react'
import { Box, Stack, TextField, Typography } from '@mui/material'
import { AlarmClockIcon, BellIcon, ClockIcon, FlameIcon, InfoIcon, TimerIcon } from 'lucide-mui'
import { Controller, useFormContext } from 'react-hook-form'

import type { OverdueReminderPriority } from '@/features/realms/types/priorityReminders'
import { pluralize } from '@/utils/plural'
import { Switch } from '@/components/Switch/Switch'
import { CompositeNumberUnit } from './CompositeNumberUnit'
import { ReminderTitleField } from './ReminderTitleField'
import { NotificationSectionCard } from '../shared/NotificationSectionCard'
import { escalationSummaryText, overdueCardSummary } from './escalationText'
import type { PriorityRemindersFormValue, ReminderFormValue } from './PriorityReminderCard'

// Карточка просрочки одного приоритета (секция «Просроченные заявки» —
// по две карточки в ряд, как карточки активных напоминаний): свитч секции
// в шапке, интервал повторов, раскрывающийся блок эскалации руководителю
// фразой-конструктором и заголовок DM с редактированием в предпросмотре.

const PRIORITY_META: Record<OverdueReminderPriority, { title: string; Icon: typeof AlarmClockIcon; color: string }> = {
	low: {
		title: 'Низкий приоритет',
		Icon: ClockIcon,
		color: '#6b7280',
	},
	medium: {
		title: 'Средний приоритет',
		Icon: TimerIcon,
		color: '#f59e0b',
	},
	high: {
		title: 'Высокий приоритет',
		Icon: AlarmClockIcon,
		color: '#f97316',
	},
	urgent: {
		title: 'Критичный приоритет',
		Icon: FlameIcon,
		color: '#dc2626',
	},
}

const DAY_FORMS: [string, string, string] = ['день', 'дня', 'дней']

interface OverduePriorityCardProps {
	index: number
	value: ReminderFormValue
}

export const OverduePriorityCard: FC<OverduePriorityCardProps> = ({ index, value }) => {
	const { control, register, setValue, formState } = useFormContext<PriorityRemindersFormValue>()
	const errors = formState.errors.reminders?.[index]
	const meta = PRIORITY_META[value.priority]
	const escalationEnabled = value.overdueEscalationEnabled
	const afterDays = Number.isFinite(value.overdueEscalationAfterDays)
		? Math.round(value.overdueEscalationAfterDays)
		: 0
	const everyDays = Number.isFinite(value.overdueEscalationDays) ? Math.round(value.overdueEscalationDays) : 0

	return (
		<NotificationSectionCard
			title={meta.title}
			icon={meta.Icon}
			iconColor={meta.color}
			sx={{ mb: 0 }}
			actions={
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
			}
		>
			<Box
				sx={{
					p: 3,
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

				<Stack direction={'row'} spacing={1} sx={{ alignItems: 'flex-end' }}>
					<CompositeNumberUnit
						label='Повторять каждые'
						valuePath={`reminders.${index}.overdueIntervalValue`}
						unitPath={`reminders.${index}.overdueIntervalUnit`}
						min={value.overdueIntervalUnit === 'minutes' ? 5 : 1}
						minMessage={value.overdueIntervalUnit === 'minutes' ? 'Минимум 5 минут' : 'Минимум 1'}
						errorMessage={errors?.overdueIntervalValue?.message}
					/>

					<Box
						sx={{
							display: 'flex',
							alignItems: 'center',
							gap: 1,
							bgcolor: '#f8fafc',
							border: '1px solid #e2e8f0',
							borderRadius: '8px',
							px: 1.75,
							py: 1.25,
							flexBasis: '65%',
						}}
					>
						<BellIcon sx={{ fontSize: 16, color: '#3b82f6', flexShrink: 0 }} />
						<Typography variant='body2'>
							{overdueCardSummary(value.overdueIntervalValue, value.overdueIntervalUnit)}
						</Typography>
					</Box>
				</Stack>

				<Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5 }}>
					<Box
						sx={{
							display: 'flex',
							alignItems: escalationEnabled ? 'flex-start' : 'center',
							justifyContent: 'space-between',
							gap: 2,
						}}
					>
						<Box>
							<Typography variant='subtitle2' sx={{ fontWeight: 600 }}>
								Подключать руководителя при долгой просрочке
							</Typography>
							{escalationEnabled && (
								<Typography variant='body2' sx={{ color: '#646a73' }}>
									Отправлять дополнительное напоминание менеджеру, пока заявка просрочена
								</Typography>
							)}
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

					{escalationEnabled && (
						<Box
							sx={{
								bgcolor: '#fafafa',
								border: '1px solid #e5e6eb',
								borderRadius: '8px',
								p: 2,
								display: 'flex',
								flexDirection: 'column',
								gap: 1.5,
							}}
						>
							<Box sx={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: 1.25 }}>
								<Typography variant='body2'>Начинать через</Typography>
								<TextField
									type='number'
									variant='standard'
									sx={{ width: 84, '& .MuiInputBase-input': { textAlign: 'center' } }}
									error={Boolean(errors?.overdueEscalationAfterDays)}
									{...register(`reminders.${index}.overdueEscalationAfterDays`, {
										valueAsNumber: true,
										min: { value: 0, message: 'Минимум 0' },
										max: { value: 365, message: 'Максимум 365' },
									})}
								/>
								<Typography variant='body2'>{pluralize(afterDays, DAY_FORMS)}</Typography>
								<Typography variant='body2'>просрочки и повторять каждые</Typography>
								<TextField
									type='number'
									variant='standard'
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
							{(errors?.overdueEscalationAfterDays?.message ||
								errors?.overdueEscalationDays?.message) && (
								<Typography variant='caption' sx={{ color: 'error.main' }}>
									{errors?.overdueEscalationAfterDays?.message ??
										errors?.overdueEscalationDays?.message}
								</Typography>
							)}
							<Typography variant='body2' sx={{ color: '#374151' }}>
								<Box component='span' sx={{ fontWeight: 600 }}>
									Как это сработает:
								</Box>{' '}
								{escalationSummaryText(true, afterDays, everyDays)}
							</Typography>
						</Box>
					)}
				</Box>

				<ReminderTitleField
					name={`reminders.${index}.overdueTitle`}
					label='Заголовок сообщения'
					errorMessage={errors?.overdueTitle?.message}
				/>
			</Box>
		</NotificationSectionCard>
	)
}
