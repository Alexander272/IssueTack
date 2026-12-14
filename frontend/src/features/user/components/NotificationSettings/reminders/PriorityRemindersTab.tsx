import { type FC, useEffect, useState } from 'react'
import { Box, Typography } from '@mui/material'
import { FormProvider, useForm, useWatch } from 'react-hook-form'
import { toast } from 'react-toastify'

import { useGetReminderSettingsQuery, useSaveReminderSettingsMutation } from '@/features/realms/realmsApiSlice'
import type {
	IPriorityReminderSetting,
	IPriorityReminderSettingsDTO,
	IOverdueReminderSetting,
	IOverdueReminderSettingsDTO,
	OverdueReminderPriority,
} from '@/features/realms/types/priorityReminders'
import { Fallback } from '@/components/Fallback/Fallback'
import { SettingsActions } from '../../SettingsActions'
import { OverduePriorityCard } from './OverduePriorityCard'
import {
	PriorityReminderCard,
	type PriorityRemindersFormValue,
	type ReminderFormValue,
	type ReminderUnit,
} from './PriorityReminderCard'
import { LicenseExpirySettings } from './LicenseExpirySettings'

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

const OVERDUE_ESCALATION_AFTER_DEFAULTS: Record<OverdueReminderPriority, number> = {
	low: 30,
	medium: 30,
	high: 14,
	urgent: 7,
}

// Эскалация по умолчанию выключена (зеркало бэкенда): менеджеры с opt-in
// overdue не начнут получать эскалации после выкатки без явного включения.
const OVERDUE_ESCALATION_DEFAULT_DAYS = 0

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
		overdueEscalationAfterDays: overdue?.escalationAfterDays ?? OVERDUE_ESCALATION_AFTER_DEFAULTS[priority],
		overdueEscalationDays: overdue?.escalationDays ?? OVERDUE_ESCALATION_DEFAULT_DAYS,
		overdueEscalationEnabled: (overdue?.escalationDays ?? OVERDUE_ESCALATION_DEFAULT_DAYS) > 0,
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
		escalationAfterDays: Math.round(reminder.overdueEscalationAfterDays),
		// Выключенная эскалация кодируется нулём; включённая — валидируется на сохранении.
		escalationDays: reminder.overdueEscalationEnabled ? Math.round(reminder.overdueEscalationDays) : 0,
		configured: true,
	})),
})

interface PriorityRemindersTabProps {
	realmId: string
	onDirtyChange?: (dirty: boolean) => void
}

export const PriorityRemindersTab: FC<PriorityRemindersTabProps> = ({ realmId, onDirtyChange }) => {
	// Один комбинированный запрос/сохранение на обе группы настроек:
	// нет состояния «активные сохранились, просроченные нет».
	const { data, isLoading } = useGetReminderSettingsQuery(realmId)
	const [save, { isLoading: saving }] = useSaveReminderSettingsMutation()

	const methods = useForm<PriorityRemindersFormValue>({ defaultValues: { reminders: [] } })
	const { reset, handleSubmit, formState } = methods
	const reminders = useWatch({ control: methods.control, name: 'reminders' })

	useEffect(() => {
		if (data?.data) {
			reset(buildFormValues(data.data.reminders, data.data.overdueReminders))
		}
	}, [data, reset])

	// Грязное состояние секции лицензий объединяется с основной формой:
	// страница уведомлений по этому флагу предупреждает о несохранённых правках.
	const [licenseDirty, setLicenseDirty] = useState(false)
	useEffect(() => {
		onDirtyChange?.(formState.isDirty || licenseDirty)
	}, [formState.isDirty, licenseDirty, onDirtyChange])

	const handleSave = handleSubmit(async values => {
		const dto = {
			reminders: toActivePayload(values).reminders,
			overdueReminders: toOverduePayload(values).reminders,
		}
		// Клиентская проверка до запроса: RHF-минимум задан в единицах поля, а сервер
		// требует минуты ≥ 5; пустой инпут даёт NaN, который правила RHF не ловят.
		const all = [...dto.reminders, ...dto.overdueReminders]
		if (all.some(r => !Number.isFinite(r.intervalMinutes) || r.intervalMinutes < 5 || r.intervalMinutes > 10080)) {
			toast.error('Интервал напоминаний должен быть от 5 минут до 7 дней')
			return
		}
		if (all.some(r => !r.title)) {
			toast.error('Заголовок напоминания не может быть пустым')
			return
		}
		if (
			values.reminders.some(
				r =>
					r.overdueEscalationEnabled &&
					(!Number.isFinite(r.overdueEscalationAfterDays) ||
						r.overdueEscalationAfterDays < 0 ||
						r.overdueEscalationAfterDays > 365 ||
						!Number.isFinite(r.overdueEscalationDays) ||
						r.overdueEscalationDays < 1 ||
						r.overdueEscalationDays > 30),
			)
		) {
			toast.error('Эскалация: порог от 0 до 365 дней, периодичность — от 0 до 30 дней')
			return
		}
		try {
			const saved = await save({ realmId, dto }).unwrap()
			reset(saved.data ? buildFormValues(saved.data.reminders, saved.data.overdueReminders) : values)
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
					onReset={() => reset(buildFormValues(data?.data?.reminders, data?.data?.overdueReminders))}
				/>
				<Typography variant='h6' sx={{ fontWeight: 600 }}>
					До срока
				</Typography>
				<Typography variant='body2' sx={{ color: '#646a73', mb: 2 }}>
					Напоминаем исполнителю по активным заявкам, пока срок ещё не наступил.
				</Typography>
				<Box
					sx={{
						display: 'grid',
						gridTemplateColumns: { xs: '1fr', lg: '1fr 1fr' },
						gap: 2,
						alignItems: 'flex-start',
					}}
				>
					{(reminders ?? []).map((reminder, index) =>
						reminder.priority === 'high' || reminder.priority === 'urgent' ? (
							<PriorityReminderCard key={reminder.priority} index={index} value={reminder} />
						) : null,
					)}
				</Box>

				<Typography variant='h6' sx={{ fontWeight: 600, mt: 4 }}>
					Просроченные заявки
				</Typography>
				<Typography variant='body2' sx={{ color: '#646a73', mb: 2 }}>
					Напоминаем после срока. При долгой просрочке можно подключить руководителя.
				</Typography>
				<Box
					sx={{
						display: 'grid',
						gridTemplateColumns: { xs: '1fr', lg: '1fr 1fr' },
						gap: 2,
						alignItems: 'flex-start',
					}}
				>
					{(reminders ?? []).map((reminder, index) => (
						<OverduePriorityCard key={reminder.priority} index={index} value={reminder} />
					))}
				</Box>

				<Typography variant='h6' sx={{ fontWeight: 600, mt: 4 }}>
					Лицензии
				</Typography>
				<Typography variant='body2' sx={{ color: '#646a73', mb: 2 }}>
					Автоматическая задача на продление лицензии вместо напоминания сообщением: её видно в
					очереди заявок, у неё есть исполнитель и срок.
				</Typography>
				<LicenseExpirySettings realmId={realmId} onDirtyChange={setLicenseDirty} />
			</Box>
		</FormProvider>
	)
}
