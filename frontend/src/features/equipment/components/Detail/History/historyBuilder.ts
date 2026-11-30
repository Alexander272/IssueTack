import dayjs from 'dayjs'

import type {
	EquipmentEventType,
	IEquipmentAssignment,
	IEquipmentEvent,
	IKitComposition,
} from '../../../types/equipment'
import { EQUIPMENT_UNIT_LABELS, getEquipmentEventLabel } from '../../../types/equipment'
import { ACTION, COLOR, EVENT_META, type Entry, type Group } from './historyTypes'
import { fromAssignment, fromComposition, type HistoryCtx } from './historyLegacy'
import {
	actorUnlessSame,
	asUnit,
	componentOf,
	dueNote,
	holderOf,
	holderOfRow,
	joinText,
	placeLabel,
	placeOf,
	placeText,
	snapshot,
	str,
	statusOf,
	type CreatedSnapshot,
	type DefectiveSnapshot,
	type RowsById,
	type StockSnapshot,
} from './historyValues'

// Строка выдачи и событие журнала — два вида одной операции: обе сущности
// пишутся в одной транзакции при выдаче и возврате. Лента обязана показать
// операцию один раз, и связь между ними явная: событие называет строку, которую
// открыло (assignmentId), и строку, которую закрыло (closedAssignmentId).
// Сопоставлять по времени нельзя: момент выдачи приходит из формы (её
// оформляют задним числом, вплоть до полуночи), а момент записи в журнал —
// другое, разные факты; близость моментов ничего не значит (см. миграцию
// equipment_events_assignment_link).
//
// Состав комплекта — другое дело: там и строка, и событие пишутся серверным
// временем в одной транзакции, расхождение — доли секунды, и связь по
// компоненту (componentId) однозначна. Поэтому для состава окно остаётся.
const COMPOSITION_WINDOW_MS = 5000

const time = (d: string) => dayjs(d).valueOf()

// Ключ дня — начало суток в миллисекундах: сравнение идёт по точкам времени, а не
// по строке, иначе разбор 'YYYY-MM-DD' как UTC сдвигал бы день в минусовых зонах.
const dayKey = (d: string) => dayjs(d).startOf('day').valueOf()

export type BaseEntry = Omit<Entry, 'action'>
export type Ctx = { e: IEquipmentEvent; base: BaseEntry; comment?: string; rowsById: RowsById }
type Builder = (ctx: Ctx) => Entry

// Три события — одна и та же пара «было → стал», меняется только подпись.
const statusTransition = (action: string): Builder => ({ e, base, comment }) => ({
	...base,
	action,
	from: statusOf(e.oldValue),
	to: statusOf(e.newValue),
	note: comment,
})

const buildAssigned: Builder = ({ e, base, comment, rowsById }) => {
	// Строка, которую открыло событие, — та же операция: она дополняет запись
	// журнала (место, срок возврата, комментарий), но отдельной записью не рисуется.
	const row = e.assignmentId ? rowsById.get(e.assignmentId) : undefined
	const holder = holderOf(e.newValue) ?? (row ? holderOfRow(row) : undefined)
	const place = placeText(e.newValue) || (row ? placeLabel(row.siteName, row.locationName) : '')
	return {
		...base,
		actor: actorUnlessSame(base.actor, holder?.label),
		action: ACTION.assigned,
		to: holder,
		note: joinText([place, dueNote(row), row?.comment || comment]),
	}
}

const buildUnassigned: Builder = ({ e, base, comment, rowsById }) => {
	// Возврат закрывает прежнюю выдачу и открывает строку «на складе» —
	// обе строки названы событием явно.
	const opened = e.assignmentId ? rowsById.get(e.assignmentId) : undefined
	const closed = e.closedAssignmentId ? rowsById.get(e.closedAssignmentId) : undefined
	const place = placeText(e.newValue) || (opened ? placeLabel(opened.siteName, opened.locationName) : '')
	return {
		...base,
		action: ACTION.unassigned,
		to: place ? { label: place, color: COLOR.place } : undefined,
		note: joinText([dueNote(opened), closed?.comment || opened?.comment || comment]),
	}
}

