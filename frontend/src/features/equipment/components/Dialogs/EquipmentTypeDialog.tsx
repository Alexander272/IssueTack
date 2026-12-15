import { useState, type FC } from 'react'
import type { Dispatch, SetStateAction } from 'react'
import {
	Box,
	Button,
	Checkbox,
	Dialog,
	DialogActions,
	DialogContent,
	DialogTitle,
	FormControlLabel,
	FormHelperText,
	IconButton,
	MenuItem,
	TextField,
	Tooltip,
	Typography,
	useMediaQuery,
	useTheme,
} from '@mui/material'
import { Controller, useForm, useWatch } from 'react-hook-form'
import { InfoIcon, XIcon } from 'lucide-mui'
import { toast } from 'react-toastify'

import type { IEquipmentType, IEquipmentTypeDTO } from '../../types/equipment'
import {
	EQUIPMENT_TYPE_KIND_OPTIONS,
	EQUIPMENT_UNIT_OPTIONS,
	canTrackQuantity,
} from '../../types/equipment'
import { TYPE_ICONS, TYPE_ICON_KEYS, resolveTypeIcon, type TypeIconKey } from '../../typeIcons'
import {
	useCreateEquipmentTypeMutation,
	useUpdateEquipmentTypeMutation,
	useDeleteEquipmentTypeMutation,
} from '../../equipmentApiSlice'
import { ConfirmDialog } from '@/components/Dialogs/ConfirmDialog'

type Props = {
	open: boolean
	onClose: () => void
	type?: IEquipmentType | null
	setType?: Dispatch<SetStateAction<IEquipmentTypeDTO | null>>
}

const CATEGORIES = EQUIPMENT_TYPE_KIND_OPTIONS

