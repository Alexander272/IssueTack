import { describe, expect, it } from 'vitest'

import { findHolderUser, shortenPersonName, splitFreeNameIntoPeople } from './holderName'

const USERS = [
	{ id: '1', lastName: 'Кононец', firstName: 'Вера', username: 'vkononets', email: 'k@corp.local', isActive: true },
	{ id: '2', lastName: 'Маркова', firstName: 'Марина', username: 'mmarkova', email: 'm@corp.local', isActive: true },
	{ id: '3', lastName: 'Иванов', firstName: 'Иван', username: 'iivanov', email: 'i@corp.local', isActive: true },
	{ id: '4', lastName: 'Иванов', firstName: 'Игорь', username: 'iivanov2', email: 'i2@corp.local', isActive: false },
]

describe('findHolderUser', () => {
	it('находит по полному ФИО и обратному порядку', () => {
		expect(findHolderUser('Кононец Вера', USERS)?.id).toBe('1')
		expect(findHolderUser('Вера Кононец', USERS)?.id).toBe('1')
	})

	it('находит по инициалам однозначно', () => {
		expect(findHolderUser('Маркова М.Д.', USERS)?.id).toBe('2')
		expect(findHolderUser('Кононец ВА', USERS)?.id).toBe('1')
	})

	it('неоднозначные инициалы не подставляются (активный предпочтителен только при единственном активном)', () => {
		// Иванов И. — подходят Иван (активен) и Игорь (нет): pickUnique оставляет активных.
		expect(findHolderUser('Иванов И.И.', USERS)?.id).toBe('3')
	})

	it('незнакомое имя не подставляется', () => {
		expect(findHolderUser('Неттакой Ч.Ч.', USERS)).toBeNull()
		expect(findHolderUser('SmarTest2 (ХП)', USERS)).toBeNull()
	})
})

describe('splitFreeNameIntoPeople', () => {
	it('разбирает склеенных без запятых людей на сегмент', () => {
		expect(splitFreeNameIntoPeople('Кононец В.А. Маркова М.Д. Бабин АВ.')).toEqual([
			'Кононец В.А.',
			'Маркова М.Д.',
			'Бабин АВ.',
		])
	})

	it('финальные инициалы без точки — тоже группа человека', () => {
		expect(splitFreeNameIntoPeople('Бузмаков М.В. Белов В.Д')).toEqual(['Бузмаков М.В.', 'Белов В.Д'])
	})

	it('сегменты по запятым разбираются независимо, остальное не трогается', () => {
		expect(
			splitFreeNameIntoPeople(
				'Холкина ИВ, Лазарев НА (1905), Плюснин АЛ, TEMES-sealur, Кононец В.А. Маркова М.Д., Малышев В.',
			),
		).toEqual([
			'Холкина ИВ',
			'Лазарев НА (1905)',
			'Плюснин АЛ',
			'TEMES-sealur',
			'Кононец В.А.',
			'Маркова М.Д.',
			'Малышев В.',
		])
	})
})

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
