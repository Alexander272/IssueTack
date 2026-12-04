import { useEffect, useMemo, useRef, type FC } from 'react'
import {
	Autocomplete,
	Box,
	Button,
	Dialog,
	DialogActions,
	DialogContent,
	DialogTitle,
	IconButton,
	InputAdornment,
	TextField,
	Typography,
} from '@mui/material'
import { Controller, FormProvider, useForm, useWatch } from 'react-hook-form'
import { InfoIcon, XIcon } from 'lucide-mui'
import { toast } from 'react-toastify'

import type { IEquipmentOperationTaskDTO } from '../../../types/equipment'
import type { Priority } from '@/features/tasks/types/task'
import type { OperationOption, OperationTaskDialogProps } from './types'
import { PRIORITY_MAP } from '@/features/tasks/constants/taskMaps'
import { CategoryField } from '@/components/FormFields'
import { useAppSelector } from '@/hooks/redux'
import { getRealm } from '@/features/realms/realmSlice'
import {
	useGetOperationTaskQuery,
	useCreateOperationTaskMutation,
	useUpdateOperationTaskMutation,
} from '../../../equipmentApiSlice'
import { Field, SectionDivider, SectionLabel } from '../PeriodicTaskDialog/Field'
import { ToggleField } from '../PeriodicTaskDialog/ToggleField'
import { EMPTY_FORM, OPERATION_OPTIONS, isTimeBasedOperation } from './types'
import { OperationSummary } from './Summary'
import { buildPayload, validatePayload } from './submit'

