import type { FC } from 'react'
import { Box, Button, IconButton, Popover as MuiPopover, Typography } from '@mui/material'
import { DatePicker } from '@mui/x-date-pickers/DatePicker'
import { XIcon } from 'lucide-mui'
import dayjs from 'dayjs'

import { DateTextField } from '@/components/DatePicker/DatePicker'
import { SelectWithFilter, type Option } from '@/components/SelectWithFilter/SelectWithFilter'
import { useGetAllSitesQuery } from '@/features/sites/sitesApiSlice'
import type { LicenseFilterValues } from '../types/license'
import { useGetLicenseCategoriesQuery, useGetLicenseHoldersQuery } from '../licensesApiSlice'

type Props = {
	anchorEl: HTMLElement
	filters: LicenseFilterValues
	// Значения применяются сразу (как у оборудования); «Сбросить» чистит только
	// измерения поповера — поиск и фасет-чипы сбрасывает тулбар целиком.
	onChange: (patch: Partial<LicenseFilterValues>) => void
	onReset: () => void
	onClose: () => void
}

// Подписи и разделители — те же, что в equipment FilterPopover / tasks Popover.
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

// Поповер фильтров лицензий — зеркало оборудования: кнопка «Фильтры» в тулбаре,
// каждое изменение уходит сразу. Статус/места здесь нет — это фасет-чипы сводки
// (дубль давал бы пересечение И с пустым результатом).
export const FilterPopover: FC<Props> = ({ anchorEl, filters, onChange, onReset, onClose }) => {
	const { data: categoriesData, isLoading: categoriesLoading } = useGetLicenseCategoriesQuery()
	const { data: sitesData, isLoading: sitesLoading } = useGetAllSitesQuery()
	const { data: holdersData, isLoading: holdersLoading } = useGetLicenseHoldersQuery()

	const categoryOptions: Option[] = (categoriesData?.data ?? []).map(category => ({
		id: category.id,
		label: category.name,
	}))
	const siteOptions: Option[] = (sitesData?.data ?? []).map(site => ({ id: site.id, label: site.name }))
	const holderOptions: Option[] = (holdersData?.data?.users ?? []).map(user => ({
		id: user.id,
		label: `${user.lastName} ${user.firstName} (${user.username})`.trim(),
	}))
	// Устройства-держатели: только с открытыми выдачами лицензий (бэкенд distinct
	// со скоупом категорий актора). Подпись — имя + серийник/инвентарный/место,
	// чтобы одноимённые единицы различались и искались по номерам.
	const equipmentOptions: Option[] = (holdersData?.data?.equipments ?? []).map(unit => {
		const details = [
			unit.serialNumber ? `S/N ${unit.serialNumber}` : '',
			unit.inventoryNumber ? `Инв. №${unit.inventoryNumber}` : '',
			[unit.siteName, unit.locationName].filter(Boolean).join(' · '),
		].filter(Boolean)
		return { id: unit.id, label: [unit.name, ...details].join(' · ') }
	})

	const selectedCategories = categoryOptions.filter(option => filters.categoryIds.includes(option.id))
	const selectedSites = siteOptions.filter(option => filters.siteIds.includes(option.id))
	const selectedHolders = holderOptions.filter(option => filters.holderIds.includes(option.id))
	const selectedEquipment = equipmentOptions.filter(option => filters.equipmentIds.includes(option.id))

	const handleDateChange =
		(key: 'expiresFrom' | 'expiresTo') =>
		(value: unknown): void => {
			const date = value as dayjs.Dayjs | null
			onChange({ [key]: date ? date.format('YYYY-MM-DD') : '' })
		}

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
					<Typography sx={SECTION_TITLE_SX}>Категория</Typography>
					<SelectWithFilter
						placeholder='Выберите...'
						values={selectedCategories}
						options={categoryOptions}
						isLoading={categoriesLoading}
						onChange={values => onChange({ categoryIds: values.map(value => value.id) })}
					/>
				</Box>


				<Box sx={SECTION_BOX_SX}>
					<Typography sx={SECTION_TITLE_SX}>Площадка</Typography>
					<SelectWithFilter
						placeholder='Выберите...'
						values={selectedSites}
						options={siteOptions}
						isLoading={sitesLoading}
						onChange={values => onChange({ siteIds: values.map(value => value.id) })}
					/>
				</Box>

				<Box sx={SECTION_BOX_SX}>
					<Typography sx={SECTION_TITLE_SX}>Сотрудник</Typography>
					<SelectWithFilter
						placeholder='Выберите...'
						values={selectedHolders}
						options={holderOptions}
						isLoading={holdersLoading}
						onChange={values => onChange({ holderIds: values.map(value => value.id) })}
					/>
				</Box>

				<Box sx={SECTION_BOX_SX}>
					<Typography sx={SECTION_TITLE_SX}>Устройство</Typography>
					<SelectWithFilter
						placeholder='Выберите...'
						values={selectedEquipment}
						options={equipmentOptions}
						isLoading={holdersLoading}
						onChange={values => onChange({ equipmentIds: values.map(value => value.id) })}
					/>
				</Box>

				<Box sx={{ mb: 1 }}>
					<Typography sx={SECTION_TITLE_SX}>Срок действия</Typography>
					<Box sx={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 1 }}>
						<DatePicker
							label='С'
							value={filters.expiresFrom ? dayjs(filters.expiresFrom) : null}
							onChange={handleDateChange('expiresFrom')}
							slots={{ textField: DateTextField }}
							slotProps={{ textField: { fullWidth: true, size: 'small' } }}
						/>
						<DatePicker
							label='По'
							value={filters.expiresTo ? dayjs(filters.expiresTo) : null}
							onChange={handleDateChange('expiresTo')}
							slots={{ textField: DateTextField }}
							slotProps={{ textField: { fullWidth: true, size: 'small' } }}
						/>
					</Box>
				</Box>

				<Button onClick={onReset} sx={{ textTransform: 'none', alignSelf: 'flex-start' }}>
					Сбросить
				</Button>
			</Box>
		</MuiPopover>
	)
}
