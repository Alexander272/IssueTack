import dayjs from 'dayjs'

import type { ITrendPoint } from '../../types/statistics'
import type { IProductionCalendar } from '@/features/calendar/types'
import { isWorkingDayDate } from '@/features/tasks/utils/workDays'
import { daysBetweenInclusive, formatKey, parseDate, type OffDay } from './utils'

export type DayTrendData = {
	mode: 'day'
	keys: string[]
	labels: string[]
	created: number[]
	resolved: number[]
}

export type BucketTrendData = {
	mode: 'bucket'
	dates: Date[]
	created: (number | null)[]
	resolved: (number | null)[]
}

export type TrendData = DayTrendData | BucketTrendData

export function buildTrendData(points: ITrendPoint[], from: string, to: string): TrendData {
	const byDate = new Map(points.map(point => [point.date, point]))
	const start = parseDate(from)
	const end = parseDate(to)
	const daysTotal = daysBetweenInclusive(from, to)

	// Авто-гранулярность бэкенда: <=31 день — day, <=180 — week, иначе month.
	// Для day заполняем пропущенные дни нулями, чтобы ось была равномерной и
	// период не обрывался на последней непустой точке.
	if (daysTotal <= 31) {
		const keys: string[] = []
		const labels: string[] = []
		const created: number[] = []
		const resolved: number[] = []
		for (let d = new Date(start); d <= end; d.setDate(d.getDate() + 1)) {
			const key = formatKey(d)
			const point = byDate.get(key)
			keys.push(key)
			labels.push(dayjs(d).format('DD.MM'))
			created.push(point?.created ?? 0)
			resolved.push(point?.resolved ?? 0)
		}
		return { mode: 'day', keys, labels, created, resolved }
	}

	// Для week/month используем реальные бакеты на временной оси (не категории),
	// чтобы расстояния между точками соответствовали времени. Нулевые бакеты
	// бэкенд не отдаёт; границы week/month на фронте не фабрикуем.
	const sorted = [...points].sort((a, b) => a.date.localeCompare(b.date))
	const dates: Date[] = []
	const created: (number | null)[] = []
	const resolved: (number | null)[] = []
	for (const point of sorted) {
		dates.push(parseDate(point.date))
		created.push(point.created)
		resolved.push(point.resolved)
	}
	// Растягиваем домен до границ периода, если крайние точки раньше/позже.
	if (dates.length > 0) {
		const last = dates[dates.length - 1]
		if (last < end) {
			dates.push(new Date(end))
			created.push(null)
			resolved.push(null)
		}
		const first = dates[0]
		if (first > start) {
			dates.unshift(new Date(start))
			created.unshift(null)
			resolved.unshift(null)
		}
	}
	return { mode: 'bucket', dates, created, resolved }
}

export function buildOffDays(data: TrendData, calendar: IProductionCalendar | null): OffDay[] {
	if (data.mode !== 'day') return []
	const out: OffDay[] = []
	for (const key of data.keys) {
		const working = isWorkingDayDate(key, calendar)
		if (working) continue
		const d = parseDate(key)
		const wd = d.getDay()
		out.push({ key, kind: wd === 0 || wd === 6 ? 'weekend' : 'holiday' })
	}
	return out
}

export function buildDayLabels(data: TrendData): Map<string, string> {
	const map = new Map<string, string>()
	if (data.mode !== 'day') return map
	for (const key of data.keys) {
		const d = parseDate(key)
		map.set(key, dayjs(d).format('D MMMM YYYY, dd'))
	}
	return map
}
