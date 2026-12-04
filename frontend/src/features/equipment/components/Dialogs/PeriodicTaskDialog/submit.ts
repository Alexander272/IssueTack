import type { IEquipmentTypePeriodicTaskDTO } from '../../../types/equipment'
import { minPeriodDays } from './types'

// Нормализует числовые поля формы: пустая строка/NaN/отрицательные значения
// превращаются в 0, baseMode по умолчанию — «от планового срока».
export const buildPayload = (data: IEquipmentTypePeriodicTaskDTO): IEquipmentTypePeriodicTaskDTO => ({
	...data,
	periodYears: Math.max(0, Number(data.periodYears) || 0),
	periodMonths: Math.max(0, Number(data.periodMonths) || 0),
	periodDays: Math.max(0, Number(data.periodDays) || 0),
	createAheadDays: Math.max(0, Number(data.createAheadDays) || 0),
	baseMode: data.baseMode ?? 'plan',
})

// Локальные проверки: бэкенд отвечает на них общей ошибкой «Данные не валидны»,
// а причина должна быть видна здесь. Возвращает текст ошибки или null.
export const validatePayload = (payload: IEquipmentTypePeriodicTaskDTO): string | null => {
	const periodDaysMin = minPeriodDays(payload.periodYears, payload.periodMonths, payload.periodDays)

	if (periodDaysMin <= 0) {
		return 'Укажите период: хотя бы одно из полей — годы, месяцы или дни'
	}
	if (payload.createAheadDays >= periodDaysMin) {
		return `Аванс должен быть меньше периода: не больше ${periodDaysMin - 1} дн.`
	}

	return null
}
