import { useEffect, useMemo, useRef, type FC } from 'react'
import {
	Dialog,
	DialogContent,
	DialogTitle,
	Box,
	TextField,
	Button,
	Typography,
	DialogActions,
	Autocomplete,
	IconButton,
} from '@mui/material'
import { FormProvider, useForm, Controller } from 'react-hook-form'
import { InfoIcon, XIcon } from 'lucide-mui'
import { toast } from 'react-toastify'

import type { IEquipmentTypePeriodicTaskDTO, IEquipmentType } from '../../../types/equipment'
import type { Priority } from '@/features/tasks/types/task'
import type { PeriodicTaskDialogProps } from './types'
import { PRIORITY_MAP } from '@/features/tasks/constants/taskMaps'
import { EMPTY_FORM } from './types'
import { useAppSelector } from '@/hooks/redux'
import {
	useGetPeriodicTaskTemplateQuery,
	useCreatePeriodicTaskTemplateMutation,
	useUpdatePeriodicTaskTemplateMutation,
	useGetAllEquipmentTypesQuery,
} from '../../../equipmentApiSlice'
import { getRealm } from '@/features/realms/realmSlice'
import { CategoryField } from '@/components/FormFields'
import { Field, SectionDivider, SectionLabel } from './Field'
import { PeriodSection } from './PeriodSection'
import { ExtraSection } from './ExtraSection'
import { PeriodSummary } from './PeriodSummary'
import { ToggleField } from './ToggleField'
import { buildPayload, validatePayload } from './submit'

