import { type FC, useEffect } from 'react'
import { Box, Button, MenuItem, Switch, TextField, Typography } from '@mui/material'
import { Controller, FormProvider, useForm } from 'react-hook-form'
import { toast } from 'react-toastify'

import {
	useGetLicenseTaskSettingsQuery,
	useSaveLicenseTaskSettingsMutation,
} from '@/features/realms/realmsApiSlice'
import type {
	ILicenseTaskSettings,
	ILicenseTaskSettingsDTO,
} from '@/features/licenses/types/license'
import { CategoryField } from '@/components/FormFields'
import { Fallback } from '@/components/Fallback/Fallback'
import { NotificationSectionCard } from '../shared/NotificationSectionCard'
import { FileKeyIcon, SaveIcon } from 'lucide-mui'

type FormValues = {
	enabled: boolean
	daysBefore: number
	categoryId: string
	priority: string
	title: string
	description: string
}

const toFormValues = (settings: ILicenseTaskSettings | undefined): FormValues => ({
	enabled: settings?.enabled ?? false,
	daysBefore: settings?.daysBefore ?? 30,
	categoryId: settings?.categoryId ?? '',
	priority: settings?.priority ?? '',
	title: settings?.title ?? '',
	description: settings?.description ?? '',
})

interface Props {
	realmId: string
	onDirtyChange?: (dirty: boolean) => void
}

/**
 * Секция «Лицензии» вкладки «Напоминания»: авто-задача на продление.
 * Отдельная форма со своим сохранением (не часть комбинированного PUT
 * напоминаний): грязное состояние прокидывается наверх, чтобы общая
 * защита от потери несохранённых изменений работала и для этой секции.
 */
export const LicenseExpirySettings: FC<Props> = ({ realmId, onDirtyChange }) => {
	const { data, isLoading } = useGetLicenseTaskSettingsQuery(realmId)
	const [save, { isLoading: saving }] = useSaveLicenseTaskSettingsMutation()

	const methods = useForm<FormValues>({ defaultValues: toFormValues(undefined) })
	const { control, register, handleSubmit, reset, formState } = methods

	useEffect(() => {
		if (data?.data) reset(toFormValues(data.data))
	}, [data, reset])

	useEffect(() => {
		onDirtyChange?.(formState.isDirty)
	}, [formState.isDirty, onDirtyChange])

	const onSave = handleSubmit(async form => {
		if (form.enabled && !form.categoryId) {
			toast.error('Выберите категорию для задачи на продление')
			return
		}
		if (!Number.isFinite(form.daysBefore) || form.daysBefore < 0 || form.daysBefore > 3650) {
			toast.error('За сколько дней создавать задачу: от 0 до 3650')
			return
		}
		const dto: ILicenseTaskSettingsDTO = {
			enabled: form.enabled,
			daysBefore: Math.round(form.daysBefore),
			categoryId: form.categoryId || null,
			priority: form.priority,
			title: form.title.trim(),
			description: form.description.trim(),
		}
		try {
			const saved = await save({ realmId, dto }).unwrap()
			reset(toFormValues(saved.data))
			toast.success('Настройки задачи на продление сохранены')
		} catch {
			// Ошибку уже показал apiSlice.
		}
	})

	if (isLoading) return <Fallback py={4} />

	return (
		<FormProvider {...methods}>
			{/* Секция живёт внутри формы вкладки «Напоминания»: Enter в полях не
			    должен отправлять родительскую форму (её сохранение — отдельная
			    кнопка сверху), поэтому глушим Enter на уровне секции. */}
			<Box onKeyDown={e => { if (e.key === 'Enter') e.preventDefault() }}>
			<NotificationSectionCard
				title='Лицензии: задача на продление'
				subtitle='За N дней до истечения лицензии создаётся заявка «Обновить лицензию» в выбранной категории.'
				icon={FileKeyIcon}
			>
				<Box sx={{ p: 3, display: 'flex', flexDirection: 'column', gap: 2 }}>
					<Controller
						name='enabled'
						control={control}
						render={({ field }) => (
							<Box sx={{ display: 'flex', alignItems: 'center', gap: 1.5 }}>
								<Switch size='small' checked={field.value} onChange={e => field.onChange(e.target.checked)} />
								<Typography variant='body2'>Создавать задачи на продление автоматически</Typography>
							</Box>
						)}
					/>

					<Box sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr', sm: '1fr 1fr 1fr' }, gap: 2 }}>
						<TextField
							size='small'
							type='number'
							label='За сколько дней до истечения'
							{...register('daysBefore', { valueAsNumber: true })}
						/>
						<Controller
							name='priority'
							control={control}
							render={({ field }) => (
								<TextField
									size='small'
									select
									label='Приоритет задачи'
									value={field.value}
									onChange={e => field.onChange(e.target.value)}
								>
									<MenuItem value=''>По умолчанию категории</MenuItem>
									<MenuItem value='low'>Низкий</MenuItem>
									<MenuItem value='medium'>Средний</MenuItem>
									<MenuItem value='high'>Высокий</MenuItem>
									<MenuItem value='urgent'>Критичный</MenuItem>
								</TextField>
							)}
						/>
						<Box>
							<CategoryField name='categoryId' />
						</Box>
					</Box>

					<TextField
						size='small'
						label='Заголовок задачи'
						placeholder='Пусто — «Обновить лицензию: <название>». Плейсхолдеры: {license}, {vendor}, {expiresAt}, {site}'
						{...register('title')}
					/>
					<TextField
						size='small'
						label='Описание задачи'
						placeholder='Пусто — составной текст со сроком, площадкой, местами и держателями'
						multiline
						minRows={2}
						{...register('description')}
					/>

					<Box sx={{ display: 'flex', justifyContent: 'flex-end', gap: 1 }}>
						<Button
							variant='outlined'
							color='inherit'
							disabled={!formState.isDirty}
							onClick={() => reset(toFormValues(data?.data))}
							sx={{ textTransform: 'none' }}
						>
							Отменить
						</Button>
						<Button
							variant='outlined'
							disabled={!formState.isDirty || saving}
							startIcon={<SaveIcon sx={{ fontSize: 18 }} />}
							onClick={onSave}
							sx={{ textTransform: 'none', fontWeight: 500, background: '#fff' }}
						>
							Сохранить изменения
						</Button>
					</Box>
				</Box>
			</NotificationSectionCard>
			</Box>
		</FormProvider>
	)
}
