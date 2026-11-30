import dayjs from 'dayjs'

import type { EquipmentStatus, EquipmentUnit, IEquipmentAssignment } from '../../../types/equipment'
import {
	EQUIPMENT_FILTER_STATUS_OPTIONS,
	EQUIPMENT_UNIT_OPTIONS,
	getEquipmentStatus,
} from '../../../types/equipment'
import { COLOR, type Value } from './historyTypes'

export type RowsById = Map<string, IEquipmentAssignment>

// Снимки событий приходят jsonb: опечатанное имя поля компилятор не поймает,
// поэтому каждому читателю объявлена структура только с теми полями, которые
// он использует. Значения остаются unknown и проходят гварды ниже.
export type Snapshot = Record<string, unknown> | null
export type PlaceSnapshot = { siteName?: unknown; location?: unknown }
export type HolderSnapshot = { userName?: unknown; holderName?: unknown }
export type StatusSnapshot = { status?: unknown }
export type ComponentSnapshot = { name?: unknown; equipmentId?: unknown }
export type StockSnapshot = { quantity?: unknown; quantityAfter?: unknown; unit?: unknown }
export type DefectiveSnapshot = { description?: unknown; foundAt?: unknown }
export type CreatedSnapshot = { serialNumber?: unknown; inventoryNumber?: unknown }

export const snapshot = <T extends object>(v: Snapshot): T | null => v as T | null
export const str = (v: unknown): string | null => (typeof v === 'string' && v ? v : null)

const asStatus = (v: unknown): EquipmentStatus | null =>
	EQUIPMENT_FILTER_STATUS_OPTIONS.find(option => option.value === v)?.value ?? null

export const asUnit = (v: unknown): EquipmentUnit | null =>
	EQUIPMENT_UNIT_OPTIONS.find(option => option.value === v)?.value ?? null

export const joinText = (parts: (string | null | undefined)[]) => parts.filter(Boolean).join(' · ') || undefined

// «Выдал себе» — не печатаем одно и то же имя дважды: актор и получатель
// совпадают, получателя показывает чип.
export const actorUnlessSame = (actor?: string, holder?: string) => (holder && holder === actor ? undefined : actor)

export const placeLabel = (siteName: string | null, location: string | null) =>
	[siteName, location].filter(Boolean).join(', ')

// placeOf читает снимок события: название площадки лежит в JSON рядом с id,
// поэтому справочник площадок клиенту не нужен.
export const placeOf = (v: Snapshot, color: string): Value | undefined => {
	const s = snapshot<PlaceSnapshot>(v)
	if (!s) return undefined
	const label = placeLabel(str(s.siteName), str(s.location))
	return label ? { label, color } : undefined
}

// placeText — подпись места строкой (для примечания к записи).
export const placeText = (v: Snapshot) => {
	const s = snapshot<PlaceSnapshot>(v)
	return s ? placeLabel(str(s.siteName), str(s.location)) : ''
}

// holderOf: снимок несёт и ФИО сотрудника, и свободный текст держателя.
export const holderOf = (v: Snapshot): Value | undefined => {
	const s = snapshot<HolderSnapshot>(v)
	if (!s) return undefined
	const label = str(s.userName) ?? str(s.holderName)
	return label ? { label, color: COLOR.holder } : undefined
}

// holderOfRow — держатель по строке выдачи (слепок ФИО резолвит бэкенд).
export const holderOfRow = (a: IEquipmentAssignment): Value | undefined => {
	const label = a.holderFullName || a.holderName
	return label ? { label, color: COLOR.holder } : undefined
}

// dueNote — срок возврата строки выдачи. У закрытой строки он уже
// неактуален и только засорял бы ленту.
export const dueNote = (a?: IEquipmentAssignment) =>
	a?.returnDueAt && !a.unassignedAt
		? `${
				dayjs(a.returnDueAt).isBefore(dayjs(), 'day') ? 'Возврат просрочен с ' : 'Вернуть до '
			}${dayjs(a.returnDueAt).format('DD.MM.YYYY')}`
		: ''

export const statusOf = (v: Snapshot): Value | undefined => {
	const s = snapshot<StatusSnapshot>(v)
	const raw = s ? str(s.status) : null
	if (!raw) return undefined
	// Неизвестный код из старой записи не теряем: показываем его как есть.
	const status = asStatus(raw)
	const info = status ? getEquipmentStatus(status) : { label: raw, color: COLOR.neutral }
	return { label: info.label, color: info.color }
}

export const componentOf = (v: Snapshot, componentId: string | null): Value | undefined => {
	const s = snapshot<ComponentSnapshot>(v)
	const name = s ? str(s.name) : null
	if (name) return { label: name, color: COLOR.component }
	const id = (s ? str(s.equipmentId) : null) ?? componentId
	if (!id) return undefined
	return { label: `#${id.slice(0, 8)}`, color: COLOR.component }
}
