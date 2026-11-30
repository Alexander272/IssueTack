import { ArchiveRestoreIcon, PackageMinusIcon, PlusIcon, UserPlusIcon } from 'lucide-mui'

import type { EquipmentEventType, IEquipmentEvent, IEquipmentAssignment, IKitComposition } from '../../../types/equipment'
import { ACTION, COLOR, type Entry } from './historyTypes'
import { actorUnlessSame, dueNote, joinText, placeLabel, type RowsById } from './historyValues'

export type HistoryCtx = {
	rowsById: RowsById
	openedBy: Map<string, IEquipmentEvent>
	closedBy: Map<string, IEquipmentEvent>
	covered: (type: EquipmentEventType, date: string, componentId?: string | null) => boolean
}

export const fromAssignment = (a: IEquipmentAssignment, { openedBy, closedBy }: HistoryCtx): Entry[] => {
	const list: Entry[] = []
	// Начало периода строки журнал уже показал (событие открыло её) —
	// отдельной записью не рисуем. Сюда попадают только выдачи, сделанные
	// до появления журнала: их операций в журнале нет вовсе.
	if (openedBy.has(a.id)) return list

	const holder = a.holderFullName || a.holderName
	const place = placeLabel(a.siteName, a.locationName)
	const due = dueNote(a)
	if (holder) {
		list.push({
			id: `assign-${a.id}`,
			date: a.assignedAt,
			Icon: UserPlusIcon,
			color: COLOR.holder,
			group: 'transfer',
			actor: actorUnlessSame(a.assignedByName || undefined, holder),
			action: ACTION.assigned,
			to: { label: holder, color: COLOR.holder },
			note: joinText([place, due, a.comment]),
		})
	} else if (place) {
		// Строка без держателя — единица стоит на площадке: это либо возврат
		// на склад, либо размещение без закрепления. Вид операции неизвестен,
		// поэтому нейтральное «Размещено».
		list.push({
			id: `place-${a.id}`,
			date: a.assignedAt,
			Icon: ArchiveRestoreIcon,
			color: COLOR.place,
			group: 'transfer',
			actor: a.assignedByName || undefined,
			action: ACTION.placed,
			to: { label: place, color: COLOR.place },
			note: a.comment || undefined,
		})
	}
	// Конец периода: если закрытие уже показал журнал (возврат или
	// переоформление выдачи), отдельную запись «Возвращено на склад» рисуем
	// только когда закрытия в журнале нет вовсе.
	if (a.unassignedAt && !closedBy.has(a.id)) {
		list.push({
			id: `unassign-${a.id}`,
			date: a.unassignedAt,
			Icon: ArchiveRestoreIcon,
			color: COLOR.place,
			group: 'transfer',
			action: ACTION.unassigned,
			note: a.comment || undefined,
		})
	}
	return list
}

export const fromComposition = (c: IKitComposition, { covered }: HistoryCtx): Entry[] => {
	const list: Entry[] = []
	const component = c.componentName || `#${c.componentId.slice(0, 8)}`
	if (!covered('component_added', c.startedAt, c.componentId)) {
		list.push({
			id: `comp-in-${c.id}`,
			date: c.startedAt,
			Icon: PlusIcon,
			color: COLOR.component,
			group: 'composition',
			actor: c.startedByName || undefined,
			action: ACTION.componentIn,
			to: { label: component, color: COLOR.component },
			note: c.reason || undefined,
		})
	}
	if (c.endedAt && !covered('component_removed', c.endedAt, c.componentId)) {
		list.push({
			id: `comp-out-${c.id}`,
			date: c.endedAt,
			Icon: PackageMinusIcon,
			color: COLOR.danger,
			group: 'composition',
			actor: c.endedByName || undefined,
			action: ACTION.componentOut,
			from: { label: component, color: COLOR.danger },
			note: c.reason || undefined,
		})
	}
	return list
}
