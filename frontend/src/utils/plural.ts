// Русская плюрализация по последним двум цифрам: 1 день, 2 дня, 5 дней,
// 11 дней, 21 день, 22 дня, 101 день, 111 дней.
export function pluralize(count: number, forms: [string, string, string]): string {
	const num = Math.abs(Math.round(count)) % 100
	const d = num % 10
	if (num > 10 && num < 20) return forms[2]
	if (d > 1 && d < 5) return forms[1]
	if (d === 1) return forms[0]
	return forms[2]
}
