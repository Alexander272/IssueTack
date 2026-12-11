import { type FC, useEffect } from 'react'
import { Box } from '@mui/material'
import { FormProvider, useForm, useWatch } from 'react-hook-form'
import { toast } from 'react-toastify'

import {
	useGetOverdueReminderSettingsQuery,
	useGetPriorityReminderSettingsQuery,
	useSaveOverdueReminderSettingsMutation,
	useSavePriorityReminderSettingsMutation,
} from '@/features/realms/realmsApiSlice'
import type {
	IPriorityReminderSetting,
	IPriorityReminderSettingsDTO,
	IOverdueReminderSetting,
	IOverdueReminderSettingsDTO,
	OverdueReminderPriority,
} from '@/features/realms/types/priorityReminders'
import { Fallback } from '@/components/Fallback/Fallback'
import { SettingsActions } from '../SettingsActions'
import { PriorityReminderCard, type PriorityRemindersFormValue, type ReminderFormValue, type ReminderUnit } from './PriorityReminderCard'

// Вкладка «Напоминания»: периодические напоминания по приоритету для текущего
// реалма — активные (high/urgent: интервал, окно, заголовок) и о просрочке
// (все приоритеты: интервал, заголовок). Видна только начальнику области;
// бэкенд проверяет право повторно в сервисе. Карточек четыре — по приоритету
// сверху вниз по строгости; у low/medium только блок просрочки.

const UNIT_FACTORS: Record<ReminderUnit, number> = { minutes: 1, hours: 60, days: 1440 }

// pickUnit выбирает самую крупную единицу, на которую значение делится нацело
// (0 — часы: нейтральная единица для пустого окна).
const pickUnit = (minutes: number): ReminderUnit => {
	if (minutes !== 0 && minutes % 1440 === 0) return 'days'
	if (minutes % 60 === 0) return 'hours'
	return 'minutes'
}

const CARD_ORDER: OverdueReminderPriority[] = ['urgent', 'high', 'medium', 'low']

// Дефолты лестницы просрочки на случай отсутствия строки (зеркало бэкенда).
const OVERDUE_DEFAULT_MINUTES: Record<OverdueReminderPriority, number> = {
	low: 1440,
	medium: 360,
	high: 180,
	urgent: 60,
}

const toFormValue = (
	priority: OverdueReminderPriority,
	active: IPriorityReminderSetting | undefined,
	overdue: IOverdueReminderSetting | undefined,
): ReminderFormValue => {
	const intervalUnit = pickUnit(active?.intervalMinutes ?? 0)
	const beforeUnit = pickUnit(active?.beforeMinutes ?? 0)
	const overdueUnit = pickUnit(overdue?.intervalMinutes ?? OVERDUE_DEFAULT_MINUTES[priority])
	return {
		priority,
		enabled: active?.enabled ?? false,
		intervalValue: (active?.intervalMinutes ?? 0) / UNIT_FACTORS[intervalUnit],
		intervalUnit,
		beforeValue: (active?.beforeMinutes ?? 0) / UNIT_FACTORS[beforeUnit],
		beforeUnit,
		title: active?.title ?? '',
		configured: active?.configured ?? false,
		overdueEnabled: overdue?.enabled ?? true,
		overdueIntervalValue:
			(overdue?.intervalMinutes ?? OVERDUE_DEFAULT_MINUTES[priority]) / UNIT_FACTORS[overdueUnit],
		overdueIntervalUnit: overdueUnit,
		overdueTitle: overdue?.title ?? 'Напоминание о просроченной задаче',
		overdueConfigured: overdue?.configured ?? false,
	}
}

const buildFormValues = (
	active: IPriorityReminderSetting[] | undefined,
	overdue: IOverdueReminderSetting[] | undefined,
): PriorityRemindersFormValue => {
	const activeByPriority = new Map(
		(active ?? []).map(setting => [setting.priority as OverdueReminderPriority, setting]),
	)
	const overdueByPriority = new Map((overdue ?? []).map(setting => [setting.priority, setting]))
	return {
		reminders: CARD_ORDER.map(priority =>
			toFormValue(priority, activeByPriority.get(priority), overdueByPriority.get(priority)),
		),
	}
}

