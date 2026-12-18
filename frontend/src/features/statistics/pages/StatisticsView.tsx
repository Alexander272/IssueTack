import { useCallback, useMemo, useState, type FC } from 'react'
import { Box, Grid, Stack, Typography } from '@mui/material'
import { useSearchParams } from 'react-router'
import dayjs from 'dayjs'

import type { DateRange } from '@/components/Period/types'
import type {
	IStatisticsAgeBucket,
	IStatisticsFilter,
	IStatisticsRefinements,
	StatisticsDrilldownDimension,
	StatisticsDrilldownRing,
} from '../types/statistics'
import type { IDonutBucket } from '../components/NestedDonut'
import { useAppSelector } from '@/hooks/redux'
import { getIsManager, getCurrentCapabilities } from '@/features/user/userSlice'
import { PeriodPicker } from '@/components/Period/Period'
import { getPresetDates } from '@/components/Period/utils'
import { useGetTicketStatisticsQuery } from '../statisticsApiSlice'
import { KpiCards } from '../components/KpiCards'
import { KpiTicketsModal } from '../components/KpiTicketsModal'
import { TrendChart } from '../components/TrendChart'
import { AgeBucketsCard, FirstResponseCard } from '../components/AgeResponseCards'
import { StatusChart } from '../components/StatusChart'
import { BreakdownChart } from '../components/BreakdownChart'
import { ExecutorWorkloadChart } from '../components/ExecutorWorkloadChart'
import { OwnerWorkloadChart } from '../components/OwnerWorkloadChart'
import { StatisticsTicketsModal } from '../components/StatisticsTicketsModal'
import { DEFAULT_TOP_N } from '../components/TopNSelect'
import { StatisticsFilters } from '../components/StatisticsFilters'
import { STATUS_MAP } from '@/features/tasks/constants/taskMaps'
import { useGetProductionCalendarQuery } from '@/features/calendar/calendarApiSlice'
import { countWorkingDaysInclusive } from '@/features/tasks/utils/workDays'
import { EquipmentStatsView } from '../components/EquipmentStatsView'
import { LicensesStatsView } from '../components/LicensesStatsView'

// refinementKeys — имена query-параметров URL, в которых хранится состояние панели
// фильтров. Повторяющиеся параметры (?assigneeId=a&assigneeId=b) сохраняют
// мультивыбор и делают ссылку на отфильтрованный вид шарящейся.
const refinementKeys: (keyof IStatisticsRefinements)[] = ['assigneeId', 'categoryId', 'groupId', 'siteId']

// IDrilldown — выбранный сектор диаграммы: разрез, сущность и кольцо. Пока он
// задан, поверх статистики открыт список заявок (StatisticsTicketsModal).
// Для разреза age bucketId пуст, сущность задаётся ageBucket-ключом корзины.
interface IDrilldown {
	dimension: StatisticsDrilldownDimension
	bucketId: string
	bucketName: string
	ring: StatisticsDrilldownRing
	ageBucket?: string
}

interface IKpiDrilldown {
	type: 'kpi'
	cardKey: 'total' | 'active' | 'overdue' | 'resolved'
	filter?: IStatisticsFilter
}

type Drilldown = IDrilldown | IKpiDrilldown | null

