import type { ElementType } from 'react'
import {
	AlertTriangleIcon,
	ArchiveRestoreIcon,
	Grid2x2PlusIcon,
	Grid2x2XIcon,
	MapPinIcon,
	PackageMinusIcon,
	PackagePlusIcon,
	PencilIcon,
	PlusIcon,
	RefreshCwIcon,
	Trash2Icon,
	Undo2Icon,
	UserPlusIcon,
	WrenchIcon,
} from 'lucide-mui'

import type { EquipmentEventType } from '../../../types/equipment'

export type Group = 'composition' | 'status' | 'transfer'

// Семантические цвета ленты: один источник и для иконок событий, и для чипов.
export const COLOR = {
	holder: '#16a34a',
	place: '#2563eb',
	component: '#7c3aed',
	danger: '#dc2626',
	warn: '#ca8a04',
	status: '#ea580c',
	muted: '#94a3b8',
	neutral: '#6b7280',
} as const

// Тексты действий: события и легаси-строки выдач/состава говорят об одном и том
// же факте, поэтому формулировки держатся здесь, а не в каждом билдере.
export const ACTION = {
	created: 'Добавлено оборудование',
	updated: 'Изменено',
	assigned: 'Выдано',
	unassigned: 'Возвращено на склад',
	placed: 'Размещено',
	moved: 'Перемещено',
	statusChanged: 'Изменён статус',
	repaired: 'Отправлено в ремонт',
	writtenOff: 'Списано',
	defective: 'Обнаружен дефект',
	stockIn: 'Приход',
	stockOut: 'Списание количества',
	stockAdjust: 'Корректировка остатка',
	componentIn: 'Компонент добавлен в комплект',
	componentOut: 'Компонент исключён из комплекта',
	componentReplace: 'Компонент заменён',
} as const

// Value — одно из значений строки «было → стало»: подпись и цвет чипа.
export type Value = { label: string; color: string }

export type Entry = {
	id: string
	date: string
	Icon: ElementType
	color: string
	group: Group
	// actor — «Фамилия Имя» того, кто совершил действие: пусто, если неизвестен.
	actor?: string
	action: string
	from?: Value
	to?: Value
	note?: string
	// primary — главная цифра события с подписью рядом (движения количества).
	// Обычные события показывают пару from → to, здесь же стрелка не нужна:
	// направление очевидно из действия, а причина относится к величине операции.
	primary?: { value: Value; comment?: string }
}

export const GROUPS: { value: Group | 'all'; label: string }[] = [
	{ value: 'all', label: 'Все события' },
	{ value: 'composition', label: 'Состав' },
	{ value: 'status', label: 'Статус' },
	{ value: 'transfer', label: 'Перемещения' },
]

export const EVENT_META: Record<EquipmentEventType, { Icon: ElementType; color: string; group: Group }> = {
	created: { Icon: PlusIcon, color: COLOR.place, group: 'status' },
	updated: { Icon: PencilIcon, color: COLOR.neutral, group: 'status' },
	assigned: { Icon: UserPlusIcon, color: COLOR.holder, group: 'transfer' },
	unassigned: { Icon: ArchiveRestoreIcon, color: COLOR.place, group: 'transfer' },
	moved: { Icon: MapPinIcon, color: COLOR.place, group: 'transfer' },
	status_changed: { Icon: RefreshCwIcon, color: COLOR.status, group: 'status' },
	component_added: { Icon: Grid2x2PlusIcon, color: COLOR.component, group: 'composition' },
	component_removed: { Icon: Grid2x2XIcon, color: COLOR.danger, group: 'composition' },
	component_replaced: { Icon: Undo2Icon, color: COLOR.component, group: 'composition' },
	repaired: { Icon: WrenchIcon, color: COLOR.status, group: 'status' },
	written_off: { Icon: Trash2Icon, color: COLOR.danger, group: 'status' },
	defective: { Icon: AlertTriangleIcon, color: COLOR.warn, group: 'status' },
	stock_received: { Icon: PackagePlusIcon, color: COLOR.holder, group: 'status' },
	stock_written_off: { Icon: PackageMinusIcon, color: COLOR.danger, group: 'status' },
	stock_adjusted: { Icon: RefreshCwIcon, color: COLOR.warn, group: 'status' },
}
