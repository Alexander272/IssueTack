import type { FC, ReactNode } from 'react'
import {
	Box,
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
	useMediaQuery,
	useTheme,
} from '@mui/material'
import { ArrowDownAZ, ArrowUpAZ, ChevronsDownUp, ChevronsUpDown } from 'lucide-mui'

import type { RowExpansionState } from '@/hooks/useRowExpansion'

import { Loader } from '@/components/Fallback/Loader'
import { pluralize } from '@/utils/plural'
import type { LicenseSortField } from '../../types/license'
import { parseSort, toggleSortKey } from '../../utils/licenseSort'
import { EmptyState } from './EmptyState'

// Колонки таблицы лицензий: сортировка кликом по шапке — как у заявок; поле
// отсутствует у несортируемых («Закреплена за», «Статус»).
interface LicenseColumn {
	label: string
	field?: LicenseSortField
	width?: number
}

const COLUMNS: LicenseColumn[] = [
	{ label: 'Название', field: 'name' },
	{ label: 'Закреплена за', width: 230 },
	{ label: 'Места', field: 'seats', width: 170 },
	{ label: 'Действует до', field: 'expiresAt', width: 160 },
	{ label: 'Площадка', field: 'site', width: 170 },
	{ label: 'Статус', width: 180 },
]

// Число колонок таблицы лицензий — для colSpan строк загрузки и пустоты.
export const LICENSES_TABLE_COLUMNS = 7

const headerCellSx = { color: 'text.secondary', fontSize: '0.875rem' } as const

type Props = {
	isLoading: boolean
	// Сколько лицензий на текущей странице («Показано N из M», как в архиве заявок).
	shown: number
	total: number
	empty: boolean
	// Пагинация — в той же строке, что и счётчик: потребитель передаёт готовый
	// <Pagination/>, таблица ставит его по центру строки.
	pagination?: ReactNode
	// Реестр пуст целиком (не результат фильтров): своё пустое состояние с кнопкой.
	registryEmpty?: boolean
	canAdd?: boolean
	onAdd?: () => void
	desktopRows: ReactNode
	mobileCards: ReactNode
	// Раскрытие держателей всех строк (как описания в заявках): кнопка в шапке
	// первой колонки; состояние — в контейнере списка (LicensesList).
	holdersExpansion?: RowExpansionState
	// Сортировка кликом по шапке колонки (как у заявок); состояние — в URL списка.
	sort: string
	onSortChange: (sort: string) => void
}

// Каркас списка лицензий — зеркало EquipmentTable: на десктопе таблица с
// фиксированной раскладкой, на узком экране — колонка карточек; внизу одна
// строка «Показано… + пагинация» в обеих раскладках.
export const LicensesTable: FC<Props> = ({
	isLoading,
	shown,
	total,
	empty,
	pagination,
	registryEmpty,
	canAdd,
	onAdd,
	desktopRows,
	mobileCards,
	holdersExpansion,
	sort,
	onSortChange,
}) => {
	const theme = useTheme()
	const mobile = useMediaQuery(theme.breakpoints.down('md'))
	const sortKeys = parseSort(sort)
	const showSortOrder = sortKeys.length > 1

	const footerLine = (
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
				Показано {shown} из {total} {pluralize(total, ['лицензии', 'лицензии', 'лицензий'])}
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
					<Box sx={{ py: 8, bgcolor: '#fff', borderRadius: 3, border: '1px solid #f3f4f6' }}>
						<EmptyState registryEmpty={registryEmpty} canAdd={canAdd} onAdd={onAdd} />
					</Box>
				) : (
					<Box sx={{ display: 'flex', flexDirection: 'column', gap: 1 }}>{mobileCards}</Box>
				)}
				{footerLine}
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
				<Table sx={{ tableLayout: 'fixed', minWidth: 1120 }}>
					<TableHead>
						<TableRow sx={{ borderBottom: '1px solid #f3f4f6' }}>
							<TableCell
								sx={{
									width: 44,
									p: 0,
									textAlign: 'center',
									cursor: holdersExpansion?.hasItems ? 'pointer' : undefined,
								}}
								onClick={() => {
									if (!holdersExpansion?.hasItems) return
									if (holdersExpansion.allExpanded) holdersExpansion.collapseAll()
									else holdersExpansion.expandAll()
								}}
							>
								{holdersExpansion && (
									<Tooltip
										title={
											holdersExpansion.hasItems
												? holdersExpansion.allExpanded
													? 'Свернуть закрепления'
													: 'Развернуть закрепления'
												: 'Нет закреплений'
										}
									>
										<span>
											<IconButton
												size='small'
												disabled={!holdersExpansion.hasItems}
												aria-label={
													holdersExpansion.allExpanded ? 'Свернуть закрепления' : 'Развернуть закрепления'
												}
												onClick={e => {
													e.stopPropagation()
													if (holdersExpansion.allExpanded) holdersExpansion.collapseAll()
													else holdersExpansion.expandAll()
												}}
												sx={{ color: '#6b7280' }}
											>
												{holdersExpansion.allExpanded ? (
													<ChevronsDownUp sx={{ fontSize: 18 }} />
												) : (
													<ChevronsUpDown sx={{ fontSize: 18 }} />
												)}
											</IconButton>
										</span>
									</Tooltip>
								)}
							</TableCell>
							{COLUMNS.map(col => {
								const cellSx = col.width ? { ...headerCellSx, width: col.width } : headerCellSx
								if (!col.field) {
									return (
										<TableCell key={col.label} sx={cellSx}>
											{col.label}
										</TableCell>
									)
								}
								const field = col.field
								const key = sortKeys.find(item => item.field === field)
								return (
									<TableCell
										key={col.label}
										title='Клик — сортировать, повторный — направление, третий — убрать'
										sx={{ ...cellSx, cursor: 'pointer', userSelect: 'none', '&:hover': { color: 'text.primary' } }}
										onClick={() => onSortChange(toggleSortKey(sort, field))}
									>
										{col.label}
										{key && (
											<Box component='span' sx={{ display: 'inline-flex', alignItems: 'center', ml: 0.5, gap: 0.25 }}>
												{key.direction === 'desc' ? (
													<ArrowDownAZ sx={{ fontSize: 16, mb: -0.5 }} />
												) : (
													<ArrowUpAZ sx={{ fontSize: 16, mb: -0.5 }} />
												)}
												{showSortOrder && (
													<Box component='span' sx={{ fontSize: 10, fontWeight: 600, lineHeight: 1 }}>
														{sortKeys.indexOf(key) + 1}
													</Box>
												)}
											</Box>
										)}
									</TableCell>
								)
							})}
						</TableRow>
					</TableHead>
					<TableBody>
						{isLoading && empty ? (
							<TableRow>
								<TableCell colSpan={LICENSES_TABLE_COLUMNS} align='center' sx={{ py: 8 }}>
									<Loader />
								</TableCell>
							</TableRow>
						) : empty ? (
							<TableRow>
								<TableCell colSpan={LICENSES_TABLE_COLUMNS} align='center' sx={{ py: 8 }}>
									<EmptyState registryEmpty={registryEmpty} canAdd={canAdd} onAdd={onAdd} />
								</TableCell>
							</TableRow>
						) : (
							desktopRows
						)}
					</TableBody>
				</Table>
			</TableContainer>
			{footerLine}
		</>
	)
}
