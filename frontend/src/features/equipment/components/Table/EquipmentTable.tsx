import type { FC, ReactNode } from 'react'
import {
	Box,
	Button,
	IconButton,
	Paper,
	Table,
	TableBody,
	TableCell,
	TableContainer,
	TableHead,
	TableRow,
	Tooltip,
	Typography,
} from '@mui/material'
import { ChevronsDownUp, ChevronsUpDown, InboxIcon, PackageOpenIcon, PlusIcon } from 'lucide-mui'

import { Loader } from '@/components/Fallback/Loader'
import { pluralize } from '@/utils/plural'
import { solidButtonSx } from '../Detail/consts'
import { useEquipmentTree } from '../treeState'

// Число колонок таблицы оборудования — для colSpan строк загрузки и пустоты.
// Первая — узкая колонка тогглов дерева (как в лицензиях/заявках).
export const EQUIPMENT_TABLE_COLUMNS = 7

type Props = {
	isLoading: boolean
	// shown — сколько позиций на текущей странице («Показано N из M», как в
	// архиве заявок). Без него — прежняя строка «Всего: M».
	shown?: number
	total: number
	empty: boolean
	// Пагинация — в той же строке, что и счётчик (как в архиве заявок):
	// потребитель передаёт готовый <Pagination/>, таблица ставит его по центру.
	pagination?: ReactNode
	// Реестр пуст целиком (не результат фильтров): пустое состояние тогда
	// говорит «Оборудования пока нет» с кнопкой создания, а не про фильтры.
	registryEmpty?: boolean
	canAdd?: boolean
	onAdd?: () => void
	// Кнопка «свернуть/развернуть всё» в шапке первой колонки — как в таблицах
	// лицензий и заявок; только в дереве (в плоском списке раскрывать нечего).
	treeExpansion?: {
		allExpanded: boolean
		expandable: boolean
		onToggle: () => void
	}
	children: ReactNode
}

// Состояние загрузки/пустоты, общее для таблицы (внутри ячейки) и мобильного
// списка карточек (отдельным блоком). Пустой реестр — отдельный текст с
// кнопкой создания (как в лицензиях): про фильтры там говорить нечего.
const EmptyState: FC<{ registryEmpty?: boolean; canAdd?: boolean; onAdd?: () => void }> = ({
	registryEmpty,
	canAdd,
	onAdd,
}) =>
	registryEmpty ? (
		<Box sx={{ display: 'flex', flexDirection: 'column', alignItems: 'center', gap: 0.5 }}>
			<PackageOpenIcon sx={{ fontSize: 36, color: '#d1d5db', mb: 0.5 }} />
			<Typography sx={{ fontSize: '0.875rem', fontWeight: 500, color: '#6b7280' }}>Оборудования пока нет</Typography>
			<Typography sx={{ fontSize: '0.75rem', color: '#9ca3af', textAlign: 'center' }}>
				Добавьте первую единицу, чтобы учитывать технику и её место
			</Typography>
			{canAdd && onAdd && (
				<Button
					size='small'
					startIcon={<PlusIcon sx={{ fontSize: 16 }} />}
					onClick={onAdd}
					sx={{ ...solidButtonSx, mt: 2, height: 36, px: 2, fontSize: 13 }}
				>
					Добавить оборудование
				</Button>
			)}
		</Box>
	) : (
		<Box sx={{ display: 'flex', flexDirection: 'column', alignItems: 'center', gap: 0.5 }}>
			<InboxIcon sx={{ fontSize: 36, color: '#d1d5db', mb: 0.5 }} />
			<Typography sx={{ fontSize: '0.875rem', fontWeight: 500, color: '#6b7280' }}>Ничего не найдено</Typography>
			<Typography sx={{ fontSize: '0.75rem', color: '#9ca3af' }}>
				Попробуйте изменить фильтры или сбросить поиск
			</Typography>
		</Box>
	)

