import type { TicketStatus, Priority } from '../../types/task'
import type { GroupByField } from '../../constants/taskMaps'
import type { TaskTableSettingsState } from '../Table/tableSettings'

// Обычный вариант фильтра — id/подпись. У оборудования есть ещё вторая строка
// (место и номера) и строка для поиска по ним.
export interface FilterOption {
	id: string
	label: string
	details?: string
	search?: string
}

export interface FilterValues {
	sort: string
	search: string
	groupBy: GroupByField
	groupEnabled: boolean

	ticketNumber?: string
	ownerId?: string
	siteIds?: string[]
	dueDateFrom?: string
	dueDateTo?: string
	priorities?: Priority[]
	assigneeId?: string
	statuses?: TicketStatus[]
	/** Только дубли (закрытые заявки со ссылкой на основную). Доступно в архиве. */
	duplicates?: boolean
	// equipmentId — фильтр по оборудованию: deep-link (?equipmentId=…) или выбор в
	// фильтре (Popover/чип). Deep-link задаёт из URL, выбор — из UI.
	equipmentId?: string
}

export interface TaskFiltersProps {
	filters: FilterValues
	onChange: (patch: Partial<FilterValues>) => void
	onReset: () => void
	hideGrouping?: boolean
	// statusOptions — допустимые статусы текущей вкладки (см. statusOptionsFor);
	// без него Popover предлагает все статусы, в том числе дающие пустой список.
	statusOptions: TicketStatus[]
	hideFilters?: boolean
	// equipmentLabel — название единицы для чипа фильтра по оборудованию.
	equipmentLabel?: string
	// isArchive — вкладка «Архив»: там показываем переключатель «только дубли».
	isArchive?: boolean
	// Настройки таблицы (скрытие/ширина колонок, доп. строка с описанием).
	// Живут отдельно от фильтров, поэтому «Сбросить» их не трогает.
	tableSettings?: TaskTableSettingsState
}
