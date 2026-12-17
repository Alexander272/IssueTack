import { type FC, useMemo, useRef, useState } from 'react'
import {
	Autocomplete,
	autocompleteClasses,
	type AutocompleteCloseReason,
	Box,
	ClickAwayListener,
	IconButton,
	InputAdornment,
	Popper,
	type PopperProps,
	Stack,
	styled,
	type SxProps,
	TextField,
	type Theme,
	Tooltip,
	useTheme,
} from '@mui/material'

import { XIcon } from 'lucide-mui'

import { useFitCount } from '@/hooks/useFitCount'
import { measureTextWidth } from '@/utils/textMeasure'
import { SearchIcon } from '../Icons/SearchIcon'
import { ListboxComponent } from './Listbox'

export type Option = {
	id: string
	label: string
}

type Props = {
	label?: string
	placeholder?: string
	headerLabel?: string
	values: Option[]
	options: Option[]
	disabled?: boolean
	onChange: (values: Option[]) => void
	isLoading?: boolean
	onFocus?: () => void
	sx?: SxProps<Theme>
}

export const SelectWithFilter: FC<Props> = ({
	label,
	placeholder,
	headerLabel,
	values,
	options,
	onChange,
	disabled,
	isLoading,
	onFocus,
	sx,
}) => {
	const theme = useTheme()
	const [anchor, setAnchor] = useState<HTMLInputElement | null>(null)
	const [inputValue, setInputValue] = useState('')
	const inputRef = useRef<HTMLInputElement | null>(null)
	// Наведение на закрытое поле: рядом с бейджем «+N» появляется кнопка очистки
	// выбранного (крестик в поиске попапа чистит запрос, а не выбранное).
	const [fieldHovered, setFieldHovered] = useState(false)

	const openHandler = (e: React.MouseEvent<HTMLElement>) => {
		if (!disabled) {
			setAnchor(e.currentTarget as HTMLInputElement)
		}
	}
	const closeHandler = () => {
		setAnchor(null)
	}

	const sortedOptions = useMemo(() => {
		const selectedSet = new Set(values.map(v => v.id))

		return [...values, ...options.filter(o => !selectedSet.has(o.id))]
	}, [options, values])

	const fullValue = useMemo(() => {
		return values.map(v => v.label).join('; ')
	}, [values])

	// Сколько подписей влезает в поле: общий хук замера (canvas + ResizeObserver),
	// остаток — бейджем «+N». Минимум один: длинная первая подпись обрежется CSS.
	const labels = values.map(v => v.label)
	const visibleCount = useFitCount(inputRef, labels, {
		separator: '; ',
		inset: el => {
			const s = window.getComputedStyle(el)
			return (parseFloat(s.paddingLeft) || 0) + (parseFloat(s.paddingRight) || 0)
		},
		reserveForHidden: (n, font) => measureTextWidth(`+${n}`, font) + 24,
		minVisible: 1,
	})
	const displayValue = labels.slice(0, visibleCount).join('; ')
	const extraCount = labels.length - visibleCount

	return (
		<Stack sx={{ width: '100%', ...sx }}>
			<Tooltip title={fullValue} placement='top-start' disableInteractive>
				<TextField
					label={label}
					placeholder={placeholder}
					value={displayValue}
					onClick={openHandler}
					onMouseEnter={() => setFieldHovered(true)}
					onMouseLeave={() => setFieldHovered(false)}
					disabled={disabled}
					slotProps={{
						input: {
							// При наведении рядом с бейджем «+N» — кнопка очистки ВЫБРАННОГО
							// (крестик в поисковом поле попапа чистит только запрос).
							endAdornment:
								extraCount > 0 || fieldHovered ? (
									<InputAdornment position='end' sx={{ ml: 0.5 }}>
										<Box sx={{ display: 'inline-flex', alignItems: 'center', gap: 0.5 }}>
											{fieldHovered && values.length > 0 && (
												<IconButton
													size='small'
													aria-label='Очистить выбранное'
													title='Очистить выбранное'
													sx={{ p: 0.25, color: 'text.secondary', '&:hover': { color: 'error.main' } }}
													onClick={e => {
														e.stopPropagation()
														onChange([])
													}}
												>
													<XIcon sx={{ fontSize: 14 }} />
												</IconButton>
											)}
											{extraCount > 0 && (
												<Box
													component='span'
													sx={t => ({
														display: 'inline-flex',
														alignItems: 'center',
														justifyContent: 'center',
														bgcolor: t.palette.primary.main + '14', // Мягкий акцентный фон (8% прозрачности)
														color: 'primary.main',
														border: '1px solid',
														borderColor: t.palette.primary.main + '33',
														fontSize: 12,
														fontWeight: 600,
														px: 0.75,
														height: 22,
														borderRadius: 1,
														lineHeight: 1,
														userSelect: 'none',
														whiteSpace: 'nowrap',
													})}
												>
													+{extraCount}
												</Box>
											)}
										</Box>
									</InputAdornment>
								) : null,
						},
						htmlInput: {
							ref: (node: HTMLInputElement | null) => {
								inputRef.current = node
							},
							readOnly: true,
							sx: {
								cursor: 'pointer',
								overflow: 'hidden',
								textOverflow: 'ellipsis',
								whiteSpace: 'nowrap',
							},
						},
						...(label && {
							inputLabel: {
								shrink: Boolean(anchor) || Boolean(values.length),
							},
						}),
					}}
				/>
			</Tooltip>

			<Popper
				open={Boolean(anchor)}
				anchorEl={anchor}
				placement='bottom-start'
				sx={{
					width: anchor ? anchor.getBoundingClientRect().width : 'auto',
					border: '1px solid #e1e4e8',
					boxShadow: `0 8px 24px rgba(149, 157, 165, 0.2)`,
					color: '#24292e',
					backgroundColor: '#fff',
					borderRadius: 2,
					zIndex: theme.zIndex.modal + 10,
					fontSize: 13,
				}}
			>
				<ClickAwayListener onClickAway={closeHandler}>
					<div>
						{headerLabel && (
							<Box
								sx={t => ({
									borderBottom: '1px solid #30363d',
									padding: '8px 10px',
									fontWeight: 600,
									...t.applyStyles('light', {
										borderBottom: '1px solid #eaecef',
									}),
								})}
							>
								{headerLabel}
							</Box>
						)}
						<Autocomplete
							open
							multiple
							onClose={(_event: React.ChangeEvent<object>, reason: AutocompleteCloseReason) => {
								if (reason === 'escape') {
									closeHandler()
								}
							}}
							value={values}
							inputValue={inputValue}
							onChange={(event, newValue, reason) => {
								// Крестик в поле поиска и Escape сбрасывают поисковый запрос,
								// а НЕ выбранные позиции: выбранное чистится только снятием
								// галочек в списке или кнопкой у бейджа «+N» в закрытом поле.
								if (reason === 'clear') {
									setInputValue('')
									return
								}
								if (
									event.type === 'keydown' &&
									((event as React.KeyboardEvent).key === 'Backspace' ||
										(event as React.KeyboardEvent).key === 'Delete') &&
									reason === 'removeOption'
								) {
									return
								}
								onChange(newValue)
							}}
							onInputChange={(_event, newInputValue, reason) => {
								if (reason !== 'input') return
								setInputValue(newInputValue)
							}}
							onFocus={onFocus}
							disableCloseOnSelect
							renderValue={() => null}
							loading={isLoading}
							loadingText='Поиск похожих значений...'
							noOptionsText='Ничего не найдено'
							renderOption={(props, option, state) => [props, option, state] as React.ReactNode}
							options={sortedOptions}
							getOptionLabel={option => option.label}
							getOptionKey={option => option.id}
							renderInput={params => (
								<TextField
									ref={params.slotProps.input.ref}
									autoFocus
									fullWidth
									placeholder='Поиск'
									sx={{ padding: '8px 16px', borderBottom: '1px solid #eaecef' }}
									slotProps={{
										...params.slotProps,
										input: {
											...params.slotProps.input,
											startAdornment: (
												<InputAdornment position='start'>
													<SearchIcon sx={{ fontSize: 16, ml: 1 }} />
												</InputAdornment>
											),
										},
									}}
								/>
							)}
							slotProps={{ listbox: { component: ListboxComponent } }}
							slots={{
								popper: PopperComponent,
							}}
						/>
					</div>
				</ClickAwayListener>
			</Popper>
		</Stack>
	)
}

