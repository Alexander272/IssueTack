import { useState, type FC } from 'react'
import { Box, Button, TextField, Menu, MenuItem } from '@mui/material'
import { SearchIcon, FilterIcon, LayersIcon, RefreshCwIcon } from 'lucide-mui'

import type { GroupByField } from '../../constants/taskMaps'
import { groupByOptionsFor } from '../../constants/taskMaps'
import { useAppSelector } from '@/hooks/redux'
import { getHasNoGroups } from '@/features/user/userSlice'
import { TableSettings } from '../Table/TableSettings'
import { SearchPaletteButton } from '@/features/search/SearchPaletteButton'
import type { TaskTableSettingsState } from '../Table/tableSettings'

interface Props {
	search: string
	groupEnabled: boolean
	groupBy: GroupByField
	activeCount: number
	hideGrouping?: boolean
	hideFilters?: boolean
	isArchive?: boolean
	tableSettings?: TaskTableSettingsState
	onSearchChange: (value: string) => void
	onGroupChange: (option?: GroupByField) => void
	onOpenFilter: (e: React.MouseEvent<HTMLElement>) => void
	onReset: () => void
}

const COMMON_BUTTON_SX = {
	flexShrink: 0,
	height: 40,
	borderColor: '#c4c4c4',
	textTransform: 'none' as const,
	whiteSpace: 'nowrap' as const,
	width: { xs: '100%', sm: 'auto' },
}

export const Toolbar: FC<Props> = ({
	search,
	groupEnabled,
	groupBy,
	activeCount,
	hideGrouping = false,
	hideFilters = false,
	isArchive = false,
	tableSettings,
	onSearchChange,
	onGroupChange,
	onOpenFilter,
	onReset,
}) => {
	const [groupAnchorEl, setGroupAnchorEl] = useState<HTMLElement | null>(null)
	const hasNoGroups = useAppSelector(getHasNoGroups)
	const groupByOptions = groupByOptionsFor(hasNoGroups)

	return (
		<Box
			sx={{
				bgcolor: '#fff',
				p: 2.5,
				borderRadius: '12px',
				border: '1px solid #e5e7eb',
				mb: 2,
				display: 'flex',
				alignItems: 'center',
				gap: 1,
				flexWrap: 'wrap',
			}}
		>
			<TextField
				value={search}
				onChange={e => onSearchChange(e.target.value)}
				placeholder='Поиск...'
				type='search'
				autoComplete='off'
				sx={{
					flexGrow: 1,
					flexBasis: { sm: '100%', md: 'auto' },
					minWidth: { xs: 150, sm: 250 },
				}}
				slotProps={{
					input: {
						startAdornment: <SearchIcon sx={{ fontSize: 16, mr: 1, color: '#9ca3af' }} />,
						endAdornment: <SearchPaletteButton />,
					},
				}}
			/>

			{!hideGrouping && (
				<Box sx={{ width: { xs: '100%', sm: 'auto' } }}>
					<Button
						variant='outlined'
						color='inherit'
						onClick={e => setGroupAnchorEl(e.currentTarget)}
						fullWidth
						sx={{
							...COMMON_BUTTON_SX,
							color: groupEnabled ? 'primary.main' : '#9ca3af',
						}}
					>
						<LayersIcon sx={{ fontSize: 18, mr: 1 }} />
						Группировка
					</Button>
					<Menu open={Boolean(groupAnchorEl)} anchorEl={groupAnchorEl} onClose={() => setGroupAnchorEl(null)}>
						<MenuItem
							onClick={() => {
								onGroupChange(undefined) // Явно передаем undefined
								setGroupAnchorEl(null)
							}}
							selected={!groupEnabled}
						>
							Без группировки
						</MenuItem>
						{groupByOptions.map(opt => (
							<MenuItem
								key={opt.value}
								onClick={() => {
									onGroupChange(opt.value)
									setGroupAnchorEl(null)
								}}
								selected={opt.value === groupBy && groupEnabled}
							>
								{opt.label}
							</MenuItem>
						))}
					</Menu>
				</Box>
			)}

			{!hideFilters && (
				<Button
					variant='outlined'
					color='inherit'
					onClick={onOpenFilter}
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
								bgcolor: '#2f81f7',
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
			)}

			{tableSettings && (
				<TableSettings
					isArchive={isArchive}
					groupBy={groupBy}
					groupEnabled={!isArchive && groupEnabled}
					hasNoGroups={hasNoGroups}
					state={tableSettings}
				/>
			)}

			{!hideFilters && (
				<Button
					onClick={onReset}
					variant='outlined'
					color='inherit'
					aria-label='Сбросить все фильтры и группировку'
					sx={{
						...COMMON_BUTTON_SX,
						minWidth: 'auto',
						color: '#9ca3af',
					}}
				>
					<RefreshCwIcon sx={{ fontSize: 14, mr: 1 }} />
					Сбросить
				</Button>
			)}
		</Box>
	)
}
