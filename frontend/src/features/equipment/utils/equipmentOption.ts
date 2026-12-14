import type { FilterOptionsState } from '@mui/material'

import type { IEquipment } from '../types/equipment'

export type EquipmentRef = Pick<
	IEquipment,
	| 'name'
	| 'typeName'
	| 'siteName'
	| 'locationName'
	| 'holderFullName'
	| 'holderName'
	| 'inventoryNumber'
	| 'serialNumber'
>

export type EquipmentOptionMeta = {
	label: string
	// details — строки под названием (по порядку): сначала номера единицы
	// (S/N и инвентарный) сразу под именем, затем держатель и место. Две
	// отдельные строки, а не одна через «·»: раньше S/N стоял последним в
	// единственной строке и в узких селектах отрезался ellipsis-ом, хотя
	// серийник — такой же быстрый идентификатор, как держатель/место.
	details: string[]
	// search — всё, по чему ищут в селекте (в т.ч. держатель, серийный и место).
	search: string
}

// Один источник подписи варианта во всех селектах оборудования: сам список
// показывает держателя, место и номера, а в поле остаётся только название
// (иначе выбранное значение не читается в узком контроле/чипе фильтра).
export const equipmentOptionMeta = (unit: EquipmentRef): EquipmentOptionMeta => {
	const holder = unit.holderFullName || unit.holderName || ''
	const place = [unit.siteName, unit.locationName].filter(Boolean).join(' · ')
	const numbers = [
		unit.serialNumber ? `S/N ${unit.serialNumber}` : '',
		unit.inventoryNumber ? `Инв. №${unit.inventoryNumber}` : '',
	]
		.filter(Boolean)
		.join(' · ')
	const search = [
		unit.name,
		unit.typeName,
		holder,
		unit.inventoryNumber ?? '',
		unit.serialNumber ?? '',
		unit.siteName,
		unit.locationName,
	]
		.join(' ')
		.toLowerCase()

	return { label: unit.name, details: [numbers, [holder, place].filter(Boolean).join(' · ')].filter(Boolean), search }
}

// Стандартный фильтр MUI смотрит лишь на getOptionLabel (у нас — название),
// поэтому ищем по отдельно собранной строке: держатель, серийный номер и место
// тоже должны находить единицу.
export const filterEquipmentOptions = <T extends { label: string; search?: string }>(
	options: T[],
	{ inputValue }: FilterOptionsState<T>,
): T[] => {
	const query = inputValue.trim().toLowerCase()
	if (!query) return options
	return options.filter(option => (option.search ?? option.label.toLowerCase()).includes(query))
}

// Вариант для селектов, работающих с самими единицами (без промежуточных DTO).
export const filterEquipmentUnits = <T extends EquipmentRef>(
	options: T[],
	{ inputValue }: FilterOptionsState<T>,
): T[] => {
	const query = inputValue.trim().toLowerCase()
	if (!query) return options
	return options.filter(unit => equipmentOptionMeta(unit).search.includes(query))
}
