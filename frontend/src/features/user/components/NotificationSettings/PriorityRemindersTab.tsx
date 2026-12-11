import { type FC, useEffect } from 'react'
import { Box } from '@mui/material'
import { FormProvider, useForm, useWatch } from 'react-hook-form'
import { toast } from 'react-toastify'

import {
	useGetPriorityReminderSettingsQuery,
	useSavePriorityReminderSettingsMutation,
} from '@/features/realms/realmsApiSlice'
import type {
	IPriorityReminderSetting,
	IPriorityReminderSettingsDTO,
} from '@/features/realms/types/priorityReminders'
import { Fallback } from '@/components/Fallback/Fallback'
import { SettingsActions } from '../SettingsActions'
import { PriorityReminderCard, type PriorityRemindersFormValue, type ReminderFormValue, type ReminderUnit } from './PriorityReminderCard'

// Вкладка «Напоминания»: периодические напоминания исполнителю по приоритету
// для текущего реалма (интервал, окно до срока, заголовок DM). Видна только
// начальнику области; бэкенд проверяет право повторно в сервисе. Обе карточки
// стоят в ряд на широком экране и складываются в колонку на узком.

const UNIT_FACTORS: Record<ReminderUnit, number> = { minutes: 1, hours: 60, days: 1440 }

// pickUnit выбирает самую крупную единицу, на которую значение делится нацело
// (0 — часы: нейтральная единица для пустого окна).
const pickUnit = (minutes: number): ReminderUnit => {
	if (minutes !== 0 && minutes % 1440 === 0) return 'days'
	if (minutes % 60 === 0) return 'hours'
	return 'minutes'
}

const toFormValue = (setting: IPriorityReminderSetting): ReminderFormValue => {
	const intervalUnit = pickUnit(setting.intervalMinutes)
	const beforeUnit = pickUnit(setting.beforeMinutes)
	return {
		priority: setting.priority,
		enabled: setting.enabled,
		intervalValue: setting.intervalMinutes / UNIT_FACTORS[intervalUnit],
		intervalUnit,
		beforeValue: setting.beforeMinutes / UNIT_FACTORS[beforeUnit],
		beforeUnit,
		title: setting.title,
		configured: setting.configured,
	}
}

const toFormValues = (settings: IPriorityReminderSetting[]): PriorityRemindersFormValue => ({
	reminders: settings.map(toFormValue),
})

const toPayload = (values: PriorityRemindersFormValue): IPriorityReminderSettingsDTO => ({
	reminders: values.reminders.map(reminder => ({
		priority: reminder.priority,
		enabled: reminder.enabled,
		intervalMinutes: Math.round(reminder.intervalValue * UNIT_FACTORS[reminder.intervalUnit]),
		beforeMinutes: Math.round(reminder.beforeValue * UNIT_FACTORS[reminder.beforeUnit]),
		title: reminder.title.trim(),
		configured: true,
	})),
})

interface PriorityRemindersTabProps {
	realmId: string
	onDirtyChange?: (dirty: boolean) => void
}

export const PriorityRemindersTab: FC<PriorityRemindersTabProps> = ({ realmId, onDirtyChange }) => {
	const { data, isLoading } = useGetPriorityReminderSettingsQuery(realmId)
	const [save, { isLoading: saving }] = useSavePriorityReminderSettingsMutation()

	const methods = useForm<PriorityRemindersFormValue>({ defaultValues: { reminders: [] } })
	const { reset, handleSubmit, formState } = methods
	const reminders = useWatch({ control: methods.control, name: 'reminders' })

	useEffect(() => {
		if (data?.data) {
			reset(toFormValues(data.data))
		}
	}, [data, reset])

	useEffect(() => {
		onDirtyChange?.(formState.isDirty)
	}, [formState.isDirty, onDirtyChange])

	const handleSave = handleSubmit(async values => {
		try {
			const saved = await save({ realmId, dto: toPayload(values) }).unwrap()
			reset(saved.data ? toFormValues(saved.data) : values)
			toast.success('Настройки напоминаний сохранены')
		} catch {
			/* ошибки уже показаны в apiSlice */
		}
	})

	if (isLoading) {
		return <Fallback py={6} />
	}

	return (
		<FormProvider {...methods}>
			<Box component='form' onSubmit={handleSave} noValidate>
				<SettingsActions
					dirty={formState.isDirty}
					saving={saving}
					onReset={() => reset(data?.data ? toFormValues(data.data) : { reminders: [] })}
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