export const StatisticsView: FC = () => {
	const isManager = useAppSelector(getIsManager)
	const [range, setRange] = useState<DateRange>(() => getPresetDates('month', 'month', 1))
	// Сколько исполнителей/заказчиков показывать в донат-диаграммах; хвост
	// сворачивается в «Прочие» (см. NestedDonut).
	const [topNAssignee, setTopNAssignee] = useState(DEFAULT_TOP_N)
	const [topNOwner, setTopNOwner] = useState(DEFAULT_TOP_N)
	const [drilldown, setDrilldown] = useState<Drilldown>(null)
	const [searchParams, setSearchParams] = useSearchParams()

	// Вкладки статистики: tickets (по умолчанию), equipment и licenses —
	// доступны только пользователю с isRealmAdmin (getCurrentCapabilities).
	// Пока capabilities не загружены, вкладка из URL не применяется.
	const capabilities = useAppSelector(getCurrentCapabilities)
	const isRealmAdmin = capabilities.isRealmAdmin === true
	const tabParam = searchParams.get('tab')
	const tab: 'tickets' | 'equipment' | 'licenses' =
		isRealmAdmin && (tabParam === 'equipment' || tabParam === 'licenses') ? tabParam : 'tickets'

	const setTab = useCallback(
		(t: 'tickets' | 'equipment' | 'licenses') => {
			const next = new URLSearchParams(searchParams)
			if (t === 'tickets') {
				next.delete('tab')
			} else {
				next.set('tab', t)
			}
			setSearchParams(next, { replace: true })
		},
		[searchParams, setSearchParams],
	)

	// Показывать ли карточку «Просроченные» — по умолчанию скрыта, включается кликом.
	const [showOverdue, setShowOverdue] = useState(false)

	const toggleOverdue = () => setShowOverdue(prev => !prev)

	const refinements = useMemo<IStatisticsRefinements>(
		() => ({
			assigneeId: searchParams.getAll('assigneeId'),
			categoryId: searchParams.getAll('categoryId'),
			groupId: searchParams.getAll('groupId'),
			siteId: searchParams.getAll('siteId'),
		}),
		[searchParams],
	)

	const updateRefinements = useCallback(
		(patch: Partial<IStatisticsRefinements>) => {
			const next = new URLSearchParams(searchParams)
			for (const [key, ids] of Object.entries(patch) as [keyof IStatisticsRefinements, string[]][]) {
				next.delete(key)
				;(ids ?? []).forEach(id => next.append(key, id))
			}
			setSearchParams(next, { replace: true })
		},
		[searchParams, setSearchParams],
	)

	const resetRefinements = useCallback(() => {
		const next = new URLSearchParams(searchParams)
		refinementKeys.forEach(key => next.delete(key))
		setSearchParams(next, { replace: true })
	}, [searchParams, setSearchParams])

	const query = useMemo<IStatisticsFilter>(() => {
		const params: IStatisticsFilter = {
			from: dayjs(range.startDate).format('YYYY-MM-DD'),
			to: dayjs(range.endDate).format('YYYY-MM-DD'),
		}
		refinementKeys.forEach(key => {
			if (refinements[key].length) params[key] = refinements[key]
		})
		return params
	}, [range, refinements])

	const { data, isFetching } = useGetTicketStatisticsQuery(query)
	const stats = data?.data
	const { data: calendarData } = useGetProductionCalendarQuery()
	const calendar = calendarData?.data ?? null
	const workingDays = useMemo(() => {
		// Считаем рабочие дни в выбранном периоде (тот же диапазон, что и totals),
		// чтобы числитель и знаменатель среднего относились к одному периоду.
		const count = countWorkingDaysInclusive(query.from, query.to, calendar)
		return count > 0 ? count : 0
	}, [query.from, query.to, calendar])

	const assigneeBuckets = useMemo<IDonutBucket[]>(
		() =>
			(stats?.workload ?? []).map(item => ({
				id: item.userId,
				name: item.name,
				total: item.activeTasks + item.closedTasks + item.activeSubtasks + item.closedSubtasks,
				active: item.activeTasks + item.activeSubtasks,
			})),
		[stats?.workload],
	)
	const ownerBuckets = useMemo<IDonutBucket[]>(() => stats?.byOwner ?? [], [stats?.byOwner])

	const openOwner = useCallback(
		(bucketId: string, ring: StatisticsDrilldownRing) => {
			const name = ownerBuckets.find(bucket => bucket.id === bucketId)?.name ?? ''
			setDrilldown({ dimension: 'owner', bucketId, bucketName: name, ring })
		},
		[ownerBuckets],
	)

	// Клик по столбцу workload: ring = 'active' | 'closed' (совпадает с API)
	const openAssigneeWorkload = useCallback(
		(bucketId: string, ring: 'active' | 'closed') => {
			const name = assigneeBuckets.find(bucket => bucket.id === bucketId)?.name ?? ''
			setDrilldown({ dimension: 'assignee', bucketId, bucketName: name, ring: ring as StatisticsDrilldownRing })
		},
		[assigneeBuckets],
	)

	const openCategory = useCallback(
		(bucketId: string) => {
			const name = stats?.byCategory?.find(bucket => bucket.id === bucketId)?.name ?? ''
			setDrilldown({ dimension: 'category', bucketId, bucketName: name, ring: '' })
		},
		[stats?.byCategory],
	)

	const openSite = useCallback(
		(bucketId: string) => {
			const name = stats?.bySite?.find(bucket => bucket.id === bucketId)?.name ?? ''
			setDrilldown({ dimension: 'site', bucketId, bucketName: name, ring: '' })
		},
		[stats?.bySite],
	)

	const openGroup = useCallback(
		(bucketId: string) => {
			const name = stats?.byGroup?.find(bucket => bucket.id === bucketId)?.name ?? ''
			setDrilldown({ dimension: 'group', bucketId, bucketName: name, ring: '' })
		},
		[stats?.byGroup],
	)

	const openStatus = useCallback((status: string) => {
		const name = STATUS_MAP[status as 'open']?.label ?? status
		setDrilldown({ dimension: 'status', bucketId: status, bucketName: name, ring: '' })
	}, [])

	const openAgeBucket = useCallback((bucket: IStatisticsAgeBucket) => {
		setDrilldown({
			dimension: 'age',
			bucketId: '',
			bucketName: bucket.label,
			ring: '',
			ageBucket: bucket.key,
		})
	}, [])

	const openKpi = useCallback(
		(cardKey: 'total' | 'active' | 'overdue' | 'resolved', filterOverride?: IStatisticsFilter) => {
			setDrilldown({ type: 'kpi', cardKey, filter: filterOverride })
		},
		[],
	)

	return (
		<Box sx={{ flexGrow: 1, overflow: 'auto', p: 2 }}>
			<Box
				sx={{
					display: 'flex',
					flexWrap: 'wrap',
					flexDirection: { xs: 'column', sm: 'row' },
					justifyContent: 'space-between',
					alignItems: { xs: 'flex-start', sm: 'center' },
					gap: { xs: 2, sm: 1 },
					mb: 3,
				}}
			>
				<Box sx={{ flexGrow: { xs: 0, sm: 1 } }}>
					<Typography variant='h5' sx={{ fontWeight: 'bold', color: '#1f2937' }}>
						Статистика
					</Typography>
					<Typography
						variant='body2'
						sx={{
							color: '#6b7280',
							display: { xs: 'none', sm: 'block' },
							cursor: 'pointer',
							userSelect: 'none',
							width: 'fit-content',
						}}
						onClick={toggleOverdue}
					>
						Показатели заявок за выбранный период
						<Box
							component='span'
							sx={{
								ml: 1,
								fontSize: '0.75rem',
								color: showOverdue ? '#16a34a' : '#9ca3af',
								opacity: showOverdue ? 1 : 0.6,
							}}
						>
							{showOverdue ? '✓' : '•'}
						</Box>
					</Typography>
				</Box>
				{tab === 'tickets' && (
					<>
						<PeriodPicker value={range} onChange={setRange} />
						<StatisticsFilters
							value={refinements}
							onChange={updateRefinements}
							onReset={resetRefinements}
							isManager={isManager}
						/>
					</>
				)}
			</Box>

			{isRealmAdmin && (
				<Box sx={{ display: 'flex', gap: 2, mb: 2 }}>
					{(['tickets', 'equipment', 'licenses'] as const).map(t => (
						<Typography
							key={t}
							sx={{
								cursor: 'pointer',
								userSelect: 'none',
								px: 1.5,
								fontWeight: tab === t ? 'bold' : 'normal',
								color: tab === t ? '#1f2937' : '#6b7280',
								borderBottom: tab === t ? '2px solid #2196f3' : '2px solid transparent',
							}}
							onClick={() => setTab(t)}
						>
							{t === 'tickets' ? 'Заявки' : t === 'equipment' ? 'Оборудование' : 'Лицензии'}
						</Typography>
					))}
				</Box>
			)}

			{tab === 'tickets' && (
				<>
			<KpiCards
				summary={stats?.summary}
				isLoading={isFetching}
				onCardClick={openKpi}
				showOverdue={showOverdue}
				from={query.from}
				to={query.to}
				workingDays={workingDays}
			/>

			<Grid container spacing={2} sx={{ mb: 2 }}>
				<Grid size={{ xs: 12, lg: 8 }}>
					<TrendChart
						points={stats?.trend ?? []}
						from={query.from}
						to={query.to}
						isLoading={isFetching}
						onCreatedDayClick={date => openKpi('total', { ...query, from: date, to: date })}
						onResolvedDayClick={date => openKpi('resolved', { ...query, from: date, to: date })}
					/>
				</Grid>
				<Grid size={{ xs: 12, lg: 4 }}>
					<StatusChart
						buckets={stats?.byStatus ?? []}
						summary={stats?.summary}
						trend={stats?.trend ?? []}
						from={query.from}
						to={query.to}
						isLoading={isFetching}
						workingDays={workingDays}
						onBarClick={openStatus}
						onCreatedDayClick={date => openKpi('total', { ...query, from: date, to: date })}
						onResolvedDayClick={date => openKpi('resolved', { ...query, from: date, to: date })}
					/>
				</Grid>
			</Grid>

			{/* Возраст активных и первая реакция — как карточка «Просроченные»:
			    по умолчанию скрыты, включаются тем же тогглoм по подзаголовку. */}
			{showOverdue && (
				<Grid container spacing={2} sx={{ mb: 2 }}>
					<Grid size={{ xs: 12, lg: 6 }}>
						<AgeBucketsCard buckets={stats?.ageBuckets ?? []} isLoading={isFetching} onBucketClick={openAgeBucket} />
					</Grid>
					<Grid size={{ xs: 12, lg: 6 }}>
						<FirstResponseCard firstResponse={stats?.firstResponse} isLoading={isFetching} />
					</Grid>
				</Grid>
			)}

			{isManager ? (
				<Grid container spacing={2} sx={{ mb: 2 }}>
					{/* Левая колонка: длинный график по категориям */}
					<Grid size={{ xs: 12, md: 6 }}>
						<BreakdownChart
							title='По категориям'
							buckets={stats?.byCategory ?? []}
							isLoading={isFetching}
							onBarClick={openCategory}
						/>
					</Grid>

					{/* Правая колонка: два компактных графика друг под другом */}
					<Grid size={{ xs: 12, md: 6 }}>
						<Stack spacing={2}>
							<BreakdownChart
								title='По площадкам'
								buckets={stats?.bySite ?? []}
								color='#27b05c'
								isLoading={isFetching}
								onBarClick={openSite}
							/>
							<BreakdownChart
								title='По группам'
								buckets={stats?.byGroup ?? []}
								color='#ff9800'
								isLoading={isFetching}
								onBarClick={openGroup}
							/>
						</Stack>
					</Grid>
				</Grid>
			) : (
				<Grid container spacing={2}>
					<Grid size={{ xs: 12, md: 6 }}>
						<BreakdownChart
							title='По категориям'
							buckets={stats?.byCategory ?? []}
							isLoading={isFetching}
							onBarClick={openCategory}
						/>
					</Grid>
					<Grid size={{ xs: 12, md: 6 }}>
						<BreakdownChart
							title='По площадкам'
							buckets={stats?.bySite ?? []}
							color='#27b05c'
							isLoading={isFetching}
							onBarClick={openSite}
						/>
					</Grid>
				</Grid>
			)}

			{isManager && (
				<Grid container spacing={2}>
					<Grid size={{ xs: 12, lg: 6 }}>
						<ExecutorWorkloadChart
							title='Нагрузка исполнителей'
							buckets={stats?.workload ?? []}
							topN={topNAssignee}
							onTopNChange={setTopNAssignee}
							isLoading={isFetching}
							onBarClick={openAssigneeWorkload}
						/>
					</Grid>
					<Grid size={{ xs: 12, lg: 6 }}>
						<OwnerWorkloadChart
							title='Задачи от заказчиков'
							buckets={ownerBuckets}
							topN={topNOwner}
							onTopNChange={setTopNOwner}
							isLoading={isFetching}
							onBarClick={openOwner}
						/>
					</Grid>
				</Grid>
			)}

			</>
			)}

			{tab === 'equipment' && <EquipmentStatsView />}
			{tab === 'licenses' && <LicensesStatsView />}

			{drilldown &&
				('type' in drilldown && drilldown.type === 'kpi' ? (
					<KpiTicketsModal
						cardKey={(drilldown as IKpiDrilldown).cardKey}
						filter={(drilldown as IKpiDrilldown).filter ?? query}
						onClose={() => setDrilldown(null)}
					/>
				) : (
					<StatisticsTicketsModal
						dimension={(drilldown as IDrilldown).dimension}
						bucketId={(drilldown as IDrilldown).bucketId}
						bucketName={(drilldown as IDrilldown).bucketName}
						ring={(drilldown as IDrilldown).ring}
						ageBucket={(drilldown as IDrilldown).ageBucket}
						filter={query}
						onClose={() => setDrilldown(null)}
					/>
				))}
		</Box>
	)
}