interface PopperComponentProps {
	anchorEl?: PopperProps['anchorEl']
	disablePortal?: boolean
	open: boolean
}

function PopperComponent(props: PopperComponentProps) {
	// eslint-disable-next-line @typescript-eslint/no-unused-vars
	const { disablePortal, anchorEl, open, ...other } = props
	return <StyledAutocompletePopper {...other} />
}

const StyledAutocompletePopper = styled('div')(({ theme }) => ({
	[`& .${autocompleteClasses.paper}`]: {
		boxShadow: 'none',
		color: 'inherit',
		fontSize: 13,
	},
	[`& .${autocompleteClasses.listbox}`]: {
		padding: 0,
		// Базовый max-height: 40vh у MUI-listbox не должен капать внутренний
		// список Virtuoso (иначе строки обрезаются, а скроллить нечего).
		maxHeight: 'none',
		backgroundColor: '#fff',

		[`& .${autocompleteClasses.option}`]: {
			padding: 8,
			paddingBottom: 0,
			margin: 6,
			borderRadius: 8,

			[`&.${autocompleteClasses.focused}, &.${autocompleteClasses.focused}[aria-selected="true"]`]: {
				backgroundColor: theme.palette.action.hover,
			},
		},
		'& ul': {
			padding: 0,
			margin: 0,
		},
	},
}))
