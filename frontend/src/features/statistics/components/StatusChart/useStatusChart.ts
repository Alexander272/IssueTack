import { useMemo } from 'react'

import type { IStatisticsSummary, IStatusBucket, ITrendPoint } from '../../types/statistics'
import { ORDER, statusColor, statusLabel, type PeriodStats } from './model'
import { daysBetweenInclusive, parseDate } from './utils'

type Params = {
	buckets: IStatusBucket[]
	summary?: IStatisticsSummary
	trend: ITrendPoint[]
	from: string
	to: string
	workingDays?: number
}

export function useStatusChart({ buckets, summary, trend, from, to, workingDays }: Params) {
	const counts = new Map(buckets.map(bucket => [bucket.status, bucket.count]))
	const data = ORDER.filter(status => (counts.get(status) ?? 0) > 0).map(status => ({
		id: status,
		value: counts.get(status) ?? 0,
		label: statusLabel(status),
		color: statusColor(status),
	}))

	const stats = useMemo<PeriodStats>(() => {
		const days = daysBetweenInclusive(from, to)
		const wd = workingDays && workingDays > 0 ? workingDays : 0
		const total = summary?.total ?? 0
		const resolved = summary?.resolved ?? 0
		const cancelled = summary?.cancelled ?? 0
		// Отмена — такой же отток из очереди, как решение: без неё «прирост»
		// на всей истории не сходится с числом активных заявок.
		const net = total - resolved - cancelled
		const resolvedPerWorkDay = wd > 0 ? resolved / wd : 0
		// Насколько "тяжёлый" прирост: переводим в рабочие дни текущего темпа решения.
		// При нулевом/микроскопическом темпе решения эквивалент в "раб. днях" бессмыслен.
		const netWorkDays = resolvedPerWorkDay >= 0.1 ? net / resolvedPerWorkDay : Number.NaN
		// Тон по влиянию: маленький net — шум. Если есть надёжный эквивалент в рабочих
		// днях — по нему; если темп решения слишком низкий/нулевой — по абсолютному net,
		// но без числовой оценки "раб. дней".
		const netTone: PeriodStats['netTone'] = (() => {
			if (Math.abs(net) < 5) return 'neutral'
			if (Number.isFinite(netWorkDays)) return Math.abs(netWorkDays) < 2 ? 'neutral' : net > 0 ? 'up' : 'down'
			return net > 0 ? 'up' : 'down'
		})()

		// Накопленное изменение «создано − решено − отменено» с начала периода
		// (авто-гранулярность). Начинаем с нуля на старте периода: 0 — точка
		// отсчёта, не размер очереди.
		const sorted = [...trend].sort((a, b) => a.date.localeCompare(b.date))
		let running = 0
		const balance: PeriodStats['balance'] = [{ date: from, value: 0, delta: 0 }]
		for (const point of sorted) {
			const delta = point.created - point.resolved - point.cancelled
			running += delta
			balance.push({ date: point.date, value: running, delta })
		}
		// Если последняя точка не совпадает с концом периода, доводим линию до конца.
		const last = balance[balance.length - 1]
		if (last && last.date < to) {
			balance.push({ date: to, value: last.value, delta: 0 })
		}

		return {
			days,
			workingDays: wd,
			total,
			resolved,
			cancelled,
			net,
			netWorkDays,
			netTone,
			maxCreated: summary?.maxCreatedPerDay ?? 0,
			maxCreatedDay: summary?.maxCreatedDay ?? '',
			maxResolved: summary?.maxResolvedPerDay ?? 0,
			maxResolvedDay: summary?.maxResolvedDay ?? '',
			balance,
		}
	}, [from, to, summary, trend, workingDays])

	return { data, stats }
}

export { parseDate }