const buildMoved: Builder = ({ e, base, comment }) => ({
	...base,
	action: ACTION.moved,
	from: placeOf(e.oldValue, COLOR.muted),
	to: placeOf(e.newValue, COLOR.place),
	note: comment,
})

const buildDefective: Builder = ({ e, base, comment }) => {
	// Дефект — факт с данными: описание лежит в снимке события, а
	// дата обнаружения — отдельным чипом, потому что её часто
	// ставят раньше момента записи.
	const s = snapshot<DefectiveSnapshot>(e.newValue)
	const description = s ? str(s.description) : null
	const foundAt = s ? str(s.foundAt) : null
	return {
		...base,
		action: ACTION.defective,
		note: joinText([description, comment]),
		to: foundAt
			? { label: dayjs(foundAt).locale('ru').format('D MMMM YYYY'), color: COLOR.warn }
			: undefined,
	}
}

const buildComponentAdded: Builder = ({ e, base, comment }) => ({
	...base,
	action: ACTION.componentIn,
	to: componentOf(e.newValue, e.componentId),
	note: comment,
})

const buildComponentRemoved: Builder = ({ e, base, comment }) => ({
	...base,
	action: ACTION.componentOut,
	from: componentOf(e.oldValue, e.componentId),
	note: comment,
})

const buildComponentReplaced: Builder = ({ e, base, comment }) => ({
	...base,
	action: ACTION.componentReplace,
	from: componentOf(e.oldValue, e.componentId),
	to: componentOf(e.newValue, e.componentId),
	note: comment,
})

type StockEventType = 'stock_received' | 'stock_written_off' | 'stock_adjusted'

const STOCK: Record<StockEventType, { action: string; color: string }> = {
	stock_received: { action: ACTION.stockIn, color: COLOR.holder },
	stock_written_off: { action: ACTION.stockOut, color: COLOR.danger },
	stock_adjusted: { action: ACTION.stockAdjust, color: COLOR.warn },
}

const isStockEvent = (type: EquipmentEventType): type is StockEventType => type in STOCK

const buildStock: Builder = ({ e, base, comment }) => {
	if (!isStockEvent(e.eventType)) return { ...base, action: getEquipmentEventLabel(e.eventType), note: comment }
	const { action, color } = STOCK[e.eventType]
	// Движение количества: снимок несёт величину операции и остаток после неё.
	// Главной цифрой остаётся величина операции: остаток, вынесенный в чип,
	// читался бы как списанное количество. Причина печатается рядом с чипом,
	// остаток — отдельной строкой ниже.
	const s = snapshot<StockSnapshot>(e.newValue)
	const quantity = s ? str(s.quantity) : null
	const after = s ? str(s.quantityAfter) : null
	const unit = s ? asUnit(s.unit) : null
	const unitLabel = unit ? EQUIPMENT_UNIT_LABELS[unit] : undefined
	const withUnit = (value: string) => `${value}${unitLabel ? ` ${unitLabel}` : ''}`
	// Знаков нет: направление уже сказано действием и цветом, а минус
	// перед количеством путали со знаком числа.
	const amount = quantity ? withUnit(quantity) : after ? withUnit(after) : null
	const remainder = quantity && after ? `Остаток: ${withUnit(after)}` : ''
	return {
		...base,
		action,
		primary: amount ? { value: { label: amount, color }, comment } : undefined,
		note: joinText([remainder, amount ? '' : comment]),
	}
}

