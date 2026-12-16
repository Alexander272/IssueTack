import { useEffect, useMemo, useRef, type FC } from 'react'
import {
	Box,
	Button,
	Dialog,
	DialogActions,
	DialogContent,
	DialogTitle,
	IconButton,
	TextField,
	Typography,
} from '@mui/material'
import { Controller, FormProvider, useForm, useWatch } from 'react-hook-form'
import { InfoIcon, XIcon } from 'lucide-mui'
import { toast } from 'react-toastify'

import type { IEquipmentOperationTaskDTO } from '../../../types/equipment'
import type { OperationOption, OperationTaskDialogProps } from './types'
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
import { EMPTY_FORM, isTimeBasedOperation } from './types'
import { OperationCards } from './OperationCards'
import { OperationSummary } from './Summary'
import { ExtraSection } from './ExtraSection'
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
				dueDays: task.dueDays ?? 0,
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
	const [nameValue, categoryValue] = useWatch({ control, name: ['name', 'categoryId'] })
	const missingFields: string[] = []
	if (!nameValue?.trim()) missingFields.push('название')
	if (!operation) missingFields.push('когда создавать')
	if (!categoryValue) missingFields.push('категория')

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
					<Typography variant='caption' component='p' sx={{ color: '#6b7280', display: 'block', fontSize: '12px' }}>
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
								hint='Событийные правила создают заявку сразу после операции, срочные — за указанное в карточке число дней до даты'
							>
								<Controller
									name='operation'
									control={control}
									rules={{ required: 'Выберите операцию' }}
									render={({ field }) => (
										<OperationCards
											value={field.value}
											onChange={handleOperationChange}
											control={control}
										/>
									)}
								/>
							</Field>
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

							<Field
								label='Категория'
								required
								hint='Группа заявки берётся из категории; приоритет по умолчанию — из неё же, если не задан ниже'
							>
								<CategoryField name='categoryId' rules={{ required: 'Обязательное поле' }} />
							</Field>
						</Box>

						<Box sx={{ mt: 1.5 }}>
							<ExtraSection />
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
					</DialogContent>

					<DialogActions
						sx={{
							px: { xs: 1.5, sm: 3 },
							py: 2,
							gap: 1.5,
							flexDirection: 'column',
							alignItems: 'stretch',
						}}
					>
						<OperationSummary />
						<Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 1 }}>
							<Box sx={{ display: 'flex', alignItems: 'center', gap: 1.5 }}>
								<InfoIcon sx={{ fontSize: 14, color: '#9ca3af' }} />
								<Typography
									variant='caption'
									sx={{ color: missingFields.length ? '#b45309' : '#1b7a4b', fontSize: '12px' }}
								>
									{missingFields.length
										? `Не заполнено: ${missingFields.join(', ')}`
										: 'Все обязательные поля заполнены'}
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
						</Box>
					</DialogActions>
				</Box>
			</FormProvider>
		</Dialog>
	)
}