// Диалог правила автоматической задачи. Условия срабатывания и параметры заявки
// задаются здесь; площадка заявки не показывается — сервер берёт её у единицы.
// Успех и ошибки запросов показывает apiSlice, поэтому локальные тосты здесь
// только про проверку формы.
export const OperationTaskDialog: FC<OperationTaskDialogProps> = ({ open, onClose, taskId }) => {
	const realm = useAppSelector(getRealm)
	const isEditing = taskId !== null && taskId !== ''

	const { data: existing } = useGetOperationTaskQuery(taskId ?? '', { skip: !taskId })

	const [createTask] = useCreateOperationTaskMutation()
	const [updateTask] = useUpdateOperationTaskMutation()

	const defaultValues = useMemo<IEquipmentOperationTaskDTO>(() => {
		if (isEditing && existing?.data) {
			const task = existing.data
			return {
				id: task.id,
				realmId: task.realmId,
				name: task.name,
				operation: task.operation,
				action: task.action,
				title: task.title,
				description: task.description,
				categoryId: task.categoryId,
				priority: task.priority,
				daysBefore: task.daysBefore ?? 30,
				enabled: task.enabled,
			}
		}
		return { ...EMPTY_FORM, realmId: realm?.id ?? '' }
	}, [isEditing, existing?.data, realm?.id])

	const methods = useForm<IEquipmentOperationTaskDTO>({
		mode: 'onChange',
		defaultValues: EMPTY_FORM,
		values: defaultValues,
	})
	const { handleSubmit, control, formState, reset, setValue, getValues } = methods
	const { isValid } = formState

	// useWatch подписывается на поле и остаётся мемоизируемым (в отличие от watch),
	// поэтому React Compiler не пропускает мемоизацию компонента целиком.
	const operation = useWatch({ control, name: 'operation' })
	const timeBased = isTimeBasedOperation(operation)

	// Повторное открытие после успешного создания не должно показывать прежние
	// значения: values-проп при совпадении содержимого форму не сбрасывает,
	// поэтому сбрасываем её на переходе «закрыто → открыто».
	const wasOpen = useRef(false)
	useEffect(() => {
		if (open && !wasOpen.current) reset(defaultValues)
		wasOpen.current = open
	}, [open, reset, defaultValues])

	const onSubmit = async (data: IEquipmentOperationTaskDTO) => {
		const payload = buildPayload(data)
		const validationError = validatePayload(payload)
		if (validationError) {
			toast.error(validationError)
			return
		}

		try {
			if (isEditing && data.id) {
				await updateTask(payload).unwrap()
			} else {
				await createTask(payload).unwrap()
			}
			onClose()
		} catch {
			// Ошибку показывает apiSlice; диалог остаётся открытым.
		}
	}

	// Смена операции на срочную при пустом daysBefore подставляет осмысленное
	// значение: у событийного правила поле обнулено и в форме выглядело бы как 0.
	const handleOperationChange = (option: OperationOption | null) => {
		const next = option?.value ?? 'assign'
		setValue('operation', next, { shouldDirty: true, shouldValidate: true })
		if (isTimeBasedOperation(next) && !getValues('daysBefore')) {
			setValue('daysBefore', 30, { shouldDirty: true, shouldValidate: true })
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
						{isEditing ? 'Редактирование правила' : 'Новое правило автоматической задачи'}
					</Typography>
					<Typography variant='caption' sx={{ color: '#6b7280', display: 'block', fontSize: '12px' }}>
						{isEditing
							? 'Измените условие срабатывания и параметры заявки'
							: 'Создаёт заявку после события или при приближении срока'}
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
						{/* Условие срабатывания */}
						<SectionLabel>Условие срабатывания</SectionLabel>
						<Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5 }}>
							<Field label='Название правила' required>
								<Controller
									name='name'
									control={control}
									rules={{ required: 'Название обязательно' }}
									render={({ field, fieldState }) => (
										<TextField
											{...field}
											fullWidth
											size='small'
											error={!!fieldState.error}
											helperText={fieldState.error?.message}
											placeholder='Например: Передача в 1C:ERP'
										/>
									)}
								/>
							</Field>

							<Field
								label='Когда создавать заявку'
								required
								hint='Для событийных правил заявка появляется сразу после операции, для срочных — за указанное число дней до даты'
							>
								<Controller
									name='operation'
									control={control}
									rules={{ required: 'Выберите операцию' }}
									render={({ field, fieldState }) => (
										<Autocomplete
											{...field}
											fullWidth
											size='small'
											options={OPERATION_OPTIONS}
											getOptionLabel={(option: OperationOption) => option.label}
											getOptionKey={(option: OperationOption) => option.value}
											value={OPERATION_OPTIONS.find(item => item.value === field.value) ?? null}
											onChange={(_e, val) => handleOperationChange(val)}
											renderOption={(props, option: OperationOption) => {
												const { key, ...rest } = props
												const Icon = option.Icon
												return (
													<Box
														component='li'
														key={key}
														{...rest}
														sx={{ display: 'flex', alignItems: 'flex-start', gap: 1, py: 1 }}
													>
														<Icon sx={{ fontSize: 18, color: '#6b7280', mt: '2px', flexShrink: 0 }} />
														<Box sx={{ minWidth: 0 }}>
															<Typography sx={{ fontWeight: 500, fontSize: '13px', color: '#111827' }}>
																{option.label}
															</Typography>
															<Typography sx={{ fontSize: '12px', color: '#6b7280', lineHeight: 1.4 }}>
																{option.description}
															</Typography>
														</Box>
													</Box>
												)
											}}
											renderInput={params => (
												<TextField
													{...params}
													error={Boolean(fieldState.error)}
													helperText={fieldState.error?.message}
												/>
											)}
										/>
									)}
								/>
							</Field>

							{timeBased && (
								<Field
									label='За сколько дней'
									hint={
										operation === 'return_due_expiring'
											? 'Заявка создаётся, когда до срока возврата в открытой выдаче остаётся не больше этого числа дней'
											: 'Заявка создаётся, когда до «Срока эксплуатации до» остаётся не больше этого числа дней'
									}
								>
									<Controller
										name='daysBefore'
										control={control}
										render={({ field }) => (
											<TextField
												{...field}
												fullWidth
												size='small'
												type='number'
												value={field.value ?? 0}
												onChange={event =>
													field.onChange(Math.max(0, Math.trunc(Number(event.target.value || 0))))
												}
												slotProps={{
													htmlInput: { min: 0 },
													input: {
														endAdornment: (
															<InputAdornment position='end'>
																<Typography sx={{ fontSize: '12px', color: '#6b7280' }}>
																	дн.
																</Typography>
															</InputAdornment>
														),
													},
												}}
											/>
										)}
									/>
								</Field>
							)}
						</Box>

						<SectionDivider />

						{/* Параметры создаваемой заявки */}
						<SectionLabel>Параметры создаваемой заявки</SectionLabel>
						<Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5 }}>
							<Field label='Заголовок' hint='Пустое поле — стандартный заголовок операции'>
								<Controller
									name='title'
									control={control}
									render={({ field }) => (
										<TextField
											{...field}
											fullWidth
											size='small'
											placeholder='Провести передачу техники в 1C:ERP'
										/>
									)}
								/>
							</Field>

							<Field label='Описание' hint='Пустое поле — стандартное описание с данными оборудования'>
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
											placeholder='Что нужно сделать: проверить, вернуть, оформить...'
										/>
									)}
								/>
							</Field>

							<Box
								sx={{
									display: 'flex',
									flexDirection: { xs: 'column', sm: 'row' },
									gap: 1.5,
								}}
							>
								<Field
									label='Категория'
									required
									hint='Группа заявки и приоритет по умолчанию берутся из категории'
									sx={{ flex: 1 }}
								>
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
												size='small'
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
						</Box>

						<SectionDivider />

						<ToggleField<IEquipmentOperationTaskDTO>
							name='enabled'
							title='Правило активно'
							dimWhenOff
							description={checked =>
								checked
									? 'Заявки создаются автоматически по условию правила'
									: 'Отключённое правило заявки не создаёт'
							}
						/>
						<OperationSummary />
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