const toActivePayload = (values: PriorityRemindersFormValue): IPriorityReminderSettingsDTO => ({
	reminders: values.reminders
		.filter(reminder => reminder.priority === 'high' || reminder.priority === 'urgent')
		.map(reminder => ({
			priority: reminder.priority as IPriorityReminderSetting['priority'],
			enabled: reminder.enabled,
			intervalMinutes: Math.round(reminder.intervalValue * UNIT_FACTORS[reminder.intervalUnit]),
			beforeMinutes: Math.round(reminder.beforeValue * UNIT_FACTORS[reminder.beforeUnit]),
			title: reminder.title.trim(),
			configured: true,
		})),
})

const toOverduePayload = (values: PriorityRemindersFormValue): IOverdueReminderSettingsDTO => ({
	reminders: values.reminders.map(reminder => ({
		priority: reminder.priority,
		enabled: reminder.overdueEnabled,
		intervalMinutes: Math.round(reminder.overdueIntervalValue * UNIT_FACTORS[reminder.overdueIntervalUnit]),
		title: reminder.overdueTitle.trim(),
		configured: true,
	})),
})

interface PriorityRemindersTabProps {
	realmId: string
	onDirtyChange?: (dirty: boolean) => void
}

export const PriorityRemindersTab: FC<PriorityRemindersTabProps> = ({ realmId, onDirtyChange }) => {
	const { data: activeData, isLoading: activeLoading } = useGetPriorityReminderSettingsQuery(realmId)
	const { data: overdueData, isLoading: overdueLoading } = useGetOverdueReminderSettingsQuery(realmId)
	const [saveActive, { isLoading: savingActive }] = useSavePriorityReminderSettingsMutation()
	const [saveOverdue, { isLoading: savingOverdue }] = useSaveOverdueReminderSettingsMutation()

	const methods = useForm<PriorityRemindersFormValue>({ defaultValues: { reminders: [] } })
	const { reset, handleSubmit, formState } = methods
	const reminders = useWatch({ control: methods.control, name: 'reminders' })

	useEffect(() => {
		if (activeData?.data && overdueData?.data) {
			reset(buildFormValues(activeData.data, overdueData.data))
		}
	}, [activeData, overdueData, reset])

	useEffect(() => {
		onDirtyChange?.(formState.isDirty)
	}, [formState.isDirty, onDirtyChange])

	const handleSave = handleSubmit(async values => {
		try {
			// Два PUT подряд: активные, затем просроченные. При сбое второго
			// первый уже сохранён — форма остаётся грязной, повтор идемпотентен.
			const savedActive = await saveActive({ realmId, dto: toActivePayload(values) }).unwrap()
			const savedOverdue = await saveOverdue({ realmId, dto: toOverduePayload(values) }).unwrap()
			reset(
				savedActive.data && savedOverdue.data
					? buildFormValues(savedActive.data, savedOverdue.data)
					: values,
			)
			toast.success('Настройки напоминаний сохранены')
		} catch {
			/* ошибки уже показаны в apiSlice */
		}
	})

	if (activeLoading || overdueLoading) {
		return <Fallback py={6} />
	}

	return (
		<FormProvider {...methods}>
			<Box component='form' onSubmit={handleSave} noValidate>
				<SettingsActions
					dirty={formState.isDirty}
					saving={savingActive || savingOverdue}
					onReset={() => reset(buildFormValues(activeData?.data, overdueData?.data))}
				/>
				<Box
					sx={{
						display: 'grid',
						gridTemplateColumns: { xs: '1fr', lg: '1fr 1fr' },
						gap: 3,
						alignItems: 'stretch',
					}}
				>
					{(reminders ?? []).map((reminder, index) => (
						<PriorityReminderCard key={reminder.priority} index={index} value={reminder} />
					))}
				</Box>
			</Box>
		</FormProvider>
	)
}
