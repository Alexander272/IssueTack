import { useState, type ChangeEvent, type FC, type MouseEvent } from 'react'
import { Box, Button, TextField, useMediaQuery, useTheme } from '@mui/material'
import { ChevronsDownIcon, ChevronsUpIcon, FileDownIcon, FilterIcon, SearchIcon } from 'lucide-mui'

import { isTreeMode, type EquipmentFilters } from './types'
import { SearchPaletteButton } from '@/features/search/SearchPaletteButton'
import { FilterPopover } from './FilterPopover'

type Props = {
	filters: EquipmentFilters
	// Передаем partial-объект для обновления только нужных полей
	onFiltersChange: (filters: Partial<EquipmentFilters>) => void
	onReset: () => void
	// Развернуть/свернуть всё: true — раскрыть, false — свернуть.
	onToggleAll: (expand: boolean) => void
	// Экспорт текущей выборки (по тем же фильтрам) в XLSX; нет — кнопки нет.
	onExport?: () => void
}

// Выносим статичные стили за пределы компонента, чтобы они не пересоздавались при каждом рендере
const boxStyles = {
	bgcolor: 'background.paper',
	p: { xs: 2, sm: 2.5 },
	borderRadius: '12px',
	border: '1px solid',
	borderColor: 'divider',
	mb: 2,
	display: 'flex',
	flexDirection: { xs: 'column', sm: 'row' },
	gap: 1.5,
	flexWrap: 'wrap',
} as const

const COMMON_BUTTON_SX = {
	flexShrink: 0,
	height: 40,
	borderColor: '#c4c4c4',
	textTransform: 'none' as const,
	whiteSpace: 'nowrap' as const,
	width: { xs: '100%', sm: 'auto' },
}

const buttonStyles = (treeMode: boolean) =>
	({
		flexShrink: 0,
		height: 40,
		borderColor: 'action.disabledBackground',
		textTransform: 'none',
		color: treeMode ? 'text.primary' : 'text.disabled',
		whiteSpace: 'nowrap',
	}) as const

// Тулбар списка оборудования: поиск и управление деревом остаются на странице,
// все фильтры (включая место) — в поповере по кнопке «Фильтры», как на заявках.
export const EquipmentToolbar: FC<Props> = ({ filters, onFiltersChange, onReset, onToggleAll, onExport }) => {
	const theme = useTheme()
	const isMobile = useMediaQuery(theme.breakpoints.down('md'))
	const [filterAnchorEl, setFilterAnchorEl] = useState<HTMLElement | null>(null)
	const { search } = filters

	// Дерево умеет только status/isKit/поиск; остальные фильтры уводят в плоский список.
	const treeMode = isTreeMode(filters)

	const activeCount =
		(filters.typeFilter !== 'all' ? 1 : 0) +
		(filters.statuses.length > 0 ? 1 : 0) +
		(filters.typeIds.length > 0 ? 1 : 0) +
		(filters.holderIds.length > 0 ? 1 : 0) +
		(filters.places.length > 0 ? 1 : 0) +
		(filters.warrantyWithinDays > 0 ? 1 : 0)

	const handleSearchChange = (e: ChangeEvent<HTMLInputElement>) => {
		onFiltersChange({ search: e.target.value })
	}

	const handleOpenFilters = (e: MouseEvent<HTMLElement>) => setFilterAnchorEl(e.currentTarget)
	const handleCloseFilters = () => setFilterAnchorEl(null)

	return (
		<>
			<Box sx={boxStyles}>
				<TextField
					size='small'
					placeholder='Поиск: название, инв. № или серийник…'
					value={search}
					onChange={handleSearchChange}
					slotProps={{
						input: {
							startAdornment: <SearchIcon sx={{ fontSize: 16, color: 'text.secondary', mr: 1 }} />,
							endAdornment: <SearchPaletteButton />,
						},
					}}
					sx={{ flex: 1, minWidth: { xs: 0, sm: 250 } }}
				/>

				<Button
					variant='outlined'
					color='inherit'
					onClick={handleOpenFilters}
					sx={{
						...COMMON_BUTTON_SX,
						color: activeCount > 0 ? 'primary.main' : '#9ca3af',
					}}
				>
					<FilterIcon sx={{ fontSize: 18, mr: 1 }} />
					Фильтры
					{activeCount > 0 && (
						<Box
							component='span'
							sx={{
								ml: 0.75,
								bgcolor: 'primary.main',
								color: '#fff',
								borderRadius: '10px',
								px: 0.75,
								py: 0.125,
								fontSize: '0.75rem',
								fontWeight: 600,
								lineHeight: 1.4,
							}}
						>
							{activeCount}
						</Box>
					)}
				</Button>

				{onExport && (
					<Button variant='outlined' color='inherit' onClick={onExport} sx={{ ...COMMON_BUTTON_SX, color: '#9ca3af' }}>
						<FileDownIcon sx={{ fontSize: 18, mr: 1 }} />
						Экспорт
					</Button>
				)}

				{!isMobile && (
					<>
						<Button
							variant='outlined'
							color='inherit'
							disabled={!treeMode}
							aria-label='Развернуть всё'
							onClick={() => onToggleAll(true)}
							sx={buttonStyles(treeMode)}
						>
							<ChevronsDownIcon sx={{ fontSize: 16, mr: 1 }} />
							Развернуть всё
						</Button>

						<Button
							variant='outlined'
							color='inherit'
							disabled={!treeMode}
							aria-label='Свернуть всё'
							onClick={() => onToggleAll(false)}
							sx={buttonStyles(treeMode)}
						>
							<ChevronsUpIcon sx={{ fontSize: 16, mr: 1 }} />
							Свернуть всё
						</Button>
					</>
				)}
			</Box>

			{filterAnchorEl && (
				<FilterPopover
					anchorEl={filterAnchorEl}
					filters={filters}
					onChange={onFiltersChange}
					onReset={onReset}
					onClose={handleCloseFilters}
				/>
			)}
		</>
	)
}
