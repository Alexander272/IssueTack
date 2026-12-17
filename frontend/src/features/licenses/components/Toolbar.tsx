import { useState, type FC, type MouseEvent } from 'react'
import { Box, Button, TextField } from '@mui/material'
import { FilterIcon, SearchIcon, XIcon } from 'lucide-mui'

import { SearchPaletteButton } from '@/features/search/SearchPaletteButton'
import { SegmentedToggleGroup } from '@/components/SegmentedToggleGroup/SegmentedToggleGroup'
import type { LicenseFilterValues, LicenseGroupBy } from '../types/license'
import { FilterPopover } from './FilterPopover'

type GroupMode = 'none' | 'category'

type Props = {
	search: string
	onSearchChange: (value: string) => void
	groupBy: LicenseGroupBy
	onGroupChange: (groupBy: LicenseGroupBy) => void
	// Измерения поповера (вендор/площадка/держатель/срок) — как EquipmentFilters
	// у оборудования. Статус/места здесь нет: это фасет-чипы сводки.
	filters: LicenseFilterValues
	onFiltersChange: (patch: Partial<LicenseFilterValues>) => void
	// Сброс только измерений поповера (кнопка внутри поповера).
	onResetSectionFilters: () => void
	// «Сбросить фильтры» целиком — видна только при активном отборе (showReset).
	onResetFilters?: () => void
	showReset?: boolean
}

const COMMON_BUTTON_SX = {
	flexShrink: 0,
	height: 40,
	borderColor: '#c4c4c4',
	textTransform: 'none' as const,
	whiteSpace: 'nowrap' as const,
	width: { xs: '100%', sm: 'auto' },
}

// Тулбар-плашка списка лицензий — как у оборудования/заявок: поиск, группировка
// по категориям и кнопка «Фильтры» с поповером (сортировка — кликом по шапке
// таблицы, как у заявок); сброс страницы при смене фильтров — на контейнере списка.
export const Toolbar: FC<Props> = ({
	search,
	onSearchChange,
	groupBy,
	onGroupChange,
	filters,
	onFiltersChange,
	onResetSectionFilters,
	onResetFilters,
	showReset,
}) => {
	const [filterAnchorEl, setFilterAnchorEl] = useState<HTMLElement | null>(null)

	const activeCount =
		(filters.categoryIds.length > 0 ? 1 : 0) +
		(filters.siteIds.length > 0 ? 1 : 0) +
		(filters.holderIds.length > 0 ? 1 : 0) +
		(filters.equipmentIds.length > 0 ? 1 : 0) +
		(filters.expiresFrom || filters.expiresTo ? 1 : 0)

	const handleOpenFilters = (e: MouseEvent<HTMLElement>) => setFilterAnchorEl(e.currentTarget)
	const handleCloseFilters = () => setFilterAnchorEl(null)

	return (
		<Box
			sx={{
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
			}}
		>
			<TextField
				placeholder='Поиск: название, магазин, сотрудник или устройство…'
				value={search}
				onChange={e => onSearchChange(e.target.value)}
				slotProps={{
					input: {
						startAdornment: <SearchIcon sx={{ fontSize: 16, color: 'text.secondary', mr: 1 }} />,
						endAdornment: <SearchPaletteButton />,
					},
				}}
				sx={{ flex: 1, minWidth: { xs: 0, sm: 250 } }}
			/>
			<Box
				sx={{
					width: { xs: '100%', sm: 'auto' },
					display: 'flex',
					alignItems: 'center',
					flexShrink: 0,
					'& .MuiToggleButtonGroup-root': { width: { xs: '100%', sm: 'auto' } },
					'& .MuiToggleButton-root': { flex: { xs: '1 1 auto', sm: 'initial' } },
				}}
			>
				<SegmentedToggleGroup<GroupMode>
					value={groupBy === 'category' ? 'category' : 'none'}
					onChange={mode => onGroupChange(mode === 'category' ? 'category' : '')}
					ariaLabel='Группировка лицензий'
					options={[
						{ value: 'none', label: 'Список' },
						{ value: 'category', label: 'По категориям' },
					]}
					sx={{ height: 40 }}
				/>
			</Box>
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
			{showReset && onResetFilters && (
				<Button
					size='small'
					variant='text'
					startIcon={<XIcon sx={{ fontSize: 14 }} />}
					onClick={onResetFilters}
					sx={{
						flexShrink: 0,
						height: 40,
						textTransform: 'none',
						whiteSpace: 'nowrap',
						color: '#64748b',
						px: 1,
					}}
				>
					Сбросить фильтры
				</Button>
			)}

			{filterAnchorEl && (
				<FilterPopover
					anchorEl={filterAnchorEl}
					filters={filters}
					onChange={onFiltersChange}
					onReset={onResetSectionFilters}
					onClose={handleCloseFilters}
				/>
			)}
		</Box>
	)
}
