import dayjs from 'dayjs'

import type { IEquipment, IEquipmentDTO } from '../../../types/equipment'
import { pairsToSpecs, type ISpecPair } from '../UnitForm/specs'

export type DurationUnit = 'years' | 'months'

export type DurationPreset = {
	label: string
	value: number
	unit: DurationUnit
}

export const DURATION_UNIT_OPTIONS: { value: DurationUnit; label: string }[] = [
	{ value: 'years', label: 'Лет' },
	{ value: 'months', label: 'Мес.' },
]

export const toEquipmentFormDefaults = (unit?: IEquipment | null): IEquipmentDTO => ({
	id: unit?.id,
	typeId: unit?.typeId ?? '',
	name: unit?.name ?? '',
	vendor: unit?.vendor ?? '',
	model: unit?.model ?? '',
	serialNumber: unit?.serialNumber ?? '',
	inventoryNumber: unit?.inventoryNumber ?? '',
	status: unit?.status ?? 'in_stock',
	shop: unit?.shop ?? '',
	orderNumber: unit?.orderNumber ?? '',
	parentId: unit?.parentId ?? null,
	siteId: unit?.siteId ?? null,
	holderUserId: unit?.holderUserId ?? null,
	holderName: unit?.holderName ?? '',
	locationId: unit?.locationId ?? null,
	purchaseDate: unit?.purchaseDate ?? '',
	commissionedAt: unit?.commissionedAt ?? '',
	warrantyDurationValue: unit?.warrantyDurationValue ?? (unit ? 0 : 1),
	warrantyDurationUnit: unit?.warrantyDurationUnit ?? 'years',
	warrantyUntil: unit?.warrantyUntil ?? '',
	serviceLifeDurationValue: unit?.serviceLifeDurationValue ?? (unit ? 0 : 5),
	serviceLifeDurationUnit: unit?.serviceLifeDurationUnit ?? 'years',
	serviceLifeUntil: unit?.serviceLifeUntil ?? '',
	notes: unit?.notes ?? '',
	quantity: unit?.quantity ?? '',
	isKit: unit?.isKit ?? false,
})

export const calcDurationUntil = (value: number, unit: DurationUnit, base?: string | null) => {
	if (!value || !base) return null
	const date = dayjs(base)
	if (!date.isValid()) return null
	return date.add(value, unit === 'months' ? 'month' : 'year').format('DD.MM.YYYY')
}

export const buildEquipmentPayload = (form: IEquipmentDTO, specsPairs: ISpecPair[]): IEquipmentDTO => ({
	...form,
	specs: pairsToSpecs(specsPairs),
	typeId: form.typeId || undefined,
	serialNumber: form.serialNumber || null,
	inventoryNumber: form.inventoryNumber || null,
	holderName: form.holderName || null,
	shop: form.shop || null,
	orderNumber: form.orderNumber || null,
	locationId: form.locationId || null,
	purchaseDate: form.purchaseDate || null,
	commissionedAt: form.commissionedAt || null,
	warrantyDurationValue: form.warrantyDurationValue ?? 0,
	warrantyDurationUnit: form.warrantyDurationUnit ?? 'years',
	warrantyUntil: form.warrantyUntil || null,
	serviceLifeDurationValue: form.serviceLifeDurationValue ?? 0,
	serviceLifeDurationUnit: form.serviceLifeDurationUnit ?? 'years',
	serviceLifeUntil: form.serviceLifeUntil || null,
	parentId: form.parentId || null,
	siteId: form.siteId || null,
	holderUserId: form.holderUserId || null,
})
