import { describe, expect, it } from 'vitest'

import type { ILicense } from '../../types/license'
import { NO_CATEGORY_GROUP_KEY, groupLicensesByCategory } from './groupLicenses'

const license = (id: string, categoryId: string | null, categoryName: string): ILicense =>
	({ id, categoryId, categoryName }) as ILicense

describe('groupLicensesByCategory', () => {
	it('группирует по категориям, сохраняя порядок сервера', () => {
		const groups = groupLicensesByCategory([
			license('1', 'cat-b', 'Офисные'),
			license('2', 'cat-a', 'Антивирус'),
			license('3', 'cat-b', 'Офисные'),
		])
		expect(groups.map(g => [g.key, g.label, g.licenses.map(l => l.id)])).toEqual([
			['cat-b', 'Офисные', ['1', '3']],
			['cat-a', 'Антивирус', ['2']],
		])
	})

	it('лицензии без категории — группа «Без категории» с синтетическим ключом', () => {
		const groups = groupLicensesByCategory([license('1', null, ''), license('2', 'cat-a', 'Антивирус')])
		expect(groups[0].key).toBe(NO_CATEGORY_GROUP_KEY)
		expect(groups[0].label).toBe('Без категории')
		expect(groups[0].licenses.map(l => l.id)).toEqual(['1'])
	})

	it('пустой список — пустой результат', () => {
		expect(groupLicensesByCategory([])).toEqual([])
	})
})
