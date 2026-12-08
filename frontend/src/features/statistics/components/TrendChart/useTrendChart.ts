import { useMemo, useState } from 'react'

import type { ITrendPoint } from '../../types/statistics'
import type { IProductionCalendar } from '@/features/calendar/types'
import { buildDayLabels, buildOffDays, buildTrendData } from './model'
import type { ChartMode } from './utils'

type Params = {
	points: ITrendPoint[]
	from: string
	to: string
	calendar?: IProductionCalendar | null
	onCreatedDayClick?: (date: string) => void
	onResolvedDayClick?: (date: string) => void
}

export function useTrendChart({ points, from, to, calendar, onCreatedDayClick, onResolvedDayClick }: Params) {
	const [mode, setMode] = useState<ChartMode | null>(null)

	const data = useMemo(() => buildTrendData(points, from, to), [points, from, to])
	const offDays = useMemo(() => buildOffDays(data, calendar ?? null), [data, calendar])
	const offDayByKey = useMemo(() => new Map(offDays.map(d => [d.key, d.kind])), [offDays])
	const labelsByKey = useMemo(() => buildDayLabels(data), [data])

	const isDayMode = data.mode === 'day'
	const hasHoliday = offDays.some(day => day.kind === 'holiday')
	const effectiveMode: ChartMode = isDayMode ? (mode ?? (data.keys.length <= 14 ? 'bar' : 'line')) : 'line'

	const handleBarClick = (_event: unknown, item: { dataIndex?: number; seriesId?: string | number }) => {
		if (data.mode !== 'day' || item.dataIndex == null) return
		const key = data.keys[item.dataIndex]
		if (!key) return
		if (item.seriesId === 'resolved') onResolvedDayClick?.(key)
		else onCreatedDayClick?.(key)
	}

	const handleAxisClick = (_event: unknown, params: { dataIndex?: number | null } | null) => {
		if (data.mode !== 'day' || params?.dataIndex == null) return
		const key = data.keys[params.dataIndex]
		if (!key) return
		// По клику на ось/область дня открываем "создано" за день (основной вопрос: что пришло в этот день).
		onCreatedDayClick?.(key)
	}

	const isEmpty = data.mode === 'day' ? data.keys.length === 0 : data.dates.length === 0

	return {
		data,
		offDays,
		offDayByKey,
		labelsByKey,
		isDayMode,
		isEmpty,
		hasHoliday,
		effectiveMode,
		setMode,
		handleBarClick,
		handleAxisClick,
	}
}
