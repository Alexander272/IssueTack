import type { FC } from 'react'
import { Autocomplete, Box, Button, TextField } from '@mui/material'
import { FileDownIcon, SearchIcon, XIcon } from 'lucide-mui'

import { SearchPaletteButton } from '@/features/search/SearchPaletteButton'
import { useGetAllSitesQuery } from '@/features/sites/sitesApiSlice'
import type { LicenseStatus } from '../types/license'

const STATUS_OPTIONS: { value: LicenseStatus | ''; label: string }[] = [
	{ value: '', label: 'Все статусы' },
	{ value: 'expiring', label: 'Истекают скоро' },
	{ value: 'expired', label: 'Истекли' },
	{ value: 'active', label: 'Активные' },
	{ value: 'perpetual', label: 'Бессрочные' },
	{ value: 'pending', label: 'Не активированы' },
]

type Props = {
	search: string
	onSearchChange: (value: string) => void
	status: LicenseStatus | ''
	onStatusChange: (value: LicenseStatus | '') => void
	siteId: string | null
	onSiteChange: (value: string | null) => void
	// Экспорт текущей выборки (по тем же фильтрам) в XLSX; нет — кнопки нет.
	onExport?: () => void
	// «Сбросить фильтры» — видна только при активном отборе (showReset).
	onResetFilters?: () => void
	showReset?: boolean
}

// Тулбар-плашка списка лицензий: поиск и фильтры в одной карточке, как у
// оборудования. Сброс страницы при смене фильтров — на контейнере списка.
export const Toolbar: FC<Props> = ({
	search,
	onSearchChange,
	status,
	onStatusChange,
	siteId,
	onSiteChange,
	onExport,
	onResetFilters,
	showReset,
}) => {
	const { data: sitesData } = useGetAllSitesQuery()
	const sites = sitesData?.data ?? []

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
				placeholder='Поиск: название, вендор, магазин или держатель…'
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
			<Autocomplete
				options={STATUS_OPTIONS}
				getOptionLabel={o => o.label}
				getOptionKey={option => option.value}
				isOptionEqualToValue={(o, v) => o.value === v.value}
				value={STATUS_OPTIONS.find(o => o.value === status) ?? STATUS_OPTIONS[0]}
				onChange={(_e, value) => onStatusChange(value?.value ?? '')}
				sx={{ minWidth: { xs: 0, sm: 200 }, flexShrink: 0 }}
				renderInput={params => <TextField {...params} label='Статус' />}
			/>
			<Autocomplete
				options={sites}
				getOptionLabel={s => s.name}
				getOptionKey={option => option.id}
				isOptionEqualToValue={(o, v) => o.id === v.id}
				value={sites.find(s => s.id === siteId) ?? null}
				onChange={(_e, value) => onSiteChange(value?.id ?? null)}
				sx={{ minWidth: { xs: 0, sm: 220 }, flexShrink: 0 }}
				renderInput={params => <TextField {...params} label='Площадка' placeholder='Все площадки' />}
			/>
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
			{onExport && (
				<Button
					variant='outlined'
					color='inherit'
					onClick={onExport}
					sx={{
						flexShrink: 0,
						height: 40,
						borderColor: '#c4c4c4',
						textTransform: 'none',
						whiteSpace: 'nowrap',
						width: { xs: '100%', sm: 'auto' },
						color: '#9ca3af',
					}}
				>
					<FileDownIcon sx={{ fontSize: 18, mr: 1 }} />
					Экспорт
				</Button>
			)}
		</Box>
	)
}
