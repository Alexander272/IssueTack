// Сокращение ФИО для компактных подписей («Фамилия И.О.»): применяется
// только к настоящим буквенным ФИО. Строки с точками, скобками и цифрами
// («SmarTest2 (ХП)», «Кононец В.А.») отдаются как есть — это не полные ФИО,
// сокращать там нечего, а «инициалы» из скобок выглядели бы как «SmarTest2 (.».
// Разбиение склеенных свободных имён при импорте живёт в бэкенд-импортёре;
// здесь тот же строгий разбор нужен диалогу «Разбить на людей» для уже
// заведённых строк: сегмент режется, только если целиком состоит из групп
// «Фамилия И.О.»/«Фамилия ИИ», иначе остаётся как есть.
const PERSON_RUN =
	/[А-ЯЁA-Z][а-яёa-z]+(?:-[А-ЯЁA-Z][а-яёa-z]+)*\s+(?:[А-ЯЁA-Z]\.?\s*){1,2}|[А-ЯЁA-Z][а-яёa-z]+(?:-[А-ЯЁA-Z][а-яёa-z]+)*\s+[А-ЯЁA-Z]{1,2}\.?/g

const normalizeSpaces = (s: string) => s.trim().replace(/\s+/g, ' ')

export const splitFreeNameIntoPeople = (name: string): string[] => {
	const segments = name
		.split(/[,;]/)
		.map(s => s.trim())
		.filter(Boolean)
	if (segments.length === 0) return [name]

	const out: string[] = []
	for (const segment of segments) {
		const matches = [...segment.matchAll(PERSON_RUN)].map(m => m[0].trim())
		const rejoined = normalizeSpaces(matches.join(' '))
		if (matches.length > 1 && rejoined === normalizeSpaces(segment)) {
			out.push(...matches)
		} else {
			out.push(segment)
		}
	}
	return out
}

const NAME_PART = /^[\p{L}]+(?:-[\p{L}]+)*$/u

// ——— Автоподбор сотрудника для части при разбиении (зеркало бэкенд-индекса
// импорта: прямые ключи → фамилия+имя → инициалы, неоднозначность = не нашли).
export interface HolderUserCandidate {
	id: string
	lastName: string
	firstName: string
	username: string
	email?: string
	isActive?: boolean
}

const normalizeNameText = (s: string): string =>
	s
		.toLowerCase()
		.trim()
		.replaceAll('ё', 'е')
		.replaceAll('№', ' ')
		.replaceAll('/', ' ')
		.replaceAll('(', ' ')
		.replaceAll(')', ' ')
		.replaceAll(',', ' ')
		.split(/\s+/)
		.filter(Boolean)
		.join(' ')

const pickUnique = <T extends HolderUserCandidate>(candidates: T[]): T | null => {
	if (candidates.length === 0) return null
	const active = candidates.filter(c => c.isActive)
	const pool = active.length > 0 ? active : candidates
	return pool.length === 1 ? (pool[0] ?? null) : null
}

const parseInitials = (name: string): { surname: string; initials: string[] } => {
	let surname = ''
	const initials: string[] = []
	for (const raw of normalizeNameText(name).split(' ')) {
		if (!raw) continue
		const compact = raw.replaceAll('.', '')
		if (raw.includes('.')) {
			initials.push(...[...compact])
		} else if (compact.length === 1) {
			initials.push(compact)
		} else if (compact.length === 2) {
			initials.push(...[...compact])
		} else if (surname === '') {
			surname = compact
		} else {
			return { surname: '', initials: [] }
		}
	}
	return { surname, initials }
}

export const findHolderUser = <T extends HolderUserCandidate>(name: string, users: T[]): T | null => {
	const normalized = normalizeNameText(name)
	if (!normalized) return null

	const direct = users.filter(u =>
		[u.username, `${u.lastName} ${u.firstName}`, `${u.firstName} ${u.lastName}`, u.email ?? ''].some(
			k => normalizeNameText(k) === normalized,
		),
	)
	const byDirect = pickUnique(direct)
	if (byDirect) return byDirect

	const tokens = normalized.split(' ')
	const long = (t: string) => [...t].length > 1 && !t.includes('.')
	if (tokens.length >= 2 && long(tokens[0] ?? '') && long(tokens[1] ?? '')) {
		const byName = pickUnique(
			users.filter(u => {
				const last = normalizeNameText(u.lastName)
				const first = normalizeNameText(u.firstName)
				return (last === tokens[0] && first === tokens[1]) || (last === tokens[1] && first === tokens[0])
			}),
		)
		if (byName) return byName
	}

	const { surname, initials } = parseInitials(name)
	if (!surname || initials.length === 0) return null
	return pickUnique(
		users.filter(u => {
			if (normalizeNameText(u.lastName) !== surname) return false
			const first = normalizeNameText(u.firstName)
			return first !== '' && [...first][0] === initials[0]
		}),
	)
}

export const shortenPersonName = (full: string): string => {
	const parts = full.trim().split(/\s+/).filter(Boolean)
	if (parts.length < 2 || !parts.every(p => NAME_PART.test(p))) return full
	const initials = parts
		.slice(1)
		.map(p => `${p[0]}.`)
		.join('')
	return `${parts[0]} ${initials}`
}
