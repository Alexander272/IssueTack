import { type FC, type MouseEvent } from 'react'
import {
	Autocomplete,
	Box,
	Button,
	IconButton,
	Popover as MuiPopover,
	TextField,
	ToggleButton,
	ToggleButtonGroup,
	Typography,
} from '@mui/material'
import { XIcon } from 'lucide-mui'

import { useGetAllEquipmentTypesQuery } from '../../equipmentApiSlice'
import { EQUIPMENT_FILTER_STATUS_OPTIONS } from '../../types/equipment'
import { useGetRealmUsersQuery } from '@/features/user/usersApiSlice'
import { SelectWithFilter, type Option } from '@/components/SelectWithFilter/SelectWithFilter'
import { PlaceSelect } from '../PlaceSelect'
import type { EquipmentFilters, TypeFilter } from './types'

type Props = {
	anchorEl: HTMLElement
	filters: EquipmentFilters
	// Значения применяются сразу; текстовый поиск дебаунсится в списке.
	onChange: (patch: Partial<EquipmentFilters>) => void
	onReset: () => void
	onClose: () => void
}

// Подписи и разделители — те же, что в tasks/components/filters/Popover.tsx:
// CAPS-заголовок над контролом, а не плавающий label внутри поля.
const SECTION_TITLE_SX = {
	fontSize: 12,
	fontWeight: 600,
	color: '#57606a',
	textTransform: 'uppercase' as const,
	mb: 0.75,
}

const SECTION_BOX_SX = {
	mb: 2,
	pb: 2,
	borderBottom: '1px solid #eaeef2',
}

