import type { IEquipmentOperationTaskDTO } from '../../../types/equipment'
import { isTimeBasedOperation } from './types'

// Нормализует поля формы: пустые строки заголовка/описания уходят как undefined
// (сервер подставит стандартный текст), а daysBefore имеет смысл только у
// срочных правил — у событийных он обнуляется.
export const buildPayload = (data: IEquipmentOperationTaskDTO): IEquipmentOperationTaskDTO => ({
	...data,
	action: 'create_ticket',
	title: data.title?.trim() || undefined,
	description: data.description?.trim() || undefined,
	daysBefore: isTimeBasedOperation(data.operation) ? Math.max(0, Math.trunc(Number(data.daysBefore) || 0)) : 0,
})

// Локальные проверки: бэкенд отвечает на них общей ошибкой «Данные не валидны»,
// а причина должна быть видна здесь. Возвращает текст ошибки или null.
export const validatePayload = (payload: IEquipmentOperationTaskDTO): string | null => {
	if (!payload.name?.trim()) {
		return 'Укажите название правила'
	}
	if (isTimeBasedOperation(payload.operation)) {
		const days = Number(payload.daysBefore)
		if (!Number.isFinite(days) || days < 0) {
			return 'Укажите, за сколько дней создавать заявку'
		}
	}

	return null
}
