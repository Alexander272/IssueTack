import { type FC } from 'react'
import { Box, TextField, Typography } from '@mui/material'
import { AlarmClockIcon, BellIcon, EyeIcon, FlameIcon, InfoIcon } from 'lucide-mui'
import { Controller, useFormContext } from 'react-hook-form'

import type { PriorityReminderPriority } from '@/features/realms/types/priorityReminders'
import { Switch } from '@/components/Switch/Switch'
import { CompositeNumberUnit } from './CompositeNumberUnit'
import { NotificationSectionCard } from './NotificationSectionCard'

// Карточка одного приоритета на вкладке «Напоминания»: переключатель в шапке,
// при выключении тело карточки затемняется и теряет фокус (значения формы
// при этом сохраняются), под полями окна — живая сводка текстом.

export type ReminderUnit = 'minutes' | 'hours' | 'days'

export interface ReminderFormValue {
	priority: PriorityReminderPriority
	enabled: boolean
	intervalValue: number
	intervalUnit: ReminderUnit
	beforeValue: number
	beforeUnit: ReminderUnit
	title: string
	configured: boolean
}

export interface PriorityRemindersFormValue {
	reminders: ReminderFormValue[]
}

const PRIORITY_META: Record<
	PriorityReminderPriority,
	{ title: string; subtitle: string; Icon: typeof AlarmClockIcon; color: string }
> = {
	high: {
		title: 'Высокий приоритет',
		subtitle: 'Периодическое напоминание исполнителю по активным заявкам с высоким приоритетом',
		Icon: AlarmClockIcon,
		color: '#f97316',
	},
	urgent: {
		title: 'Критичный приоритет',
		subtitle: 'Периодическое напоминание исполнителю по активным заявкам с критичным приоритетом',
		Icon: FlameIcon,
		color: '#dc2626',
	},
}

type PluralForms = readonly [string, string, string]

// Формы в винительном падеже: нужны и для «каждые 3 часа», и для «начиная за 3 дня».
const UNIT_FORMS: Record<ReminderUnit, PluralForms> = {
	minutes: ['минуту', 'минуты', 'минут'],
	hours: ['час', 'часа', 'часов'],
	days: ['день', 'дня', 'дней'],
}

// Именительный падеж — только для фолбэк-формулировки про окно без интервала.
const WINDOW_FORMS: Record<ReminderUnit, PluralForms> = {
	minutes: ['минута', 'минуты', 'минут'],
	hours: ['час', 'часа', 'часов'],
	days: ['день', 'дня', 'дней'],
}

// pluralIndex: 0 — «1», 1 — «2–4», 2 — всё остальное (правило русской плюрализации).
const pluralIndex = (n: number): number => {
	const abs = Math.abs(Math.round(n)) % 100
	const d = abs % 10
	if (abs > 10 && abs < 20) return 2
	if (d > 1 && d < 5) return 1
	if (d === 1) return 0
	return 2
}

// intervalPhrase: «Каждые 3 часа» / «Каждый 1 час» / «Каждую 1 минуту».
const intervalPhrase = (value: number, unit: ReminderUnit): string | null => {
	if (!Number.isFinite(value) || value <= 0) return null
	const n = Math.round(value)
	const idx = pluralIndex(n)
	const word = idx === 0 ? (unit === 'minutes' ? 'Каждую' : 'Каждый') : 'Каждые'
	return `${word} ${n} ${UNIT_FORMS[unit][idx]}`
}

// windowOnlySummary — фолбэк без интервала: только про окно «начинать за».
const windowOnlySummary = (value: number, unit: ReminderUnit): string => {
	if (!Number.isFinite(value) || value <= 0) {
		return 'Напоминаем независимо от срока. Заявки без срока — всегда.'
	}
	const n = Math.round(value)
	const idx = pluralIndex(n)
	const verb = idx === 0 ? (unit === 'minutes' ? 'осталась' : 'остался') : 'осталось'
	return `Напоминаем, когда до срока ${verb} ${n} ${WINDOW_FORMS[unit][idx]} или меньше. Заявки без срока — всегда.`
}

// summaryText — одна фраза про всё: интервал + окно, например
// «Каждые 3 часа, начиная за 3 дня до срока. Заявки без срока — всегда.»
const summaryText = (
	intervalValue: number,
	intervalUnit: ReminderUnit,
	beforeValue: number,
	beforeUnit: ReminderUnit,
): string => {
	const interval = intervalPhrase(intervalValue, intervalUnit)
	if (!interval) {
		return windowOnlySummary(beforeValue, beforeUnit)
	}
	if (!Number.isFinite(beforeValue) || beforeValue <= 0) {
		return `${interval}, независимо от срока.`
	}
	const before = Math.round(beforeValue)
	return `${interval}, начиная за ${before} ${UNIT_FORMS[beforeUnit][pluralIndex(before)]} до срока. Заявки без срока — всегда.`
}

