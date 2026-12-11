import { describe, expect, it } from 'vitest'

import { pluralize } from './plural'

describe('pluralize', () => {
	it.each([
		[1, 'день'],
		[2, 'дня'],
		[5, 'дней'],
		[11, 'дней'],
		[12, 'дней'],
		[14, 'дней'],
		[21, 'день'],
		[22, 'дня'],
		[25, 'дней'],
		[101, 'день'],
		[111, 'дней'],
	])('%s -> %s', (n, expected) => {
		expect(pluralize(n, ['день', 'дня', 'дней'])).toBe(expected)
	})
})
