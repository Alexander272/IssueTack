import { describe, expect, it } from 'vitest'

import { shortenPersonName } from './holderName'

describe('shortenPersonName', () => {
	it('сокращает буквенные ФИО в «Фамилия И.О.»', () => {
		expect(shortenPersonName('Дубовцева Ольга Владимировна')).toBe('Дубовцева О.В.')
		expect(shortenPersonName('Дубовцева Ольга')).toBe('Дубовцева О.')
	})

	it('не трогает строки с точками, скобками и цифрами', () => {
		expect(shortenPersonName('Кононец В.А.')).toBe('Кононец В.А.')
		expect(shortenPersonName('SmarTest2 (ХП)')).toBe('SmarTest2 (ХП)')
		expect(shortenPersonName('Instron-sealur')).toBe('Instron-sealur')
	})
})