// «Создано»/«Изменено»: опознавательные поля снимка — в примечании, чтобы не
// повторять имя единицы из шапки карточки.
const buildIdentified = (action: string): Builder => ({ e, base, comment }) => {
	const s = snapshot<CreatedSnapshot>(e.newValue)
	const serial = s ? str(s.serialNumber) : null
	const inventory = s ? str(s.inventoryNumber) : null
	return {
		...base,
		action,
		note: joinText([comment, serial && `S/N ${serial}`, inventory && `Инв. № ${inventory}`]),
	}
}

const eventBuilders: Record<EquipmentEventType, Builder> = {
	created: buildIdentified(ACTION.created),
	updated: buildIdentified(ACTION.updated),
	assigned: buildAssigned,
	unassigned: buildUnassigned,
	moved: buildMoved,
	status_changed: statusTransition(ACTION.statusChanged),
	repaired: statusTransition(ACTION.repaired),
	written_off: statusTransition(ACTION.writtenOff),
	defective: buildDefective,
	stock_received: buildStock,
	stock_written_off: buildStock,
	stock_adjusted: buildStock,
	component_added: buildComponentAdded,
	component_removed: buildComponentRemoved,
	component_replaced: buildComponentReplaced,
}

const fromEvent = (e: IEquipmentEvent, rowsById: RowsById): Entry | null => {
	const meta = EVENT_META[e.eventType]
	if (!meta) return null
	const base: BaseEntry = {
		id: `event-${e.id}`,
		date: e.createdAt,
		Icon: meta.Icon,
		color: meta.color,
		group: meta.group,
		actor: e.userName || undefined,
	}
	return eventBuilders[e.eventType]({ e, base, comment: e.comment || undefined, rowsById })
}

export type HistoryEntriesDTO = {
	events: IEquipmentEvent[]
	rows: IEquipmentAssignment[]
	composition: IKitComposition[]
	group: Group | 'all'
}

// Чистый сборщик ленты: журнал событий плюс легаси-записи выдач и состава.
// Никаких запросов и состояния — только данные, которые уже загрузил компонент.
export const buildEntries = ({ events, rows, composition, group }: HistoryEntriesDTO): Entry[] => {
	// Явная связь операции и строк выдачи. Событие называет строку, которую
	// открыло, и строку, которую закрыло: по этим ссылкам лента и понимает,
	// что строка и событие — один и тот же факт, и рисует его один раз.
	const rowsById: RowsById = new Map(rows.map(r => [r.id, r]))
	const openedBy = new Map<string, IEquipmentEvent>() // строка → событие, открывшее её
	const closedBy = new Map<string, IEquipmentEvent>() // строка → событие, закрывшее её
	events.forEach(e => {
		if (e.assignmentId) openedBy.set(e.assignmentId, e)
		if (e.closedAssignmentId) closedBy.set(e.closedAssignmentId, e)
	})

	const covered = (type: EquipmentEventType, date: string, componentId?: string | null) =>
		events.some(
			e =>
				e.eventType === type &&
				Math.abs(time(e.createdAt) - time(date)) < COMPOSITION_WINDOW_MS &&
				(!componentId || !e.componentId || e.componentId === componentId),
		)
	const ctx: HistoryCtx = { rowsById, openedBy, closedBy, covered }

	const list: Entry[] = [
		...events.map(e => fromEvent(e, rowsById)).filter((e): e is Entry => e !== null),
		...rows.flatMap(a => fromAssignment(a, ctx)),
		...composition.flatMap(c => fromComposition(c, ctx)),
	]

	return list.filter(e => group === 'all' || e.group === group).sort((a, b) => time(b.date) - time(a.date))
}

// Группировка по дням: порядок дней — как в отсортированном списке (свежие выше).
export const groupByDay = (entries: Entry[]): [number, Entry[]][] => {
	const map = new Map<number, Entry[]>()
	entries.forEach(e => {
		const key = dayKey(e.date)
		const bucket = map.get(key)
		if (bucket) bucket.push(e)
		else map.set(key, [e])
	})
	return [...map.entries()]
}
