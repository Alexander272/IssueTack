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
import { ChevronsDownUp, ChevronsUpDown } from 'lucide-mui'

import type { RowExpansionState } from '@/hooks/useRowExpansion'

import { Loader } from '@/components/Fallback/Loader'
import { pluralize } from '@/utils/plural'
import { EmptyState } from './EmptyState'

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
}) => {
	const theme = useTheme()
	const mobile = useMediaQuery(theme.breakpoints.down('md'))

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
							<TableCell sx={{ width: 44, p: 0, textAlign: 'center' }}>
								{holdersExpansion && (
									<Tooltip
										title={
											holdersExpansion.hasItems
												? holdersExpansion.allExpanded
													? 'Свернуть всех держателей'
													: 'Развернуть всех держателей'
												: 'Нет открытых держателей'
										}
									>
										<span>
											<IconButton
												size='small'
												disabled={!holdersExpansion.hasItems}
												aria-label={
													holdersExpansion.allExpanded ? 'Свернуть всех держателей' : 'Развернуть всех держателей'
												}
												onClick={holdersExpansion.allExpanded ? holdersExpansion.collapseAll : holdersExpansion.expandAll}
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
							<TableCell sx={headerCellSx}>Название</TableCell>
							<TableCell sx={{ ...headerCellSx, width: 230 }}>Держатели</TableCell>
							<TableCell sx={{ ...headerCellSx, width: 170 }}>Места</TableCell>
							<TableCell sx={{ ...headerCellSx, width: 160 }}>Действует до</TableCell>
							<TableCell sx={{ ...headerCellSx, width: 170 }}>Площадка</TableCell>
							<TableCell sx={{ ...headerCellSx, width: 180 }}>Статус</TableCell>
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
