import { useMemo } from 'react'

import type { GroupByField } from '../../constants/taskMaps'
import { useAppSelector } from '@/hooks/redux'
import { getHasNoGroups } from '@/features/user/userSlice'
import type { TaskTableSettings } from './tableSettings'

/** Единственный источник набора колонок: по нему рисуются и шапка, и ячейки. */
export const TASK_COLUMNS = [
	{ field: 'ticketNumber', label: '№', sortable: true },
	{ field: 'title', label: 'Тема', sortable: true },
	{ field: 'owner', label: 'Заказчик', sortable: true },
	{ field: 'site', label: 'Площадка', sortable: true },
	{ field: 'createdAt', label: 'Создана', sortable: true },
	{ field: 'dueDate', label: 'Срок', sortable: true },
	{ field: 'closedAt', label: 'Закрыта', sortable: true },
	{ field: 'priority', label: 'Приоритет', sortable: true },
	{ field: 'assignee', label: 'Исполнитель', sortable: true },
	{ field: 'status', label: 'Статус', sortable: true },
	{ field: 'subtasks', label: 'Подзадачи', sortable: false },
] as const

export type TaskColumnField = (typeof TASK_COLUMNS)[number]['field']

/** «Тема» не настраивается: она забирает всё свободное место, но не уже этого. */
export const TITLE_MIN_WIDTH = 260

export type ResizableColumnField = Exclude<TaskColumnField, 'title'>

/** Шаг ширины относительно дефолта колонки: -2 уже, 0 — как задумано, +2 шире. */
export type ColumnWidthStep = -2 | -1 | 0 | 1 | 2

export const COLUMN_WIDTH_STEPS: readonly ColumnWidthStep[] = [-2, -1, 0, 1, 2]

/** Общая шкала коэффициентов для всех колонок; 100% = дефолтная ширина. */
export const COLUMN_WIDTH_FACTORS: Record<ColumnWidthStep, number> = {
	[-2]: 0.6,
	[-1]: 0.8,
	[0]: 1,
	[1]: 1.2,
	[2]: 1.45,
}

/** Базовые (100%) ширины фиксированных колонок в px. */
export const TASK_COLUMN_BASE_WIDTHS: Record<ResizableColumnField, number> = {
	ticketNumber: 70,
	owner: 180,
	site: 190,
	createdAt: 130,
	dueDate: 160,
	closedAt: 150,
	priority: 165,
	assignee: 180,
	status: 155,
	subtasks: 100,
}

/**
 * Нижний предел, чтобы содержимое колонки (бейдж статуса, дата с иконкой, №)
 * не обрезалось даже на самом узком шаге.
 */
export const TASK_COLUMN_MIN_WIDTHS: Record<ResizableColumnField, number> = {
	ticketNumber: 40,
	owner: 100,
	site: 100,
	createdAt: 80,
	dueDate: 100,
	closedAt: 90,
	priority: 100,
	assignee: 100,
	status: 95,
	subtasks: 52,
}

export const columnWidthPercent = (step: ColumnWidthStep): number => Math.round(COLUMN_WIDTH_FACTORS[step] * 100)

export const resolveColumnWidth = (field: ResizableColumnField, step: ColumnWidthStep): number =>
	Math.max(TASK_COLUMN_MIN_WIDTHS[field], Math.round(TASK_COLUMN_BASE_WIDTHS[field] * COLUMN_WIDTH_FACTORS[step]))

export const isColumnWidthStep = (value: unknown): value is ColumnWidthStep =>
	value === -2 || value === -1 || value === 0 || value === 1 || value === 2

/** Горизонтальный padding ячейки: на узких шагах даём место контенту. */
export const columnCellPaddingX = (step: ColumnWidthStep): number => {
	if (step <= -2) return 0.75
	if (step === -1) return 1.25
	return 2
}

export type TaskColumn = {
	field: TaskColumnField
	label: string
	sortable: boolean
}

// Колонки, скрываемые у «обычного пользователя» без групп: срок и приоритет ему не нужны.
const GROUPLESS_HIDDEN_FIELDS = new Set<TaskColumnField>(['dueDate', 'priority'])

