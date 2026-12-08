import dayjs from 'dayjs'

export const parseDate = (value: string) => {
	// YYYY-MM-DD, локальная дата без времени
	const [y, m, d] = value.split('-').map(Number)
	return new Date(y, (m ?? 1) - 1, d ?? 1)
}

export const daysBetweenInclusive = (from: string, to: string) => {
	const ms = parseDate(to).getTime() - parseDate(from).getTime()
	return Math.max(1, Math.round(ms / 86400000) + 1)
}

export const formatShort = (value: string) => dayjs(value).format('D MMM')
export const formatRange = (from: string, to: string) => `${dayjs(from).format('D MMM')} – ${dayjs(to).format('D MMM YYYY')}`
