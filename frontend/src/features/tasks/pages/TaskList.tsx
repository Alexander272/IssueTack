import { useState, useCallback, useMemo, useEffect } from 'react'
import { Box, Button, Typography, Tab, Tabs, useTheme } from '@mui/material'
import { useNavigate, useSearchParams } from 'react-router'
import { ArchiveIcon, InboxIcon, PlusIcon } from 'lucide-mui'

import type { FilterValues } from '../components/filters'
import type { ITaskFilter } from '../types/task'
import { PermRules } from '@/features/access/constants/permissions'
import { statusOptionsFor, TASKS_PAGE_SIZE } from '../constants/taskMaps'
import { useAppSelector } from '@/hooks/redux'
import { useDebounce } from '@/hooks/useDebounce'
import { useCan } from '@/features/access/utils/can'
import { clampHiddenFields } from '../utils/clampFilters'
import { getHasNoGroups, getIsManager } from '@/features/user/userSlice'
import { TaskFilters } from '../components/filters'
import { TaskListView, useTabbedSort, useTaskTableSettings } from '../components/Table'
import { TaskCreateModal } from '../components/TaskCreateModal'

type Mode = 'created' | 'created_or_owned' | 'assigned'
type Tab = 'active' | 'archive'

type Props = {
	mode?: Mode
}

// Сортировка у вкладок разная: на «Активных» по сроку (колонка есть), в «Архиве» —
// по дате закрытия, потому что срок там не показывается и задавать им порядок странно.
const DEFAULT_SORTS: Record<Tab, string> = {
	active: 'dueDate_asc',
	archive: 'closedAt_desc',
}

const DEFAULT_FILTERS: FilterValues = {
	search: '',
	groupBy: 'site',
	groupEnabled: true,

	ticketNumber: undefined,
	ownerId: undefined,
	siteIds: undefined,
	dueDateFrom: undefined,
	dueDateTo: undefined,
	priorities: undefined,
	assigneeId: undefined,
	statuses: undefined,
	duplicates: undefined,
	equipmentId: undefined,
}

// UUID-параметр приходит только из ссылки (из UI такой фильтр не выбрать), то есть
// может быть подправлен руками: битое значение иначе уходит на бэкенд и падает
// разбором uuid в 400 с несбрасываемым тостом. Такое значение молча игнорируем.
const UUID_RE = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i

const PAGE_TITLE: Record<Mode, string> = {
	created: 'Заявки',
	created_or_owned: 'Заявки',
	assigned: 'Мои задачи',
}

const PAGE_DESC: Record<Mode, string> = {
	created: 'Созданные вами заявки',
	created_or_owned: 'Созданные вами заявки и заявки, где вы заказчик',
	assigned: 'Задачи, назначенные лично или группам',
}

