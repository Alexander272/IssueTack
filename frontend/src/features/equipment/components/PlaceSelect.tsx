import { type FC, type HTMLAttributes, type Key, type ReactNode } from 'react'
import { Autocomplete, Box, TextField, Typography, type FilterOptionsState } from '@mui/material'
import type { AutocompleteRenderInputParams } from '@mui/material/Autocomplete'

import { CornerDownRightIcon } from 'lucide-mui'
import { placeOptionLabel, usePlaceOptions, type PlaceOption } from './placeOptions'

export type PlaceValue = {
	// Выбор площадки целиком — siteId задан, locationId пуст. Выбор локации
	// пишет оба поля; очистка обнуляет оба. Никаких новых справочников из форм
	// equipment создать нельзя — локации заводятся только в карточке площадки.
	siteId: string | null
	locationId: string | null
}

type CommonProps = {
	label?: string
	// Формы оборудования уже рисуют подпись над контролом через Field.
	hideLabel?: boolean
	placeholder?: string
	helperText?: string
	error?: boolean
	disabled?: boolean
}

type SingleProps = CommonProps & {
	multiple?: false
	value: PlaceValue
	onChange: (value: PlaceValue) => void
}

type MultipleProps = CommonProps & {
	multiple: true
	value: PlaceValue[]
	onChange: (value: PlaceValue[]) => void
	limitTags?: number
}

type Props = SingleProps | MultipleProps

// Ищем и по площадке, и по расположению: «Склад» должен находить все локации
// склада и саму площадку. Стандартный фильтр MUI смотрит лишь на getOptionLabel,
// которого для дочерних строк было бы недостаточно.
const filterOptions = (opts: PlaceOption[], state: FilterOptionsState<PlaceOption>) => {
	const query = state.inputValue.trim().toLowerCase()
	if (!query) return opts

	// 1. Собираем ID площадок, которые совпали сами ИЛИ у которых совпала хотя бы одна локация
	const matchedSiteIds = new Set<string | number>()
	const directlyMatchedSiteIds = new Set<string | number>()

	opts.forEach(opt => {
		const siteMatch = opt.siteName.toLowerCase().includes(query)
		const locMatch = opt.kind === 'location' && opt.locationName.toLowerCase().includes(query)

		if (siteMatch) {
			matchedSiteIds.add(opt.siteId)
			directlyMatchedSiteIds.add(opt.siteId)
		}
		if (locMatch) {
			matchedSiteIds.add(opt.siteId)
		}
	})

	// 2. Фильтруем исходный массив, сохраняя структуру дерева
	return opts.filter(opt => {
		// Показываем заголовок площадки, если совпала она сама или любая её локация
		if (opt.kind === 'site') {
			return matchedSiteIds.has(opt.siteId)
		}

		// Если пользователь ввёл название самой площадки — показываем все её локации
		if (directlyMatchedSiteIds.has(opt.siteId)) {
			return true
		}

		// Иначе показываем только те локации, которые совпали с поисковым запросом
		return opt.locationName.toLowerCase().includes(query)
	})
}

const optionToValue = (option: PlaceOption): PlaceValue =>
	option.kind === 'site'
		? { siteId: option.siteId, locationId: null }
		: { siteId: option.siteId, locationId: option.locationId }

// Один контрол вместо двух полей «Площадка» и «Расположение». Список заранее
// сплющивается: площадка, сразу её локации, следующая площадка. Отдельного
// пункта «Вся площадка» нет — строка площадки сама выглядит как заголовок
// группы и выбирает площадку целиком обычным кликом по варианту.
// multiple — тот же контрол для фильтров: несколько площадок/локаций одновременно.
export const PlaceSelect: FC<Props> = props => {
	const {
		label = 'Место',
		hideLabel = false,
		placeholder = '— Выберите место —',
		helperText,
		error = false,
		disabled = false,
	} = props
	const { options, isLoading } = usePlaceOptions()

	const toOption = (value: PlaceValue): PlaceOption | null => {
		if (value.locationId) {
			const location = options.find(o => o.kind === 'location' && o.locationId === value.locationId)
			if (location) return location
		}
		if (value.siteId) return options.find(o => o.kind === 'site' && o.siteId === value.siteId) ?? null
		return null
	}

	const renderOption = (
		optionProps: HTMLAttributes<HTMLLIElement> & { key?: Key },
		option: PlaceOption,
	): ReactNode => {
		const { key, ...rest } = optionProps

		if (option.kind === 'site') {
			return (
				<Box
					component='li'
					key={key}
					{...rest}
					sx={{
						'&.MuiAutocomplete-option': {
							px: 2,
							py: 1,
							display: 'flex',
							alignItems: 'center',
							justifyContent: 'space-between',
							gap: 1,
							borderTop: '1px solid',
							borderColor: 'divider',
							'&:first-of-type': { borderTop: 'none' },
						},
					}}
				>
					<Box sx={{ display: 'flex', alignItems: 'center', gap: 1, minWidth: 0 }}>
						<Typography
							sx={{ fontSize: '0.875rem', fontWeight: 600, color: 'text.primary' }}
							noWrap
						>
							{option.siteName}
						</Typography>
						{option.isHidden && (
							<Typography
								component='span'
								sx={{ fontSize: '0.6875rem', color: 'text.disabled', flexShrink: 0 }}
							>
								только оборудование
							</Typography>
						)}
					</Box>
				</Box>
			)
		}

		return (
			<Box
				component='li'
				key={key}
				{...rest}
				sx={{
					'&.MuiAutocomplete-option': {
						pl: 4.5,
						pr: 2,
						py: 0.75,
						display: 'flex',
						alignItems: 'center',
						gap: 1,
					},
				}}
			>
				<CornerDownRightIcon sx={{ fontSize: 14, color: 'text.disabled', flexShrink: 0 }} />
				<Typography sx={{ fontSize: '0.875rem', color: 'text.secondary' }} noWrap>
					{option.locationName}
				</Typography>
			</Box>
		)
	}

	const renderInput = (params: AutocompleteRenderInputParams) => (
		<TextField
			{...params}
			label={hideLabel ? undefined : label}
			placeholder={placeholder}
			error={error}
			helperText={
				helperText ??
				(options.length === 0 && !isLoading ? 'Добавьте площадку в справочнике' : undefined)
			}
		/>
	)

	const common = {
		fullWidth: true,
		options,
		filterOptions,
		getOptionLabel: placeOptionLabel,
		getOptionKey: (option: PlaceOption) => option.key,
		isOptionEqualToValue: (option: PlaceOption, current: PlaceOption) => option.key === current.key,
		disabled,
		loading: isLoading,
		noOptionsText: options.length ? 'Ничего не найдено' : 'Площадки не добавлены',
		renderOption,
		renderInput,
	}

	if (props.multiple) {
		const selected = props.value.map(toOption).filter((option): option is PlaceOption => option !== null)
		return (
			<Autocomplete
				{...common}
				multiple
				disableCloseOnSelect
				limitTags={props.limitTags ?? 1}
				value={selected}
				onChange={(_event, values: PlaceOption[]) => props.onChange(values.map(optionToValue))}
			/>
		)
	}

	const selected = toOption(props.value)
	return (
		<Autocomplete
			{...common}
			value={selected}
			onChange={(_event, option: PlaceOption | null) =>
				props.onChange(option ? optionToValue(option) : { siteId: null, locationId: null })
			}
		/>
	)
}
