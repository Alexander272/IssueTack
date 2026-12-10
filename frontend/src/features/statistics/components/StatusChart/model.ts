import type { TicketStatus } from '@/features/tasks/types/task'
import type { IStatisticsSummary, IStatusBucket, ITrendPoint } from '../../types/statistics'
import { ACTIVE_STATUSES, STATUS_MAP } from '@/features/tasks/constants/taskMaps'
import { getChartColorFromText } from '../../utils/color'

export interface StatusChartProps {
	buckets: IStatusBucket[]
	summary?: IStatisticsSummary
	trend: ITrendPoint[]
	from: string
	to: string
	isLoading: boolean
	workingDays?: number
	onBarClick?: (status: string) => void
	onCreatedDayClick?: (date: string) => void
	onResolvedDayClick?: (date: string) => void
}

export type View = 'status' | 'period'

export type BalancePoint = { date: string; value: number; delta: number }

export type PeriodStats = {
	days: number
	workingDays: number
	total: number
	resolved: number
	cancelled: number
	net: number
	netWorkDays: number
	netTone: 'up' | 'down' | 'neutral'
	maxCreated: number
	maxCreatedDay: string
	maxResolved: number
	maxResolvedDay: string
	balance: BalancePoint[]
}

export const ORDER: TicketStatus[] = [...ACTIVE_STATUSES, 'resolved', 'closed', 'cancelled']

const fallbackColor = '#90a4ae'

// getChartColorFromText нормализует цвет до фиксированных S/L, сохраняя только
// тон HEX-фона статуса. У resolved (#E8F5E9) и closed (#C8E6C9) тон отличается
// на 3° — сектора совпадали. Поэтому для закрытых задаём светлоту явно: тот же
// зелёный, но заметно темнее решённых (как в бейдже статуса).
const STATUS_TONE: Partial<Record<TicketStatus, { saturation?: number; lightness?: number }>> = {
	closed: { saturation: 70, lightness: 38 },
}

export const statusColor = (status: TicketStatus) => {
	const hex = STATUS_MAP[status]?.bgColor
	if (!hex) return fallbackColor
	const tone = STATUS_TONE[status]
	return getChartColorFromText(hex, tone?.saturation, tone?.lightness)
}

export const statusLabel = (status: TicketStatus) => STATUS_MAP[status]?.label ?? status