export const TaskList = ({ mode = 'created' }: Props) => {
	const { palette } = useTheme()
	const canCreate = useCan(PermRules.Tasks.Write)
	const isManager = useAppSelector(getIsManager)
	const hasNoGroups = useAppSelector(getHasNoGroups)
	const navigate = useNavigate()
	const [searchParams] = useSearchParams()

	// Фильтр по оборудованию приходит ссылкой (?equipmentId=…, кнопка «Показать все»
	// в карточке единицы) и живёт в адресе, а не в localStorage: сохранённый фильтр
	// с прошлого визита к другому оборудованию пользователю не нужен. Название для
	// подписи чипа тоже едет ссылкой (equipmentName) — отдельный запрос за единицей
	// ради подписи тянул бы за собой право equipment:read, которого у читателя
	// списка может не быть.
	const rawEquipmentId = searchParams.get('equipmentId')
	const urlEquipmentId = rawEquipmentId && UUID_RE.test(rawEquipmentId) ? rawEquipmentId : undefined
	const urlEquipmentName = searchParams.get('equipmentName') ?? undefined
	// Фильтр по исполнителю приходит ссылкой (из палитры глобального поиска:
	// «Люди» ведёт на список задач человека). UUID-валидация — как у equipmentId.
	const rawAssigneeId = searchParams.get('assigneeId')
	const urlAssigneeId = rawAssigneeId && UUID_RE.test(rawAssigneeId) ? rawAssigneeId : undefined

	// Режим списка: «Показать все» из карточки оборудования ведёт сюда за всеми
	// заявками единицы, а страница по умолчанию ограничивает выборку своим режимом
	// (mode=created — «созданные вами»). При активном фильтре по оборудованию режим
	// не отправляем, чтобы список совпадал с блоком в карточке. Обход ничего не
	// открывает сверх доступа: без режима бэкенд по-прежнему отдаёт только заявки
	// своих групп и внегрупповые на себя, а начальнику области — его реалм.
	const listMode: Mode | undefined = urlEquipmentId ? undefined : mode
	const statusMode = listMode === 'assigned' ? 'assigned' : 'default'

	// Заголовок и подпись при активном фильтре по оборудованию тоже меняются:
	// «Заявки — Созданные вами заявки» над чужими заявками вводили бы в заблуждение.
	const title = urlEquipmentId ? 'Заявки по оборудованию' : PAGE_TITLE[mode]
	const desc = urlEquipmentId
		? (urlEquipmentName ?? 'Все заявки по этой единице, доступные вам')
		: isManager && mode !== 'assigned'
			? 'Все доступные заявки'
			: PAGE_DESC[mode]

	const STORAGE_KEY = `@issueTrack/taskFilters_${mode}`
	const SORTS_KEY = `@issueTrack/taskSorts_${mode}`

	// clampStatuses — фильтр по статусам должен уметься во вкладку: сохранённые
	// в localStorage статусы, которых на текущей вкладке уже нет (например «Решены»
	// в «Мои задачи» после переноса в архив), выкидываем — иначе висящий чип
	// в фильтре даёт всегда пустой список.
	const clampStatuses = (f: FilterValues, isArchiveTab: boolean): FilterValues => {
		const allowed = new Set(statusOptionsFor(isArchiveTab, statusMode))
		const statuses = f.statuses?.filter(s => allowed.has(s))
		if (statuses === undefined) return f
		if (statuses.length === (f.statuses?.length ?? -1)) return f
		return { ...f, statuses }
	}

	// clampHiddenFields — для обычного пользователя без групп скрываем группировку и фильтры целиком.
	const clampFilters = useCallback(
		(f: FilterValues): FilterValues =>
			clampHiddenFields(f, { hasNoGroups, defaults: DEFAULT_FILTERS, mode: 'all' }),
		[hasNoGroups],
	)

	const loadFilters = (): FilterValues => {
		try {
			const saved = localStorage.getItem(STORAGE_KEY)
			if (saved) {
				const parsed = { ...DEFAULT_FILTERS, ...JSON.parse(saved) } as FilterValues & { sort?: unknown }
				// Сортировка переехала в отдельный ключ по вкладкам (useTabbedSort);
				// старый sort в фильтрах больше не нужен.
				delete parsed.sort
				return clampFilters(clampStatuses(parsed, false))
			}
		} catch {
			/* ignore */
		}
		return DEFAULT_FILTERS
	}

	const [filters, setFilters] = useState<FilterValues>(() => {
		const base = loadFilters()
		if (urlEquipmentId) return { ...base, equipmentId: urlEquipmentId }
		if (urlAssigneeId) return { ...base, assigneeId: urlAssigneeId }
		return base
	})
	const [createOpen, setCreateOpen] = useState(false)
	const [page, setPage] = useState(0)
	const [tab, setTab] = useState<Tab>('active')
	// Сортировка живёт отдельно от фильтров и запоминается по вкладкам: порядок
	// «Активных» не должен задавать список «Архива» (у них разные колонки).
	const { sort, setSort, resetSort } = useTabbedSort(tab, SORTS_KEY, DEFAULT_SORTS, {
		storageKey: STORAGE_KEY,
		tab: 'active',
	})
	// Настройки таблицы (колонки/ширины/описание) живут отдельно от фильтров,
	// поэтому «Сбросить фильтры» их не сбрасывает.
	const tableSettings = useTaskTableSettings()

	const isArchive = tab === 'archive'

	// Роль пользователя могла стать «без групп» при смене реалма: скрытые фильтры
	// не вычищаем из состояния (иначе setState в эффекте), а отдаём производное
	// значение — в запрос и в UI уходит уже очищенный набор.
	// Фильтр «только дубли» доступен только в архиве: на активной вкладке его
	// нельзя ни включить, ни увидеть чип, поэтому он не должен оставаться
	// невидимым и резать список (состояние сохраняем, чтобы вернуть его в архиве).
	const effectiveFilters = useMemo(
		() => (isArchive ? clampFilters(filters) : { ...clampFilters(filters), duplicates: undefined }),
		[filters, clampFilters, isArchive],
	)

	// Ссылку на другое оборудование можно открыть поверх уже смонтированного списка
	// (возврат по истории к ссылке с оборудованием) — адрес остаётся источником правды.
	// Синхронизируем состояние прямо в рендере, а не эффектом: это штатный способ
	// подстроить state под изменившийся вход, без лишней отрисовки.
	const [syncedEquipmentId, setSyncedEquipmentId] = useState(urlEquipmentId)
	if (syncedEquipmentId !== urlEquipmentId) {
		setSyncedEquipmentId(urlEquipmentId)
		setFilters(prev => (prev.equipmentId === urlEquipmentId ? prev : { ...prev, equipmentId: urlEquipmentId }))
		setPage(0)
	}

	const [syncedAssigneeId, setSyncedAssigneeId] = useState(urlAssigneeId)
	if (syncedAssigneeId !== urlAssigneeId) {
		setSyncedAssigneeId(urlAssigneeId)
		setFilters(prev => (prev.assigneeId === urlAssigneeId ? prev : { ...prev, assigneeId: urlAssigneeId }))
		setPage(0)
	}

	// В localStorage едет всё, кроме фильтров по ссылке (?equipmentId=…,
	// ?assigneeId=…): они приходят ссылкой и не должны «прилипать» к списку
	// после ухода со страницы.
	useEffect(() => {
		const saved: Partial<FilterValues> = { ...filters }
		delete saved.equipmentId
		delete saved.assigneeId
		localStorage.setItem(STORAGE_KEY, JSON.stringify(saved))
	}, [filters, STORAGE_KEY])

	// Статусы, доступные на текущей вкладке: на «Активных» нет закрытых/отменённых,
	// на «Мои задачи» (assigned) — и решённых (они ушли в архив).
	const statusOptions = useMemo(() => statusOptionsFor(isArchive, statusMode), [isArchive, statusMode])

	// Сетевой запрос дебаунсится, чтобы не долбить бэкенд на каждое нажатие
	// клавиши в поиске; сам инпут фильтров остаётся мгновенным.
	const debouncedSearch = useDebounce(filters.search, 300)

	const numberFilter = filters.ticketNumber ? Number(filters.ticketNumber) : NaN

	const queryFilter: ITaskFilter = useMemo(
		() => ({
			number: Number.isNaN(numberFilter) ? undefined : numberFilter,
			ownerId: effectiveFilters.ownerId ?? undefined,
			assigneeId: effectiveFilters.assigneeId ?? undefined,
			siteIds: effectiveFilters.siteIds?.length ? effectiveFilters.siteIds : undefined,
			priorities: effectiveFilters.priorities?.length ? effectiveFilters.priorities : undefined,
			statuses: effectiveFilters.statuses?.length ? effectiveFilters.statuses : undefined,
			dueDateFrom: effectiveFilters.dueDateFrom || undefined,
			dueDateTo: effectiveFilters.dueDateTo || undefined,
			equipmentId: effectiveFilters.equipmentId || undefined,
			search: debouncedSearch || undefined,
			sort,
			mode: listMode,
			archived: isArchive || undefined,
			// Дубли всегда закрыты, поэтому фильтр имеет смысл только в архиве.
			duplicates: isArchive && effectiveFilters.duplicates ? true : undefined,
			// Deep link по оборудованию (?equipmentId=…): список «все заявки единицы» —
			// история включает закрытые, поэтому на вкладке «Активные» (по умолчанию) статус
			// отключаем целиком (`allStatuses`), а ручное переключение на «Архив» снимает
			// его обратно — вкладка работает как обычно после явного выбора.
			allStatuses: urlEquipmentId && !isArchive ? true : undefined,
			limit: isArchive ? TASKS_PAGE_SIZE : undefined,
			offset: isArchive ? page * TASKS_PAGE_SIZE : undefined,
		}),
		[effectiveFilters, listMode, page, isArchive, numberFilter, debouncedSearch, urlEquipmentId, sort],
	)

	// Название единицы для чипа фильтра: едет в ссылке, чтобы не тянуть запрос.
	const equipmentLabel = urlEquipmentId ? urlEquipmentName : undefined

	// Фильтры по ссылке (?equipmentId=…, ?assigneeId=…): снятие чипа должно
	// убрать и параметры адреса, иначе возврат к ссылке/перезагрузка снова их включит.
	// Проверяем наличие в адресе (а не принятый фильтр): так же чистится и битый параметр.
	const dropUrlParams = useCallback(() => {
		if (!searchParams.has('equipmentId') && !searchParams.has('equipmentName') && !searchParams.has('assigneeId')) return
		const next = new URLSearchParams(searchParams)
		next.delete('equipmentId')
		next.delete('equipmentName')
		next.delete('assigneeId')
		navigate({ search: next.toString() }, { replace: true })
	}, [navigate, searchParams])

	const handleFilterChange = useCallback(
		(patch: Partial<FilterValues>) => {
			setFilters(prev => ({ ...prev, ...patch }))
			setPage(0)
			if (
				('equipmentId' in patch && !patch.equipmentId) ||
				('assigneeId' in patch && !patch.assigneeId)
			) {
				dropUrlParams()
			}
		},
		[dropUrlParams],
	)

	const handleReset = useCallback(() => {
		setFilters(DEFAULT_FILTERS)
		setPage(0)
		resetSort()
		localStorage.removeItem(STORAGE_KEY)
		dropUrlParams()
	}, [STORAGE_KEY, dropUrlParams, resetSort])

	// Смена сортировки меняет порядок строк, поэтому архивную пагинацию
	// возвращаем на первую страницу — иначе пользователь остаётся на «странице 3»
	// уже другого списка.
	const handleSortChange = useCallback(
		(value: string) => {
			setSort(value)
			setPage(0)
		},
		[setSort],
	)

	const handlePageChange = useCallback((p: number) => setPage(p - 1), [])

	return (
		<Box sx={{ p: { xs: 2, sm: 3 } }}>
			<Box
				sx={{
					display: 'flex',
					flexDirection: { xs: 'column', sm: 'row' },
					justifyContent: 'space-between',
					alignItems: { xs: 'flex-start', sm: 'center' },
					gap: { xs: 2, sm: 0 },
					mb: 1,
				}}
			>
				<Box>
					<Typography variant='h5' sx={{ fontWeight: 700, color: '#1f2937' }}>
						{title}
					</Typography>
					<Typography variant='body2' sx={{ color: '#6b7280', display: { xs: 'none', sm: 'block' } }}>
						{desc}
					</Typography>
				</Box>
				{mode !== 'assigned' && canCreate && (
					<Button
						variant='outlined'
						sx={{
							borderRadius: '8px',
							textTransform: 'none',
							background: '#fff',
							width: { xs: '100%', sm: 'auto' },
						}}
						onClick={() => setCreateOpen(true)}
					>
						<PlusIcon sx={{ color: palette.primary.main, fontSize: 16, mr: 1.5 }} />
						Создать заявку
					</Button>
				)}
			</Box>

			<Tabs
				value={tab}
				onChange={(_, v: Tab) => {
					setTab(v)
					setPage(0)
					setFilters(prev => clampStatuses(prev, v === 'archive'))
				}}
				sx={{
					mb: 2,
					borderBottom: '1px solid #e5e7eb',
				}}
			>
				<Tab
					value='active'
					label='Активные задачи'
					iconPosition='start'
					icon={<InboxIcon sx={{ fontSize: 14 }} />}
				/>
				<Tab value='archive' label='Архив' iconPosition='start' icon={<ArchiveIcon sx={{ fontSize: 14 }} />} />
			</Tabs>

			<TaskFilters
				filters={effectiveFilters}
				onChange={handleFilterChange}
				onReset={handleReset}
				hideGrouping={isArchive || hasNoGroups}
				hideFilters={hasNoGroups}
				statusOptions={statusOptions}
				equipmentLabel={equipmentLabel}
				isArchive={isArchive}
				tableSettings={tableSettings}
			/>

			<TaskListView
				filters={queryFilter}
				isArchive={isArchive}
				groupBy={effectiveFilters.groupBy}
				groupEnabled={!isArchive && effectiveFilters.groupEnabled}
				sort={sort}
				onSortChange={handleSortChange}
				page={page}
				onPageChange={handlePageChange}
				settings={tableSettings.settings}
			/>

			<TaskCreateModal open={createOpen} onClose={() => setCreateOpen(false)} />
		</Box>
	)
}