// Каркас списка оборудования: шапка, состояния загрузки/пустоты и итог. Тело собирает
// потребитель — дерево или плоский список. На узком экране таблица (minWidth 1040 и
// горизонтальный скролл) заменяется колонкой карточек, как TaskCardList в заявках.
export const EquipmentTable: FC<Props> = ({
	isLoading,
	shown,
	total,
	empty,
	pagination,
	registryEmpty,
	canAdd,
	onAdd,
	treeExpansion,
	children,
}) => {
	const { mobile } = useEquipmentTree()

	// Нижняя строка — как в архиве заявок (TaskListView): счётчик слева,
	// пагинация по центру (её центрирует правый flex-спейсер), на узком
	// экране всё в столбик по центру.
	const totalLine = (
		<Box
			sx={{
				display: 'flex',
				flexDirection: { xs: 'column', sm: 'row' },
				alignItems: 'center',
				px: 1,
				py: 1.5,
				gap: { xs: 1, sm: 0 },
			}}
		>
			<Typography
				sx={{
					flex: 1,
					fontSize: '0.875rem',
					color: '#6b7280',
					textAlign: { xs: 'center', sm: 'left' },
				}}
			>
				{shown !== undefined
					? `Показано ${shown} из ${total} ${pluralize(total, ['позиции', 'позиции', 'позиций'])}`
					: `Всего: ${total} ${pluralize(total, ['позиция', 'позиции', 'позиций'])}`}
			</Typography>
			{pagination}
			<Box sx={{ flex: 1, display: { xs: 'none', sm: 'block' } }} />
		</Box>
	)

	if (mobile) {
		return (
			<>
				{isLoading && empty ? (
					<Box
						sx={{
							py: 8,
							display: 'flex',
							justifyContent: 'center',
							bgcolor: '#fff',
							borderRadius: 3,
							border: '1px solid #f3f4f6',
						}}
					>
						<Loader />
					</Box>
				) : empty ? (
					<Box
						sx={{
							py: 8,
							bgcolor: '#fff',
							borderRadius: 3,
							border: '1px solid #f3f4f6',
						}}
					>
						<EmptyState registryEmpty={registryEmpty} canAdd={canAdd} onAdd={onAdd} />
					</Box>
				) : (
					<Box sx={{ display: 'flex', flexDirection: 'column', gap: 1 }}>{children}</Box>
				)}
				{totalLine}
			</>
		)
	}

	return (
		<>
			<TableContainer
				component={Paper}
				elevation={0}
				sx={{ borderRadius: 3, border: '1px solid #f3f4f6', overflow: 'hidden', overflowX: 'auto' }}
			>
				<Table sx={{ tableLayout: 'fixed', minWidth: 1040 }}>
					<TableHead>
						<TableRow sx={{ borderBottom: '1px solid #f3f4f6' }}>
							<TableCell
								sx={{
									width: 44,
									p: 0,
									textAlign: 'center',
									cursor: treeExpansion?.expandable ? 'pointer' : undefined,
								}}
								onClick={treeExpansion?.expandable ? treeExpansion.onToggle : undefined}
							>
								{treeExpansion && (
									<Tooltip
										title={
											treeExpansion.expandable
												? treeExpansion.allExpanded
													? 'Свернуть всё'
													: 'Развернуть всё'
												: 'Нет раскрываемых узлов'
										}
										placement='top'
									>
										<span>
											<IconButton
												size='small'
												disabled={!treeExpansion.expandable}
												aria-label={treeExpansion.allExpanded ? 'Свернуть всё' : 'Развернуть всё'}
												onClick={e => {
													e.stopPropagation()
													treeExpansion.onToggle()
												}}
												sx={{ color: '#6b7280' }}
											>
												{treeExpansion.allExpanded ? (
													<ChevronsDownUp sx={{ fontSize: 18 }} />
												) : (
													<ChevronsUpDown sx={{ fontSize: 18 }} />
												)}
											</IconButton>
										</span>
									</Tooltip>
								)}
							</TableCell>
							<TableCell sx={{ color: 'text.secondary', fontSize: '0.875rem' }}>Название</TableCell>
							<TableCell sx={{ color: 'text.secondary', fontSize: '0.875rem', width: 170 }}>Тип</TableCell>
							<TableCell sx={{ color: 'text.secondary', fontSize: '0.875rem', width: 200 }}>Закреплено за</TableCell>
							<TableCell sx={{ color: 'text.secondary', fontSize: '0.875rem', width: 180 }}>
								Серийный номер / Кол-во
							</TableCell>
							<TableCell sx={{ color: 'text.secondary', fontSize: '0.875rem', width: 150 }}>Статус</TableCell>
							<TableCell sx={{ width: 44 }} />
						</TableRow>
					</TableHead>
					<TableBody>
						{isLoading && empty ? (
							<TableRow>
								<TableCell colSpan={EQUIPMENT_TABLE_COLUMNS} align='center' sx={{ py: 8 }}>
									<Loader />
								</TableCell>
							</TableRow>
						) : empty ? (
							<TableRow>
								<TableCell colSpan={EQUIPMENT_TABLE_COLUMNS} align='center' sx={{ py: 8 }}>
									<EmptyState registryEmpty={registryEmpty} canAdd={canAdd} onAdd={onAdd} />
								</TableCell>
							</TableRow>
						) : (
							children
						)}
					</TableBody>
				</Table>
			</TableContainer>

			{/* Итоги под таблицей — как на странице заявок. */}
			{totalLine}
		</>
	)
}