export const EquipmentTypeDialog: FC<Props> = ({ open, onClose, type, setType }) => {
	const theme = useTheme()
	// На телефоне диалог типа — во весь экран.
	const isMobile = useMediaQuery(theme.breakpoints.down('sm'))
	const isEdit = Boolean(type?.id)
	const [deleteOpen, setDeleteOpen] = useState(false)

	const [create, { isLoading: isCreating }] = useCreateEquipmentTypeMutation()
	const [update, { isLoading: isUpdating }] = useUpdateEquipmentTypeMutation()
	const [remove, { isLoading: isDeleting }] = useDeleteEquipmentTypeMutation()

	const { control, handleSubmit, formState } = useForm<IEquipmentTypeDTO>({
		values: type
			? {
					id: type.id,
					name: type.name,
					kind: type.kind,
					icon: type.icon,
					quantityTracked: type.quantityTracked,
					showInLicenseList: type.showInLicenseList ?? false,
					unit: type.unit || 'piece',
					sortOrder: type.sortOrder,
				}
			: {
					id: undefined,
					name: '',
					kind: 'device',
					icon: '',
					quantityTracked: false,
					showInLicenseList: false,
					unit: 'piece',
					sortOrder: 0,
				},
		mode: 'onTouched',
	})
	// Название нужно для плитки «Авто»: она показывает иконку, которая будет
	// подобрана по текущему названию.
	const typeName = useWatch({ control, name: 'name' })
	const kind = useWatch({ control, name: 'kind' })
	const quantityAllowed = canTrackQuantity(kind)

	const isLoading = isCreating || isUpdating || isDeleting

	const saveHandler = handleSubmit(async form => {
		const dto: IEquipmentTypeDTO = {
			id: form.id,
			name: form.name,
			kind: form.kind,
			icon: form.icon,
			// Количественный учёт доступен только расходникам и периферии.
			quantityTracked: quantityAllowed ? Boolean(form.quantityTracked) : false,
			showInLicenseList: Boolean(form.showInLicenseList),
			unit: form.unit || 'piece',
			sortOrder: form.sortOrder ?? 0,
		}
		try {
			if (dto.id) {
				await update(dto).unwrap()
				toast.success('Тип обновлён')
			} else {
				await create(dto).unwrap()
				toast.success('Тип создан')
			}
			onClose()
		} catch {
			// Ошибку показывает apiSlice; диалог остаётся открытым.
		}
	})

	const handleDelete = async () => {
		if (!type?.id) return
		try {
			await remove(type.id).unwrap()
			toast.success('Тип удалён')
			setDeleteOpen(false)
			setType?.(null)
			onClose()
		} catch {
			// Ошибку показывает apiSlice; диалог подтверждения не закрываем.
		}
	}

	return (
		<>
			<Dialog
				open={open}
				onClose={onClose}
				fullWidth
				fullScreen={isMobile}
				maxWidth='sm'
				slotProps={{
					paper: { sx: { borderRadius: { xs: 0, sm: '12px' } } },
				}}
			>
				<DialogTitle
					component='div'
					sx={{
						m: 0,
						px: { xs: 1.5, sm: 3 },
						py: 2,
						display: 'flex',
						justifyContent: 'space-between',
						alignItems: 'center',
					}}
				>
					<Typography variant='h6' sx={{ fontWeight: 700 }}>
						{isEdit ? 'Редактирование типа' : 'Новый тип оборудования'}
					</Typography>
					<IconButton onClick={onClose}>
						<XIcon sx={{ fontSize: 18 }} />
					</IconButton>
				</DialogTitle>

				<form onSubmit={saveHandler}>
					<DialogContent dividers sx={{ px: { xs: 1.5, sm: 3 }, py: { xs: 2, sm: 2.5 } }}>
						<Box sx={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
							<Box>
								<Typography
									variant='caption'
									sx={{ fontWeight: 600, mb: 0.5, display: 'block', color: '#374151' }}
								>
									Название *
								</Typography>
								<Controller
									control={control}
									name='name'
									rules={{ required: 'Обязательное поле' }}
									render={({ field, fieldState }) => (
										<TextField
											{...field}
											fullWidth
											size='small'
											placeholder='Например: Веб-камера'
											error={Boolean(fieldState.error)}
											helperText={fieldState.error?.message}
										/>
									)}
								/>
							</Box>
							<Box>
								<Typography
									variant='caption'
									sx={{ fontWeight: 600, mb: 0.5, display: 'block', color: '#374151' }}
								>
									Категория *
								</Typography>
								<Controller
									control={control}
									name='kind'
									rules={{ required: 'Обязательное поле' }}
									render={({ field, fieldState }) => (
										<TextField
											{...field}
											select
											fullWidth
											size='small'
											error={Boolean(fieldState.error)}
											helperText={fieldState.error?.message}
										>
											{CATEGORIES.map(c => (
												<MenuItem key={c.value} value={c.value}>
													{c.label}
												</MenuItem>
											))}
										</TextField>
									)}
								/>
								<FormHelperText sx={{ mt: 0.5 }}>
									Комплектующие и расходники можно включить в физический состав; устройства и
									периферию — нет
								</FormHelperText>
							</Box>
							{quantityAllowed && (
								<Box>
									<FormControlLabel
										control={
											<Controller
												control={control}
												name='quantityTracked'
												render={({ field }) => (
													<Checkbox
														checked={Boolean(field.value)}
														onChange={event => field.onChange(event.target.checked)}
													/>
												)}
											/>
										}
										label={
											<Typography variant='body2'>
												Количественный учёт (без выдачи, позиции сливаются)
											</Typography>
										}
										sx={{ mx: 0 }}
									/>
									<Controller
										control={control}
										name='unit'
										render={({ field }) => (
											<TextField
												select
												fullWidth
												size='small'
												label='Единица измерения'
												value={field.value || 'piece'}
												onChange={field.onChange}
											>
												{EQUIPMENT_UNIT_OPTIONS.map(option => (
													<MenuItem key={option.value} value={option.value}>
														{option.label}
													</MenuItem>
												))}
											</TextField>
										)}
									/>
									<FormHelperText sx={{ mt: 0.5 }}>
										Режим можно сменить только у типа без позиций в учёте
									</FormHelperText>
								</Box>
							)}

							<Box>
								<FormControlLabel
									control={
										<Controller
											control={control}
											name='showInLicenseList'
											render={({ field }) => (
												<Checkbox
													checked={field.value === true}
													onChange={event => field.onChange(event.target.checked)}
												/>
											)}
										/>
									}
									label={
										<Box sx={{ display: 'flex', alignItems: 'center', gap: 0.5 }}>
											<Typography variant='body2'>
												Показывать в списке оборудования при выдаче лицензии
											</Typography>
											{/* Пояснение — тултипом за иконкой ⓘ, как в ToggleField
											    периодических задач: видимый текст под каждым полем
											    забивает форму. preventDefault/stopPropagation —
											    кнопка внутри label не должна переключать чекбокс. */}
											<Tooltip
												title='Только для лицензий: в реестре оборудования единицы этого типа видны всегда, флаг влияет лишь на выбор устройства при выдаче/переносе лицензии. Выключен по умолчанию — включайте только типы, на которые реально ставятся лицензии (компьютеры, серверы)'
												placement='top'
											>
												<IconButton
													size='small'
													aria-label='Подробнее о показе в списке лицензий'
													sx={{ p: 0.25, color: '#6b7280' }}
													onClick={e => {
														e.preventDefault()
														e.stopPropagation()
													}}
												>
													<InfoIcon sx={{ fontSize: 16 }} />
												</IconButton>
											</Tooltip>
										</Box>
									}
									sx={{ mx: 0 }}
								/>
							</Box>

							<Box>
								<Typography
									variant='caption'
									sx={{ fontWeight: 600, mb: 0.5, display: 'block', color: '#374151' }}
								>
									Иконка
								</Typography>
								<Controller
									control={control}
									name='icon'
									render={({ field }) => (
										<Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 1 }}>
											{(['', ...TYPE_ICON_KEYS] as string[]).map(key => {
												const selected = field.value === key
												// Плитка «Авто» показывает живую иконку по текущему названию.
												const { Icon, color, label } = key
													? TYPE_ICONS[key as TypeIconKey]
													: resolveTypeIcon({ typeName })
												return (
													<Tooltip
														key={key || 'auto'}
														title={
															key ? label : 'Авто — иконка подбирается по названию типа'
														}
														arrow
														slotProps={{ popper: { sx: { pointerEvents: 'none' } } }}
													>
														<Box
															component='button'
															type='button'
															aria-label={key ? label : 'Авто'}
															aria-pressed={selected}
															onClick={() => field.onChange(key)}
															sx={{
																width: 40,
																height: 40,
																p: 0,
																borderRadius: '8px',
																border: '1px solid #d1d5db',
																borderStyle: selected || key ? 'solid' : 'dashed',
																borderColor: selected
																	? '#0432a5'
																	: key
																		? '#d1d5db'
																		: '#9ca3af',
																outline: selected ? '1px solid #0432a5' : 'none',
																outlineOffset: 1,
																bgcolor: selected ? '#eef2ff' : '#fff',
																cursor: 'pointer',
																display: 'flex',
																alignItems: 'center',
																justifyContent: 'center',
															}}
														>
															<Icon sx={{ color, fontSize: 20 }} />
														</Box>
													</Tooltip>
												)
											})}
										</Box>
									)}
								/>
								<FormHelperText sx={{ mt: 0.5 }}>
									Пунктирная рамка — «Авто»: иконка подбирается по названию типа
								</FormHelperText>
							</Box>
						</Box>
					</DialogContent>

					<DialogActions
						sx={{
							px: { xs: 1.5, sm: 3 },
							py: 2,
							gap: 1,
							justifyContent: isEdit ? 'space-between' : 'flex-end',
						}}
					>
						{isEdit && (
							<Button
								type='button'
								variant='outlined'
								color='error'
								onClick={() => setDeleteOpen(true)}
								disabled={isDeleting}
								sx={{ textTransform: 'none', borderRadius: '8px' }}
							>
								Удалить
							</Button>
						)}
						<Box sx={{ display: 'flex', gap: 1 }}>
							<Button
								type='button'
								onClick={onClose}
								variant='outlined'
								sx={{
									textTransform: 'none',
									color: '#374151',
									borderColor: '#d1d5db',
									borderRadius: '8px',
								}}
							>
								Отмена
							</Button>
							<Button
								type='submit'
								variant='contained'
								disabled={isLoading || !formState.isValid || (isEdit && !formState.isDirty)}
								sx={{
									textTransform: 'none',
									px: 3,
									borderRadius: '8px',
									bgcolor: '#0432a5',
									'&:hover': { bgcolor: '#002d91' },
								}}
							>
								{isEdit ? 'Сохранить' : 'Создать'}
							</Button>
						</Box>
					</DialogActions>
				</form>
			</Dialog>

			<ConfirmDialog
				open={deleteOpen}
				title='Удаление типа оборудования'
				message={`Удалить тип «${type?.name}»?`}
				confirmLabel='Удалить'
				confirmColor='error'
				onConfirm={handleDelete}
				onCancel={() => setDeleteOpen(false)}
			/>
		</>
	)
}