// Поповер привязан к кнопке «Фильтры», как на странице заявок. Запрос здесь
// дешёвый, поэтому каждое изменение уходит сразу — отдельной кнопки
// «Применить» нет, остаётся только «Сбросить».
export const FilterPopover: FC<Props> = ({ anchorEl, filters, onChange, onReset, onClose }) => {
	const { data: typesData, isLoading: typesLoading } = useGetAllEquipmentTypesQuery()
	const { data: usersData, isLoading: usersLoading } = useGetRealmUsersQuery()

	const handleTypeChange = (_e: MouseEvent<HTMLElement>, value: TypeFilter | null) => {
		if (value) onChange({ typeFilter: value })
	}

	const handleWarrantyChange = (_e: MouseEvent<HTMLElement>, value: number | null) => {
		if (value !== null) onChange({ warrantyWithinDays: value })
	}

	const typeOptions: Option[] = (typesData?.data ?? []).map(type => ({
		id: type.id,
		label: type.name,
	}))
	const holderOptions: Option[] = (usersData?.data ?? []).map(user => ({
		id: user.id,
		label: `${user.lastName} ${user.firstName} (${user.username})`,
	}))
	const selectedTypes = typeOptions.filter(option => filters.typeIds.includes(option.id))
	const selectedHolders = holderOptions.filter(option => filters.holderIds.includes(option.id))

	return (
		<MuiPopover
			open
			anchorEl={anchorEl}
			onClose={onClose}
			anchorOrigin={{ vertical: 'bottom', horizontal: 'right' }}
			transformOrigin={{ vertical: 'top', horizontal: 'right' }}
			slotProps={{
				paper: {
					sx: {
						boxSizing: 'border-box',
						width: { xs: 'calc(100vw - 32px)', sm: 420 },
						maxWidth: 'calc(100vw - 32px)',
						maxHeight: '85vh',
						overflowY: 'auto',
						borderRadius: '10px',
						boxShadow: '0 10px 30px rgba(0,0,0,0.12)',
						mt: 0.5,
					},
				},
			}}
		>
			<Box sx={{ width: '100%', p: 2 }}>
				<Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', mb: 2 }}>
					<Typography sx={{ fontWeight: 700, fontSize: '1rem', color: '#1f2937' }}>Фильтры</Typography>
					<IconButton onClick={onClose} aria-label='Закрыть'>
						<XIcon sx={{ fontSize: 18 }} />
					</IconButton>
				</Box>

				<Box sx={SECTION_BOX_SX}>
					<Typography sx={SECTION_TITLE_SX}>Вид</Typography>
					<ToggleButtonGroup
						exclusive
						value={filters.typeFilter}
						color='primary'
						onChange={handleTypeChange}
						sx={{ width: '100%', height: 40 }}
					>
						<ToggleButton value='all' sx={{ textTransform: 'none', px: 2, borderRadius: 2, flexGrow: 1 }}>
							Все
						</ToggleButton>
						<ToggleButton value='unit' sx={{ textTransform: 'none', px: 2, flexGrow: 1 }}>
							Единицы
						</ToggleButton>
						<ToggleButton value='kit' sx={{ textTransform: 'none', px: 2, borderRadius: 2, flexGrow: 1 }}>
							Комплекты
						</ToggleButton>
					</ToggleButtonGroup>
				</Box>

				<Box sx={SECTION_BOX_SX}>
					<Typography sx={SECTION_TITLE_SX}>Статус</Typography>
					<Autocomplete
						multiple
						fullWidth
						limitTags={1}
						disableCloseOnSelect
						options={EQUIPMENT_FILTER_STATUS_OPTIONS}
						value={EQUIPMENT_FILTER_STATUS_OPTIONS.filter(option =>
							filters.statuses.includes(option.value),
						)}
						getOptionLabel={option => option.label}
						getOptionKey={option => option.value}
						isOptionEqualToValue={(option, current) => option.value === current.value}
						onChange={(_e, options) => onChange({ statuses: options.map(option => option.value) })}
						noOptionsText='Статусы не найдены'
						renderInput={params => <TextField {...params} placeholder='Выберите...' />}
					/>
				</Box>

				<Box sx={SECTION_BOX_SX}>
					<Typography sx={SECTION_TITLE_SX}>Гарантия истекает</Typography>
					<ToggleButtonGroup
						exclusive
						value={filters.warrantyWithinDays}
						color='primary'
						onChange={handleWarrantyChange}
						sx={{ width: '100%', height: 40 }}
					>
						<ToggleButton value={0} sx={{ textTransform: 'none', px: 2, borderRadius: 2, flexGrow: 1 }}>
							Неважно
						</ToggleButton>
						<ToggleButton value={30} sx={{ textTransform: 'none', px: 2, flexGrow: 1 }}>
							За 30 дней
						</ToggleButton>
						<ToggleButton value={90} sx={{ textTransform: 'none', px: 2, borderRadius: 2, flexGrow: 1 }}>
							За 90 дней
						</ToggleButton>
					</ToggleButtonGroup>
				</Box>

				<Box sx={SECTION_BOX_SX}>
					<Typography sx={SECTION_TITLE_SX}>Тип оборудования</Typography>
					<SelectWithFilter
						placeholder='Выберите...'
						values={selectedTypes}
						options={typeOptions}
						isLoading={typesLoading}
						onChange={values => onChange({ typeIds: values.map(value => value.id) })}
					/>
				</Box>

				<Box sx={SECTION_BOX_SX}>
					<Typography sx={SECTION_TITLE_SX}>Закреплено за</Typography>
					<SelectWithFilter
						placeholder='Выберите...'
						values={selectedHolders}
						options={holderOptions}
						isLoading={usersLoading}
						onChange={values => onChange({ holderIds: values.map(value => value.id) })}
					/>
				</Box>

				<Box sx={{ mb: 1 }}>
					<Typography sx={SECTION_TITLE_SX}>Место</Typography>
					<PlaceSelect
						multiple
						hideLabel
						placeholder='Выберите...'
						value={filters.places}
						onChange={places =>
							onChange({
								places: places.map(place => ({
									siteId: place.siteId ?? '',
									locationId: place.locationId,
								})),
							})
						}
					/>
				</Box>

				<Button onClick={onReset} sx={{ textTransform: 'none', alignSelf: 'flex-start' }}>
					Сбросить
				</Button>
			</Box>
		</MuiPopover>
	)
}
