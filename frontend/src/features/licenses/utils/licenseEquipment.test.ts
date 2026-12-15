import { describe, expect, it } from 'vitest'

import { filterUnitsForLicenseList } from './licenseEquipment'

const units = [
	{ id: 'laptop', typeId: 'device' },
	{ id: 'printer', typeId: 'periphery' },
	{ id: 'kit', typeId: null },
]

describe('filterUnitsForLicenseList', () => {
	it('скрывает единицы типов с выключенным флагом, комплекты остаются', () => {
		const types = [
			{ id: 'device', showInLicenseList: true },
			{ id: 'periphery', showInLicenseList: false },
		]
		expect(filterUnitsForLicenseList(units, types).map(u => u.id)).toEqual(['laptop', 'kit'])
	})

	it('без загруженного справочника список пуст, а не показывает всё', () => {
		expect(filterUnitsForLicenseList(units, undefined)).toEqual([])
	})

	it('тип без явного true считается скрытым', () => {
		const types = [{ id: 'device', showInLicenseList: true }]
		expect(filterUnitsForLicenseList(units, types).map(u => u.id)).toEqual(['laptop', 'kit'])
	})
})
