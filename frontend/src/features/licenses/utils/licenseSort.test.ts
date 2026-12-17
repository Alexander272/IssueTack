import { describe, expect, it } from 'vitest'

import { clampSort, parseSort, toggleSortKey } from './licenseSort'

describe('toggleSortKey (клик по шапке)', () => {
	it('новый ключ становится старшим: клик по «Места» выводит сортировку по местам наверх', () => {
		expect(toggleSortKey('expiresAt_asc', 'seats')).toBe('seats_asc,expiresAt_asc')
	})

	it('повторный клик меняет направление, третий снимает ключ', () => {
		expect(toggleSortKey('seats_asc,expiresAt_asc', 'seats')).toBe('seats_desc,expiresAt_asc')
		expect(toggleSortKey('seats_desc,expiresAt_asc', 'seats')).toBe('expiresAt_asc')
	})

	it('снятие единственного ключа возвращает дефолт по сроку', () => {
		expect(toggleSortKey('expiresAt_desc', 'expiresAt')).toBe('expiresAt_asc')
	})

	it('четвёртый ключ вытесняет младший', () => {
		expect(toggleSortKey('name_asc,seats_asc,expiresAt_asc', 'site')).toBe('site_asc,name_asc,seats_asc')
	})
})

describe('clampSort', () => {
	it('оставляет валидные ключи и режет лишние', () => {
		expect(clampSort('seats_desc,bogus,name_asc,name_desc')).toBe('seats_desc,name_asc')
	})

	it('битое значение — дефолт по сроку', () => {
		expect(clampSort('bogus')).toBe('expiresAt_asc')
		expect(clampSort('')).toBe('expiresAt_asc')
		expect(clampSort(undefined)).toBe('expiresAt_asc')
	})
})

describe('parseSort', () => {
	it('без суффикса направление asc', () => {
		expect(parseSort('name')).toEqual([{ field: 'name', direction: 'asc' }])
	})
})
