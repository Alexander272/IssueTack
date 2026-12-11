import { pluralize } from '@/utils/plural'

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
