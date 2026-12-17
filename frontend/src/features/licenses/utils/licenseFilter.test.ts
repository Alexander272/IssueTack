import { describe, expect, it } from 'vitest'

import { buildLicenseFilter, parseLicenseFilterParams } from './licenseFilter'

describe('parseLicenseFilterParams: сортировка и группировка', () => {
	it('читает sort/group из URL', () => {
		const parsed = parseLicenseFilterParams(new URLSearchParams('sort=seats_desc&group=category'))
		expect(parsed.sort).toBe('seats_desc')
		expect(parsed.groupBy).toBe('category')
	})

	it('неизвестные значения падают в дефолт', () => {
		const parsed = parseLicenseFilterParams(new URLSearchParams('sort=bogus&group=vendor'))
		expect(parsed.sort).toBe('expiresAt_asc')
		expect(parsed.groupBy).toBe('')
	})

	it('без параметров — дефолтная сортировка, без группировки', () => {
		const parsed = parseLicenseFilterParams(new URLSearchParams(''))
		expect(parsed.sort).toBe('expiresAt_asc')
		expect(parsed.groupBy).toBe('')
	})

	it('читает equipment из URL отдельным измерением от holders', () => {
		const parsed = parseLicenseFilterParams(new URLSearchParams('holders=u1&equipment=e1,e2'))
		expect(parsed.values.holderIds).toEqual(['u1'])
		expect(parsed.values.equipmentIds).toEqual(['e1', 'e2'])
	})
})

describe('buildLicenseFilter: сортировка и группировка', () => {
	it('пробрасывает sort/groupBy в серверный фильтр', () => {
		const filter = buildLicenseFilter({ focus: 'all', sort: 'seats_asc', groupBy: 'category' })
		expect(filter.sort).toBe('seats_asc')
		expect(filter.groupBy).toBe('category')
	})

	it('без явной сортировки — expiresAt_asc, без группировки groupBy нет', () => {
		const filter = buildLicenseFilter({ focus: 'all' })
		expect(filter.sort).toBe('expiresAt_asc')
		expect(filter.groupBy).toBeUndefined()
	})

	it('пробрасывает equipmentIds в серверный фильтр', () => {
		const filter = buildLicenseFilter({
			focus: 'all',
			values: { siteIds: [], holderIds: [], equipmentIds: ['e1'], categoryIds: [], expiresFrom: '', expiresTo: '' },
		})
		expect(filter.equipmentIds).toEqual(['e1'])
	})
})
