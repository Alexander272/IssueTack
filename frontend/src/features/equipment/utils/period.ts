import type { IEquipmentTypePeriodicTask } from '../types/equipment'
import { pluralize } from '@/utils/plural'

// periodLabel собирает человекочитаемую подпись периода из годов/месяцев/дней.
// Один вид на все места показа (список шаблонов в настройках и вкладка единицы),
// чтобы «Период» не читался по-разному на соседних экранах.
export const periodLabel = (t: IEquipmentTypePeriodicTask): string => {
	const parts: string[] = []
	if (t.periodYears > 0) parts.push(`${t.periodYears} ${pluralize(t.periodYears, ['год', 'года', 'лет'])}`)
	if (t.periodMonths > 0) parts.push(`${t.periodMonths} ${pluralize(t.periodMonths, ['месяц', 'месяца', 'месяцев'])}`)
	if (t.periodDays > 0) parts.push(`${t.periodDays} ${pluralize(t.periodDays, ['день', 'дня', 'дней'])}`)
	return parts.length > 0 ? parts.join(' ') : 'Без периода'
}

// baseModeLabel — от чего отсчитывается следующий запуск. Пустое/неизвестное
// значение трактуется как plan: так же это делает бэкенд, поэтому старые
// шаблоны читаются единообразно.
export const baseModeLabel = (t: Pick<IEquipmentTypePeriodicTask, 'baseMode'>): string =>
	t.baseMode === 'completion' ? 'от даты выполнения' : 'от планового срока'

// createAheadLabel — насколько заранее создаётся заявка. Пустая строка при 0:
// «за 0 дней» в списке читается как ошибка, а не как «в срок».
export const createAheadLabel = (t: Pick<IEquipmentTypePeriodicTask, 'createAheadDays'>): string => {
	if (t.createAheadDays <= 0) return ''
	return `за ${t.createAheadDays} ${pluralize(t.createAheadDays, ['день', 'дня', 'дней'])} до срока`
}

// scheduleLabel — компактная подпись расписания для списков: база расчёта и,
// если задано, создание заранее.
export const scheduleLabel = (t: IEquipmentTypePeriodicTask): string => {
	const parts = [baseModeLabel(t), createAheadLabel(t)].filter(Boolean)
	return parts.join(', ')
}
