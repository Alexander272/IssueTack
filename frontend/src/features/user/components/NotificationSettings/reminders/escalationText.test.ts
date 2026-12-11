import { describe, expect, it } from 'vitest'

import { escalationSummaryText, minutesBelowMinimum, overdueCardSummary, overdueTableSummary } from './escalationText'

describe('escalationSummaryText', () => {
	it('выключенная эскалация отличается от порога 0', () => {
		expect(escalationSummaryText(false, 7, 2)).toContain('не получает уведомлений')
		expect(escalationSummaryText(true, 0, 2)).toContain('сразу (в 1-й день просрочки)')
		expect(escalationSummaryText(true, 0, 2)).toContain('каждые 2 дня')
	})

	it('порог 0 и периодичность 1 — каждый день', () => {
		expect(escalationSummaryText(true, 0, 1)).toContain('каждый день')
	})

	it('порог 7 — старт на 8-й день', () => {
		const text = escalationSummaryText(true, 7, 2)
		expect(text).toContain('первые 7 дней просрочки')
		expect(text).toContain('На 8-й день сообщение уйдёт руководителю')
		expect(text).toContain('каждые 2 дня')
	})

	it('порог 11 склоняется как «11 дней», старт — 12-й день', () => {
		const text = escalationSummaryText(true, 11, 21)
		expect(text).toContain('первые 11 дней просрочки')
		expect(text).toContain('На 12-й день')
		expect(text).toContain('каждые 21 день')
	})
})

describe('minutesBelowMinimum', () => {
	it('минуты ниже серверного минимума — подсказка нужна', () => {
		expect(minutesBelowMinimum(3, 'minutes', 5)).toBe(true)
		expect(minutesBelowMinimum(5, 'minutes', 5)).toBe(false)
	})

	it('в часах и днях минимум не срабатывает от минутного порога', () => {
		expect(minutesBelowMinimum(1, 'hours', 1)).toBe(false)
		expect(minutesBelowMinimum(1, 'days', 1)).toBe(false)
	})

	it('поле окна (min=0) никогда не ниже минимума', () => {
		expect(minutesBelowMinimum(0, 'minutes', 0)).toBe(false)
		expect(minutesBelowMinimum(2, 'minutes', 0)).toBe(false)
	})

	it('пустое значение (NaN) не считается «ниже минимума»', () => {
		expect(minutesBelowMinimum(Number.NaN, 'minutes', 5)).toBe(false)
	})
})

describe('overdueCardSummary', () => {
	it('только про исполнителя, без эскалации', () => {
		expect(overdueCardSummary(1, 'hours')).toBe('Исполнитель получает напоминание каждый час.')
		expect(overdueCardSummary(3, 'hours')).toBe('Исполнитель получает напоминание каждые 3 часа.')
		expect(overdueCardSummary(30, 'minutes')).toBe('Исполнитель получает напоминание каждые 30 минут.')
		expect(overdueCardSummary(1, 'days')).toBe('Исполнитель получает напоминание каждый день.')
	})
})

describe('overdueTableSummary', () => {
	it('исполнитель и эскалация одной фразой', () => {
		const text = overdueTableSummary(3, 'hours', 7, 2)
		expect(text).toContain('Исполнитель получает напоминание каждые 3 часа.')
		expect(text).toContain('Если заявка просрочена 7 дней, руководитель начнёт получать напоминания каждые 2 дня.')
	})

	it('порог 0 — руководитель сразу после наступления просрочки', () => {
		const text = overdueTableSummary(1, 'hours', 0, 1)
		expect(text).toContain('Исполнитель получает напоминание каждый час.')
		expect(text).toContain('каждый день сразу после наступления просрочки')
	})
})
