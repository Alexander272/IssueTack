export interface IStatisticsSubtasks {
	withSubtasks: number
	totalSubtasks: number
}

export interface IStatisticsSummary {
	total: number
	active: number
	overdue: number
	resolved: number
	// cancelled — отмены периода без решения: отмена после resolved учтена в resolved.
	cancelled: number
	totalPrev: number
	resolvedPrev: number
	maxCreatedPerDay: number
	maxCreatedDay: string
	maxResolvedPerDay: number
	maxResolvedDay: string
	subtasks: Record<KpiCardKey, IStatisticsSubtasks>
}

export type KpiCardKey = 'total' | 'active' | 'overdue' | 'resolved'

export interface IStatisticsBucket {
	id: string
	name: string
	count: number
}

export interface IStatusBucket {
	status: string
	count: number
}

export interface IWorkloadBucket {
	userId: string
	name: string
	activeTasks: number
	activeSubtasks: number
	closedTasks: number
	closedSubtasks: number
}

// IByOwnerBucket — разрез по заказчику. active/total нужны для двухкольцевой
// диаграммы: внутреннее кольцо — total, внешнее — активные и остальные.
export interface IByOwnerBucket {
	id: string
	name: string
	total: number
	active: number
}

export interface ITrendPoint {
	date: string
	created: number
	resolved: number
	// cancelled — отмены дня без решения (см. IStatisticsSummary.cancelled).
	cancelled: number
}

// Корзина возраста активных заявок (снимок на сейчас, без периода).
// key — машинный ключ корзины для drill-down (0-3 | 4-7 | 8-14 | 14+).
export interface IStatisticsAgeBucket {
	key: string
	label: string
	count: number
}

// Первая реакция: время от создания до первого перехода из «Новой» в работу.
export interface IStatisticsFirstResponse {
	avgHours: number
	medianHours: number
	responded: number
	unrespondedActive: number
}

export interface ITicketStatistics {
	summary: IStatisticsSummary
	trend: ITrendPoint[]
	byStatus: IStatusBucket[]
	byCategory: IStatisticsBucket[]
	byGroup: IStatisticsBucket[]
	bySite: IStatisticsBucket[]
	byOwner: IByOwnerBucket[]
	workload: IWorkloadBucket[]
	ageBuckets: IStatisticsAgeBucket[]
	firstResponse: IStatisticsFirstResponse
}

export type StatisticsGranularity = 'day' | 'week' | 'month'

// Разрез drill-down статистики: кого показать — исполнителя или заказчика.
export type StatisticsDrilldownDimension = 'assignee' | 'owner' | 'category' | 'site' | 'group' | 'status' | 'age'

// Кольцо диаграммы: пусто — внутреннее (все заявки), active — внешнее активное,
// closed — внешнее закрытое. Значения совпадают с параметром `ring` API.
export type StatisticsDrilldownRing = '' | 'active' | 'closed'

export interface IStatisticsFilter {
	from: string
	to: string
	granularity?: StatisticsGranularity
	assigneeId?: string[]
	categoryId?: string[]
	groupId?: string[]
	siteId?: string[]
}

// IStatisticsTicketsFilter — запрос списка заявок сектора диаграммы: тот же
// период и уточнения, что у агрегатов, плюс разрез (dim), человек (id) и кольцо.
export interface IStatisticsTicketsFilter extends IStatisticsFilter {
	dim: StatisticsDrilldownDimension
	id: string
	// ageBucket — корзина возраста при dim=age (0-3 | 4-7 | 8-14 | 14+).
	ageBucket?: string
	ring?: Exclude<StatisticsDrilldownRing, ''>
	limit?: number
	offset?: number
}

// IStatisticsRefinements — уточнения выборки без периода: то, чем управляет панель
// фильтров и что хранится в URL. Пустой массив означает «фильтр не задан».
export interface IStatisticsRefinements {
	assigneeId: string[]
	categoryId: string[]
	groupId: string[]
	siteId: string[]
}

export const emptyRefinements = (): IStatisticsRefinements => ({
	assigneeId: [],
	categoryId: [],
	groupId: [],
	siteId: [],
})
// --- Статистика оборудования и лицензий (вкладка tab=equipment|licenses) ---

export interface IStatCount {
	id: string
	name: string
	count: number
}

export interface IEquipmentStatItem {
	id: string
	name: string
	status: string
	typeId?: string | null
	typeName: string
	siteId?: string | null
	siteName: string
	responsible: string
	commissionedAt?: string | null
	warrantyUntil?: string | null
	isKit?: boolean
	ageBucket?: string
	serialNumber?: string | null
	inventoryNumber?: string | null
}

export interface IEquipmentStatistics {
	total: number
	byStatus: IStatCount[]
	byType: IStatCount[]
	bySite: IStatCount[]
	byResponsible: IStatCount[]
	byAge: IStatCount[]
	warrantySoon: number
	warrantyNotSpecified: number
}

export interface ILicenseStatItem {
	id: string
	name: string
	expiresAt?: string | null
	termMonths?: number | null
	totalSeats: number
	usedSeats: number
	categoryId?: string | null
	categoryName: string
	siteId?: string | null
	siteName: string
	status?: string
	vendor?: string
	edition?: string
	isDefective?: boolean
}

export interface IForecastPoint {
	month: string
	count: number
}

export interface ILicenseStatistics {
	total: number
	expired: number
	expiring30: number
	expiring90: number
	perpetual: number
	pending: number
	defective: number
	usedSeats: number
	freeSeats: number
	byStatus: IStatCount[]
	byCategory: IStatCount[]
	bySite: IStatCount[]
	byName: IStatCount[]
	forecast: IForecastPoint[]
}

export type EquipmentStatListDimension = 'status' | 'type' | 'site' | 'responsible' | 'age' | 'warranty'

export interface IEquipmentStatListParams {
	dim: EquipmentStatListDimension
	id?: string
	limit?: number
	offset?: number
	siteId?: string
}

export type LicenseStatListDimension = 'status' | 'category' | 'site' | 'name' | 'seat' | 'expireMonth'

export interface ILicenseStatListParams {
	dim: LicenseStatListDimension
	id?: string
	limit?: number
	offset?: number
	siteId?: string
}

// Параметры агрегатов (только siteId опционально).
export interface IEquipmentStatQueryParams {
	siteId?: string
}

export interface ILicenseStatQueryParams {
	siteId?: string
}