interface PriorityReminderCardProps {
	index: number
	value: ReminderFormValue
}

export const PriorityReminderCard: FC<PriorityReminderCardProps> = ({ index, value }) => {
	const { control, register, formState } = useFormContext<PriorityRemindersFormValue>()
	const meta = PRIORITY_META[value.priority]
	const errors = formState.errors.reminders?.[index]
	// Счётчик — по кодпоинтам, как серверный лимит (utf8.RuneCount): длина JS-строки
	// на суррогатных парах (эмодзи) завышала бы счёт.
	const titleLength = [...value.title].length
	const titleOverLimit = titleLength > 200

	return (
		<NotificationSectionCard
			title={meta.title}
			subtitle={meta.subtitle}
			icon={meta.Icon}
			iconColor={meta.color}
			sx={{ height: '100%', mb: 0 }}
			actions={
				<Box sx={{ display: 'flex', alignItems: 'center', gap: 1.25, flexShrink: 0 }}>
					<Typography variant='body2' sx={{ fontWeight: 500 }}>
						{value.enabled ? 'Включено' : 'Выключено'}
					</Typography>
					<Controller
						control={control}
						name={`reminders.${index}.enabled`}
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
					opacity: value.enabled ? 1 : 0.45,
					pointerEvents: value.enabled ? 'auto' : 'none',
					transition: 'opacity 0.2s ease',
				}}
			>
				{!value.configured && (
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

				<Box
					sx={{
						display: 'grid',
						gridTemplateColumns: { xs: '1fr', sm: '1fr 1fr' },
						gap: 2,
					}}
				>
					<CompositeNumberUnit
						label='Повторять каждые'
						valuePath={`reminders.${index}.intervalValue`}
						unitPath={`reminders.${index}.intervalUnit`}
						min={1}
						minMessage='Минимум 1'
						helperText='Не чаще чем раз в 5 минут'
						errorMessage={errors?.intervalValue?.message}
					/>
					<CompositeNumberUnit
						label='Начинать за'
						valuePath={`reminders.${index}.beforeValue`}
						unitPath={`reminders.${index}.beforeUnit`}
						min={0}
						minMessage='Минимум 0'
						helperText={value.beforeValue === 0 ? '0 — напоминать независимо от срока' : undefined}
						errorMessage={errors?.beforeValue?.message}
					/>
				</Box>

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
						mb: 1,
					}}
				>
					<BellIcon sx={{ fontSize: 16, color: '#3b82f6', flexShrink: 0 }} />
					<Typography variant='body2'>
						{summaryText(value.intervalValue, value.intervalUnit, value.beforeValue, value.beforeUnit)}
					</Typography>
				</Box>

				<TextField
					label='Заголовок сообщения'
					size='small'
					fullWidth
					error={Boolean(errors?.title)}
					helperText={errors?.title?.message}
					{...register(`reminders.${index}.title`, {
						required: 'Укажите заголовок',
						maxLength: { value: 200, message: 'Не длиннее 200 символов' },
					})}
				/>

				<Box
					sx={{
						bgcolor: '#f8fafc',
						border: '1px solid #e2e8f0',
						borderRadius: '8px',
						px: 1.75,
						py: 1.25,
						display: 'flex',
						flexDirection: 'column',
						gap: 0.5,
					}}
				>
					<Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 1 }}>
						<Box sx={{ display: 'flex', alignItems: 'center', gap: 0.75 }}>
							<EyeIcon sx={{ fontSize: 14, color: '#64748b' }} />
							<Typography variant='caption' sx={{ fontWeight: 600, color: '#64748b' }}>
								Предпросмотр сообщения
							</Typography>
						</Box>
						<Typography
							variant='caption'
							sx={{ color: titleOverLimit ? 'error.main' : '#94a3b8', fontVariantNumeric: 'tabular-nums' }}
						>
							{titleLength}/200
						</Typography>
					</Box>
					{value.title.trim() ? (
						<Typography variant='body2' sx={{ fontWeight: 700, wordBreak: 'break-word' }}>
							{value.title}
						</Typography>
					) : (
						<Typography variant='body2' sx={{ color: '#94a3b8', fontStyle: 'italic' }}>
							Заголовок не задан
						</Typography>
					)}
					<Typography variant='body2'>№12: Тестовая заявка</Typography>
				</Box>
			</Box>
		</NotificationSectionCard>
	)
}
