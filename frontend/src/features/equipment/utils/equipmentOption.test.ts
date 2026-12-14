import { describe, expect, it } from 'vitest'

import { equipmentOptionMeta, type EquipmentRef } from './equipmentOption'

const base: EquipmentRef = {
	name: 'Ноутбук Lenovo ThinkPad',
	typeName: 'Ноутбук',
	holderFullName: 'Иванов Иван',
	holderName: null,
	siteName: 'Офис на Мира 10',
	locationName: 'каб. 301',
	inventoryNumber: '000123',
	serialNumber: 'SN-777',
}

describe('equipmentOptionMeta', () => {
	it('номерa идут строкой сразу под названием, держатель и место — следующей', () => {
		const meta = equipmentOptionMeta(base)
		expect(meta.label).toBe('Ноутбук Lenovo ThinkPad')
		expect(meta.details).toEqual(['S/N SN-777 · Инв. №000123', 'Иванов Иван · Офис на Мира 10 · каб. 301'])
	})

	it('без номеров остаётся только строка держателя и места', () => {
		const meta = equipmentOptionMeta({ ...base, inventoryNumber: '', serialNumber: '' })
		expect(meta.details).toEqual(['Иванов Иван · Офис на Мира 10 · каб. 301'])
	})

	it('без держателя и места остаётся только строка номеров', () => {
		const meta = equipmentOptionMeta({
			...base,
			holderFullName: '',
			holderName: null,
			siteName: '',
			locationName: '',
		})
		expect(meta.details).toEqual(['S/N SN-777 · Инв. №000123'])
	})

	it('пустой вариант без деталей', () => {
		const meta = equipmentOptionMeta({
			name: 'Кабель',
			typeName: '',
			holderFullName: '',
			holderName: null,
			siteName: '',
			locationName: '',
			inventoryNumber: '',
			serialNumber: '',
		})
		expect(meta.details).toEqual([])
	})

	it('поиск находит по серийнику, инвентарному, держателю и месту', () => {
		const meta = equipmentOptionMeta(base)
		expect(meta.search).toContain('sn-777')
		expect(meta.search).toContain('000123')
		expect(meta.search).toContain('иванов иван')
		expect(meta.search).toContain('каб. 301')
	})
})