export const PeriodicTaskDialog: FC<PeriodicTaskDialogProps> = ({ open, onClose, templateId }) => {
	const realm = useAppSelector(getRealm)
	const isEditing = templateId !== null && templateId !== ''

	const { data: existingTemplate } = useGetPeriodicTaskTemplateQuery(templateId ?? '', { skip: !templateId })
	const { data: typesData } = useGetAllEquipmentTypesQuery()
	const equipmentTypes = typesData?.data ?? []

	const [createTemplate] = useCreatePeriodicTaskTemplateMutation()
	const [updateTemplate] = useUpdatePeriodicTaskTemplateMutation()

	// defaultValues — что показывать при открытии: данные шаблона в режиме
	// редактирования, пустая форма (с реалмом) при создании.
	const defaultValues = useMemo<IEquipmentTypePeriodicTaskDTO>(
		() => (isEditing ? (existingTemplate?.data ?? EMPTY_FORM) : { ...EMPTY_FORM, realmId: realm?.id ?? '' }),
		[isEditing, existingTemplate?.data, realm?.id],
	)

	const methods = useForm<IEquipmentTypePeriodicTaskDTO>({
		mode: 'onChange',
		defaultValues: EMPTY_FORM,
		values: defaultValues,
	})
	const { handleSubmit, control, formState, reset } = methods
	const { isValid } = formState

	// Повторное открытие после успешного создания не должно показывать прежние
	// значения: values-проп при совпадении содержимого форму не сбрасывает,
	// поэтому сбрасываем её на переходе «закрыто → открыто».
	const wasOpen = useRef(false)
	useEffect(() => {
		if (open && !wasOpen.current) reset(defaultValues)
		wasOpen.current = open
	}, [open, reset, defaultValues])

	const onSubmit = async (data: IEquipmentTypePeriodicTaskDTO) => {
		const payload = buildPayload(data)
		const validationError = validatePayload(payload)
		if (validationError) {
			toast.error(validationError)
			return
		}

		try {
			if (isEditing && data.id) {
				await updateTemplate(payload).unwrap()
				toast.success('Шаблон обновлён')
			} else {
				await createTemplate(payload).unwrap()
				toast.success('Шаблон создан')
			}
			onClose()
		} catch {
			// Ошибку показывает apiSlice; диалог остаётся открытым.
		}
	}

	return (
		<Dialog
			open={open}
			onClose={onClose}
			maxWidth='md'
			fullWidth
			slotProps={{
				paper: { sx: { borderRadius: { xs: 0, sm: '12px' } } },
			}}
		>
			<DialogTitle
				sx={{
					m: 0,
					px: { xs: 1.5, sm: 3 },
					py: 2,
					display: 'flex',
					justifyContent: 'space-between',
					alignItems: 'center',
				}}
			>
				<Box>
					<Typography variant='h6' sx={{ fontWeight: 700 }}>
						{isEditing ? 'Редактирование шаблона' : 'Новый шаблон периодической задачи'}
					</Typography>
					<Typography variant='caption' sx={{ color: '#6b7280', display: 'block', fontSize: '12px' }}>
						{isEditing
							? 'Измените параметры шаблона'
							: 'Будет применяться ко всему оборудованию выбранного типа'}
					</Typography>
				</Box>
				<IconButton onClick={onClose}>
					<XIcon sx={{ fontSize: 18 }} />
				</IconButton>
			</DialogTitle>

			<FormProvider {...methods}>
				<Box
					component='form'
					onSubmit={handleSubmit(onSubmit)}
					sx={{ display: 'flex', flexDirection: 'column', flex: 1 }}
				>
					<DialogContent dividers sx={{ px: { xs: 1.5, sm: 3 }, py: { xs: 2, sm: 2.5 } }}>
						{/* Основные параметры */}
						<SectionLabel>Основные параметры</SectionLabel>
						<Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5 }}>
							<Field label='Название' required>
								<Controller
									name='title'
									control={control}
									rules={{ required: 'Название обязательно' }}
									render={({ field, fieldState }) => (
										<TextField
											{...field}
											fullWidth
											size='small'
											error={!!fieldState.error}
											helperText={fieldState.error?.message}
											placeholder='Например: Плановое ТО ноутбуков'
										/>
									)}
								/>
							</Field>
							<Field label='Описание'>
								<Controller
									name='description'
									control={control}
									render={({ field }) => (
										<TextField
											{...field}
											fullWidth
											size='small'
											multiline
											rows={3}
											placeholder='Что нужно сделать при каждом запуске: чистка, диагностика, замена расходников...'
										/>
									)}
								/>
							</Field>
							<Field
								label='Тип оборудования'
								required
								hint='Задача будет создана для каждой единицы этого типа'
							>
								<Controller
									name='equipmentTypeId'
									control={control}
									rules={{ required: 'Выберите тип оборудования' }}
									render={({ field, fieldState }) => (
										<Autocomplete
											{...field}
											fullWidth
											options={equipmentTypes}
											getOptionLabel={(type: IEquipmentType) => type.name}
											getOptionKey={(type: IEquipmentType) => type.id}
											value={equipmentTypes.find(t => t.id === field.value) || null}
											onChange={(_e, val) => field.onChange(val?.id || '')}
											renderInput={params => (
												<TextField
													{...params}
													size='small'
													error={Boolean(fieldState.error)}
													helperText={fieldState.error?.message}
													placeholder='— Выберите тип —'
												/>
											)}
										/>
									)}
								/>
							</Field>
						</Box>

						<SectionDivider />

						{/* Периодичность */}
						<SectionLabel>Периодичность</SectionLabel>
						<PeriodSection />

						<Box sx={{ mt: 1.5 }}>
							<ExtraSection />
						</Box>
						<SectionDivider />

						<ToggleField<IEquipmentTypePeriodicTaskDTO>
							name='autoStartOnFirstAssign'
							title='Запускать автоматически после выдачи'
							description={checked =>
								checked
									? 'Отсчёт начнётся от даты выдачи: первый запуск = выдача + период.'
									: 'Первую заявку нужно будет запустить вручную.'
							}
						/>
						<ToggleField<IEquipmentTypePeriodicTaskDTO>
							name='autoStartOnInstall'
							title='Запускать автоматически после установки'
							description={checked =>
								checked
									? 'Отсчёт начнётся от даты установки: ввод в эксплуатацию на месте, установка комплектующего в устройство или добавление оборудования в комплект. Первый запуск = установка + период; для уже установленных единиц этого типа первые запуски запланируются от их дат установки при сохранении шаблона. Если дата установки + период уже в прошлом, заявка создастся на ближайшем запуске планировщика.'
									: 'Первую заявку нужно будет запустить вручную или от даты выдачи, если включён автостарт после выдачи.'
							}
						/>
						<PeriodSummary />

						<SectionDivider />

						{/* Параметры создаваемой заявки */}
						<SectionLabel>Параметры создаваемой заявки</SectionLabel>
						<Box
							sx={{
								display: 'flex',
								flexDirection: { xs: 'column', sm: 'row' },
								gap: 1.5,
							}}
						>
							<Field label='Категория' required sx={{ flex: 1 }}>
								<CategoryField name='categoryId' rules={{ required: 'Обязательное поле' }} />
							</Field>

							<Field label='Приоритет' sx={{ flex: 1 }}>
								<Controller
									name='priority'
									control={control}
									render={({ field }) => (
										<Autocomplete
											{...field}
											fullWidth
											options={Object.keys(PRIORITY_MAP) as Priority[]}
											getOptionLabel={(value: Priority) => PRIORITY_MAP[value].label}
											getOptionKey={(value: Priority) => value}
											value={field.value || null}
											onChange={(_e, val) => field.onChange(val || 'medium')}
											renderInput={params => <TextField {...params} size='small' fullWidth />}
										/>
									)}
								/>
							</Field>
						</Box>

						<SectionDivider />
						<ToggleField<IEquipmentTypePeriodicTaskDTO>
							name='enabled'
							title='Шаблон активен'
							dimWhenOff
							description={checked =>
								checked
									? 'Задачи создаются автоматически по заданному расписанию'
									: 'Выключенный шаблон не создаёт новые задачи'
							}
						/>
					</DialogContent>

					<DialogActions
						sx={{
							px: { xs: 1.5, sm: 3 },
							py: 2,
							gap: 1,
							justifyContent: 'space-between',
						}}
					>
						<Box sx={{ display: 'flex', alignItems: 'center', gap: 1.5 }}>
							<InfoIcon sx={{ fontSize: 14, color: '#9ca3af' }} />
							<Typography variant='caption' sx={{ color: '#6b7280', fontSize: '12px' }}>
								{isValid ? 'Все обязательные поля заполнены' : 'Заполните обязательные поля'}
							</Typography>
						</Box>
						<Box sx={{ display: 'flex', gap: 1 }}>
							<Button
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
								disabled={!isValid}
								sx={{
									textTransform: 'none',
									px: 3,
									borderRadius: '8px',
									bgcolor: '#0432a5',
									'&:hover': { bgcolor: '#002d91' },
								}}
							>
								{isEditing ? 'Сохранить' : 'Создать'}
							</Button>
						</Box>
					</DialogActions>
				</Box>
			</FormProvider>
		</Dialog>
	)
}
