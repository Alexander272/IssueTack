import type { FC } from 'react'
import { Autocomplete, Box, Button, TextField } from '@mui/material'
import { SearchIcon, XIcon } from 'lucide-mui'

import { SearchPaletteButton } from '@/features/search/SearchPaletteButton'
import { useGetAllSitesQuery } from '@/features/sites/sitesApiSlice'

type Props = {
	search: string
	onSearchChange: (value: string) => void
	// Статус-фильтр распущен в фасеты-чипы сводки (SummaryChips) — дубль здесь
	// давал бы пересечение И с пустым результатом; экспорт живёт в шапке страницы.
	// Тулбар: поиск · площадка · сброс.
	siteId: string | null
	onSiteChange: (value: string | null) => void
	// «Сбросить фильтры» — видна только при активном отборе (showReset).
	onResetFilters?: () => void
	showReset?: boolean
}

// Тулбар-плашка списка лицензий: поиск и фильтры в одной карточке, как у
// оборудования. Сброс страницы при смене фильтров — на контейнере списка.
export const Toolbar: FC<Props> = ({ search, onSearchChange, siteId, onSiteChange, onResetFilters, showReset }) => {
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
		</Box>
	)
}
