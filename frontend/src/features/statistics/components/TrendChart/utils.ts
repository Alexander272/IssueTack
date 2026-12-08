import dayjs from 'dayjs'

export type ChartMode = 'line' | 'bar'
export type OffKind = 'weekend' | 'holiday'
export type OffDay = { key: string; kind: OffKind }

export const parseDate = (value: string) => {
	const [y, m, d] = value.split('-').map(Number)
	return new Date(y, (m ?? 1) - 1, d ?? 1)
}

export const formatLabel = (date: Date) => dayjs(date).format('DD.MM')
export const formatKey = (date: Date) => dayjs(date).format('YYYY-MM-DD')

export const daysBetweenInclusive = (from: string, to: string) => {
	const ms = parseDate(to).getTime() - parseDate(from).getTime()
	return Math.max(1, Math.round(ms / 86400000) + 1)
}
