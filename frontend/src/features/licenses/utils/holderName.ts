// Сокращение ФИО для компактных подписей («Фамилия И.О.»): применяется
// только к настоящим буквенным ФИО. Строки с точками, скобками и цифрами
// («SmarTest2 (ХП)», «Кононец В.А.») отдаются как есть — это не полные ФИО,
// сокращать там нечего, а «инициалы» из скобок выглядели бы как «SmarTest2 (.».
// Разбиение склеенных свободных имён из импорта живёт в бэкенд-импортёре
// (splitRunTogetherHolders), на фронте строки не режутся.

const NAME_PART = /^[\p{L}]+(?:-[\p{L}]+)*$/u

export const shortenPersonName = (full: string): string => {
	const parts = full.trim().split(/\s+/).filter(Boolean)
	if (parts.length < 2 || !parts.every(p => NAME_PART.test(p))) return full
	const initials = parts
		.slice(1)
		.map(p => `${p[0]}.`)
		.join('')
	return `${parts[0]} ${initials}`
}
