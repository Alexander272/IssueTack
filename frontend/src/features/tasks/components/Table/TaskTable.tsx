import {
	Table,
	TableBody,
	TableContainer,
	TableHead,
	TableRow,
	TableCell,
	Paper,
	Box,
	IconButton,
	Tooltip,
	useTheme,
	useMediaQuery,
} from '@mui/material'
import { ArrowDownAZ, ArrowUpAZ, ChevronsDownUp, ChevronsUpDown } from 'lucide-mui'

import type { ITask } from '../../types/task'
import { TaskTableEmpty } from './TaskTableEmpty'
import { TaskTableGrouped } from './TaskTableGrouped'
import { TaskCardList } from './TaskCardList'
import { TaskRow } from './TaskRow'
import { useDescriptionExpansion } from './useDescriptionExpansion'
import { TASK_COLUMNS, TITLE_MIN_WIDTH, type TaskColumn, type TaskListViewState } from './taskView'

interface Props {
	tasks: ITask[]
	view: TaskListViewState
	onTaskClick: (task: ITask) => void
}

export const TaskTable = ({ tasks, view, onTaskClick }: Props) => {
	const theme = useTheme()
	const isMobile = useMediaQuery(theme.breakpoints.down('md'))

	const columns: TaskColumn[] = TASK_COLUMNS.filter(col => view.columns.has(col.field))
	// У «Темы» нет ширины: она забирает остаток, но не уже TITLE_MIN_WIDTH.
	const columnWidth = (col: TaskColumn) => view.widths[col.field as keyof typeof view.widths]
	const showDescription = view.showDescription
	const descriptionExpansion = useDescriptionExpansion(tasks)
	const expandColumnWidth = 34
	const tableMinWidth =
		columns.reduce((sum, col) => sum + (columnWidth(col) ?? TITLE_MIN_WIDTH), 0) +
		(showDescription ? expandColumnWidth : 0)

	const currentBase = view.sort.replace(/_(asc|desc)$/, '')
	const isDesc = view.sort.endsWith('_desc')

	const handleSort = (field: string) => {
		if (currentBase === field) {
			view.onSortChange(`${field}_${isDesc ? 'asc' : 'desc'}`)
		} else {
			view.onSortChange(`${field}_asc`)
		}
	}

	if (isMobile) {
		return <TaskCardList tasks={tasks} view={view} onTaskClick={onTaskClick} />
	}

	const headRow = (
		<TableRow sx={{ borderBottom: '1px solid #f3f4f6' }}>
			{showDescription && (
				<TableCell sx={{ width: expandColumnWidth, minWidth: expandColumnWidth, p: 0, textAlign: 'center' }}>
					<Tooltip
						title={
							descriptionExpansion.hasDescriptions
								? descriptionExpansion.allExpanded
									? 'Свернуть все описания'
									: 'Развернуть все описания'
								: 'Нет описаний'
						}
					>
						<span>
							<IconButton
								size='small'
								disabled={!descriptionExpansion.hasDescriptions}
								aria-label={
									descriptionExpansion.allExpanded ? 'Свернуть все описания' : 'Развернуть все описания'
								}
								onClick={descriptionExpansion.allExpanded ? descriptionExpansion.collapseAll : descriptionExpansion.expandAll}
								sx={{ color: '#6b7280' }}
							>
								{descriptionExpansion.allExpanded ? (
									<ChevronsDownUp sx={{ fontSize: 18 }} />
								) : (
									<ChevronsUpDown sx={{ fontSize: 18 }} />
								)}
							</IconButton>
						</span>
					</Tooltip>
				</TableCell>
			)}
			{columns.map(col => {
				const cellSx: Record<string, unknown> = {
					color: 'text.secondary',
					fontSize: '0.875rem',
				}

				const width = columnWidth(col)
				if (width) {
					cellSx.width = width
					cellSx.minWidth = width
					cellSx.px = view.cellPaddingX(col.field as keyof typeof view.widths)
				}

				if (!col.sortable) {
					return (
						<TableCell key={col.field} sx={cellSx} align='right'>
							{col.label}
						</TableCell>
					)
				}

				const isActive = currentBase === col.field
				return (
					<TableCell
						key={col.field}
						sx={{
							...cellSx,
							cursor: 'pointer',
							userSelect: 'none',
							'&:hover': { color: 'text.primary' },
						}}
						onClick={() => handleSort(col.field)}
					>
						{col.label}
						{isActive && (
							<Box component='span' sx={{ ml: 0.5 }}>
								{isDesc ? (
									<ArrowDownAZ sx={{ fontSize: 16, mb: -0.5 }} />
								) : (
									<ArrowUpAZ sx={{ fontSize: 16, mb: -0.5 }} />
								)}
							</Box>
						)}
					</TableCell>
				)
			})}
		</TableRow>
	)

	const columnsCount = columns.length + (showDescription ? 1 : 0)

	const body = !tasks.length ? (
		<TaskTableEmpty columnsCount={columnsCount} />
	) : view.groupEnabled ? (
		<TaskTableGrouped
			tasks={tasks}
			view={view}
			onTaskClick={onTaskClick}
			columnsCount={columnsCount}
			isDescriptionExpanded={descriptionExpansion.isExpanded}
			onToggleDescription={descriptionExpansion.toggle}
		/>
	) : (
		tasks.map(task => (
			<TaskRow
				key={task.id}
				task={task}
				view={view}
				onClick={onTaskClick}
				expanded={descriptionExpansion.isExpanded(task.id)}
				onToggleDescription={descriptionExpansion.toggle}
			/>
		))
	)

	return (
		<TableContainer
			component={Paper}
			elevation={0}
			sx={{ borderRadius: 3, border: '1px solid #f3f4f6', overflow: 'hidden', overflowX: 'auto' }}
		>
			<Table sx={{ tableLayout: 'fixed', width: '100%', minWidth: tableMinWidth }}>
				<TableHead>{headRow}</TableHead>
				<TableBody>{body}</TableBody>
			</Table>
		</TableContainer>
	)
}