type ColumnInput = {
	isArchive: boolean
	groupBy: GroupByField
	groupEnabled: boolean
	hasNoGroups: boolean
}

/**
 * Колонки, которые показывает само представление (вкладка, группировка, роль), —
 * без учёта пользовательских настроек. По этому списку строится и панель
 * настроек, чтобы в ней не было «мёртвых» переключателей.
 */
export const contextTaskColumns = ({ isArchive, groupBy, groupEnabled, hasNoGroups }: ColumnInput): TaskColumn[] =>
	TASK_COLUMNS.filter(col => {
		// Разделяем колонки для обычного режима и архива
		if (isArchive && col.field === 'dueDate') return false
		if (!isArchive && col.field === 'closedAt') return false

		// Скрываем колонки, ненужные обычному пользователю
		if (hasNoGroups && GROUPLESS_HIDDEN_FIELDS.has(col.field)) return false

		// Скрываем колонку, по которой идёт активная группировка —
		// заголовок группы уже несёт эту информацию
		if (groupEnabled && col.field === groupBy) return false
		return true
	})

/** Видимые колонки считаются один раз и используются всеми уровнями таблицы. */
export const visibleTaskColumns = ({ hidden, ...input }: ColumnInput & { hidden: ReadonlySet<TaskColumnField> }) => {
	const context = contextTaskColumns(input)
	const visible = context.filter(col => !hidden.has(col.field))
	// Настройки контекстны (архив/актив, группировка, роль): сохранённое скрытие
	// может убрать все колонки текущего вида — тогда оставляем набор представления.
	const chosen = visible.length ? visible : context
	return new Set<TaskColumnField>(chosen.map(col => col.field))
}

/**
 * view — один объект с решениями о представлении списка. Он заменяет набор
 * разрозненных пропов (isArchive/groupBy/groupEnabled/isMobile-флаги), из-за
 * которых шапка и ячейки могли по-разному решать, что показывать.
 */
export interface TaskListViewState extends ColumnInput {
	sort: string
	onSortChange: (sort: string) => void
	columns: ReadonlySet<TaskColumnField>
	/** Ширины в px, один раз резолвнутые из шагов; у «Темы» нет записи. */
	widths: Partial<Record<ResizableColumnField, number>>
	/** Горизонтальный padding ячейки по шагу колонки (уже колонка — меньше отступ). */
	cellPaddingX: (field: ResizableColumnField) => number
	/** Доп. строка с описанием заявки под строкой таблицы. */
	showDescription: boolean
}

export const useTaskListView = (
	params: Omit<TaskListViewState, 'columns' | 'hasNoGroups' | 'widths' | 'cellPaddingX' | 'showDescription'>,
	settings: TaskTableSettings,
): TaskListViewState => {
	const hasNoGroups = useAppSelector(getHasNoGroups)
	const { isArchive, groupBy, groupEnabled, sort, onSortChange } = params

	const hidden = useMemo(() => new Set(settings.hidden), [settings.hidden])
	const columns = useMemo(
		() => visibleTaskColumns({ isArchive, groupBy, groupEnabled, hasNoGroups, hidden }),
		[isArchive, groupBy, groupEnabled, hasNoGroups, hidden],
	)

	const widths = useMemo(() => {
		const result: Partial<Record<ResizableColumnField, number>> = {}
		for (const field of Object.keys(TASK_COLUMN_BASE_WIDTHS) as ResizableColumnField[]) {
			result[field] = resolveColumnWidth(field, settings.widthSteps[field] ?? 0)
		}
		return result
	}, [settings.widthSteps])

	const cellPaddingX = useMemo(
		() => (field: ResizableColumnField) => columnCellPaddingX(settings.widthSteps[field] ?? 0),
		[settings.widthSteps],
	)

	return useMemo(
		() => ({
			isArchive,
			groupBy,
			groupEnabled,
			sort,
			onSortChange,
			hasNoGroups,
			columns,
			widths,
			cellPaddingX,
			showDescription: settings.showDescription,
		}),
		[
			isArchive,
			groupBy,
			groupEnabled,
			sort,
			onSortChange,
			hasNoGroups,
			columns,
			widths,
			cellPaddingX,
			settings.showDescription,
		],
	)
}
