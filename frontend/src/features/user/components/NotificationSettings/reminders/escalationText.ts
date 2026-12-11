import { pluralize } from '@/utils/plural'

type ReminderUnitLike = 'minutes' | 'hours' | 'days'

const UNIT_MINUTES: Record<ReminderUnitLike, number> = { minutes: 1, hours: 60, days: 1440 }

// minutesBelowMinimum — значение композита в минутах меньше серверного минимума повторов (5):
// подсказка об этом показывается только в этом состоянии, в норме поле без помощника.
export const minutesBelowMinimum = (value: number, unit: ReminderUnitLike, minDisplay: number): boolean =>
	minDisplay > 0 && Number.isFinite(value) && value * UNIT_MINUTES[unit] < 5

const ACCUSATIVE_FORMS: Record<ReminderUnitLike, [string, string, string]> = {
	minutes: ['минуту', 'минуты', 'минут'],
	hours: ['час', 'часа', 'часов'],
	days: ['день', 'дня', 'дней'],
}

// everyPhrase: «каждые 3 часа» / «каждый час» / «каждую минуту».
export const everyPhrase = (value: number, unit: ReminderUnitLike): string => {
	if (value === 1) {
		return unit === 'minutes' ? 'каждую минуту' : unit === 'hours' ? 'каждый час' : 'каждый день'
	}
	return `каждые ${value} ${pluralize(value, ACCUSATIVE_FORMS[unit])}`
}

// overdueTableSummary — строка-подсказка развёрнутой эскалации в таблице просрочки.
export const overdueTableSummary = (
	intervalValue: number,
	intervalUnit: ReminderUnitLike,
	afterDays: number,
	everyDays: number,
): string => {
	const executor = `Исполнитель получает напоминание ${everyPhrase(intervalValue, intervalUnit)}.`
	if (afterDays <= 0) {
		return `${executor} Руководитель начнёт получать напоминания ${everyPhrase(everyDays, 'days')} сразу после наступления просрочки.`
	}
	return `${executor} Если заявка просрочена ${afterDays} ${pluralize(afterDays, ['день', 'дня', 'дней'])}, руководитель начнёт получать напоминания ${everyPhrase(everyDays, 'days')}.`
}

// overdueCardSummary — сводка у интервала карточки просрочки: только про
// исполнителя («Исполнитель получает напоминание каждый час»). Про руководителя
// не повторяем — это ниже в блоке эскалации; плашка от свитча не меняет высоту.
export const overdueCardSummary = (intervalValue: number, intervalUnit: ReminderUnitLike): string =>
	`Исполнитель получает напоминание ${everyPhrase(intervalValue, intervalUnit)}.`

// escalationSummaryText — живое пояснение эскалации менеджеру простыми словами.
// enabled=false (периодичность выключена свитчем) и порог 0 различаются:
// «выключено» — менеджер не получает ничего, порог 0 — эскалация с 1-го дня.
export const escalationSummaryText = (enabled: boolean, afterDays: number, everyDays: number): string => {
	if (!enabled) {
		return 'руководитель не получает уведомлений по этому приоритету — напоминания приходят только исполнителю.'
	}
	const repeatPhrase =
		everyDays === 1 ? 'каждый день' : `каждые ${everyDays} ${pluralize(everyDays, ['день', 'дня', 'дней'])}`
	if (afterDays <= 0) {
		return `руководитель получит сообщение сразу (в 1-й день просрочки) и будет получать его ${repeatPhrase}, пока задачу не закроют.`
	}
	return `первые ${afterDays} ${pluralize(afterDays, ['день', 'дня', 'дней'])} просрочки напоминания получает только исполнитель. На ${afterDays + 1}-й день сообщение уйдёт руководителю и будет повторяться ${repeatPhrase}.`
}
