import {
	CalendarClockIcon,
	ClockIcon,
	TruckIcon,
	Undo2Icon,
} from 'lucide-mui'

import type {
	EquipmentOperation,
	IEquipmentOperationTaskDTO,
} from '../../../types/equipment'

export type OperationTaskDialogProps = {
	open: boolean
	onClose: () => void
	taskId: string | null
}

/** Группа события: случилось (event) или скоро наступит (deadline). */
export type OperationGroup = 'event' | 'deadline'

export const OPERATION_GROUPS: { value: OperationGroup; label: string }[] = [
	{ value: 'event', label: 'После события' },
	{ value: 'deadline', label: 'Перед сроком' },
]

export type OperationOption = {
	value: EquipmentOperation
	group: OperationGroup
	label: string
	description: string
	Icon: typeof TruckIcon
	/** Фраза сводки для событийных («сразу после выдачи …» не требуется — строится из when). */
	when?: string
	/** Подпись поля дней для срочных: «до даты …» / «до срока …». */
	daysLabel?: string
}

// Варианты автоматических задач: событие, после которого создаётся заявка, или
// срок, к которому она приближается. Порядок совпадает со списком правил.
// Карточки в форме работают до ~8 вариантов; дальше выбор стоит заменить на
// двухшаговый (группа -> вариант) или Autocomplete с группировкой — group и
// daysLabel уже в опциях, чтобы переход не требовал переписывания данных.
export const OPERATION_OPTIONS: OperationOption[] = [
	{
		value: 'assign',
		group: 'event',
		label: 'Выдача сотруднику',
		description: 'Сразу после выдачи оборудования',
		when: 'сразу после выдачи оборудования сотруднику',
		Icon: TruckIcon,
	},
	{
		value: 'unassign',
		group: 'event',
		label: 'Возврат на склад',
		description: 'Сразу после возврата оборудования',
		when: 'сразу после возврата оборудования на склад',
		Icon: Undo2Icon,
	},
	{
		value: 'service_life_expiring',
		group: 'deadline',
		label: 'Срок эксплуатации',
		description: 'Заранее до даты «Срок эксплуатации до»',
		daysLabel: 'до даты «Срок эксплуатации до»',
		Icon: ClockIcon,
	},
	{
		value: 'return_due_expiring',
		group: 'deadline',
		label: 'Срок возврата',
		description: 'Заранее до срока возврата по открытой выдаче',
		daysLabel: 'до срока возврата',
		Icon: CalendarClockIcon,
	},
]

// isDeadlineOperation — срочные правила (настраивается daysBefore) по группе опции.
export const isDeadlineOperation = (operation: EquipmentOperation): boolean =>
	OPERATION_OPTIONS.find(option => option.value === operation)?.group === 'deadline'

// Совместимость со старыми импортами (Summary и диалог): то же, что deadline.
export const isTimeBasedOperation = isDeadlineOperation

export const EMPTY_FORM: IEquipmentOperationTaskDTO = {
	realmId: '',
	name: '',
	operation: 'assign',
	action: 'create_ticket',
	title: '',
	description: '',
	categoryId: '',
	priority: '',
	daysBefore: 30,
	dueDays: 0,
	enabled: true,
}
