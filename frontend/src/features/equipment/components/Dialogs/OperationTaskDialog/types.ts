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

export type OperationOption = {
	value: EquipmentOperation
	label: string
	description: string
	Icon: typeof TruckIcon
}

// Варианты автоматических задач: событие, после которого создаётся заявка, или
// срок, к которому она приближается. Порядок совпадает со списком правил.
export const OPERATION_OPTIONS: OperationOption[] = [
	{
		value: 'assign',
		label: 'После выдачи',
		description: 'Сразу после того, как единицу выдали сотруднику',
		Icon: TruckIcon,
	},
	{
		value: 'unassign',
		label: 'После возврата',
		description: 'Сразу после возврата единицы на склад',
		Icon: Undo2Icon,
	},
	{
		value: 'service_life_expiring',
		label: 'Окончание срока эксплуатации',
		description: 'За указанное число дней до даты «Срок эксплуатации до»',
		Icon: ClockIcon,
	},
	{
		value: 'return_due_expiring',
		label: 'Окончание срока возврата по выдаче',
		description: 'За указанное число дней до срока возврата в открытой выдаче',
		Icon: CalendarClockIcon,
	},
]

// isTimeBasedOperation разделяет правила на событийные (выдача/возврат) и
// срочные, у которых настраивается daysBefore.
export const isTimeBasedOperation = (operation: EquipmentOperation): boolean =>
	operation === 'service_life_expiring' || operation === 'return_due_expiring'

export const EMPTY_FORM: IEquipmentOperationTaskDTO = {
	realmId: '',
	name: '',
	operation: 'assign',
	action: 'create_ticket',
	title: '',
	description: '',
	categoryId: '',
	priority: 'medium',
	daysBefore: 30,
	enabled: true,
}
