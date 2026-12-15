import { type FC, useEffect, useRef } from 'react'
import { Box, Button, Checkbox, FormControlLabel, MenuItem, TextField, Typography } from '@mui/material'
import { PauseIcon, PlayIcon, SaveIcon } from 'lucide-mui'
import { Controller, FormProvider, useForm, useWatch } from 'react-hook-form'
import { toast } from 'react-toastify'

import { Loader } from '@/components/Fallback/Loader'
import { CategoryField } from '@/components/FormFields'
import { Switch } from '@/components/Switch/Switch'
import { useAppSelector } from '@/hooks/redux'
import { getRealm } from '@/features/realms/realmSlice'
import { useGetAllCategoriesQuery } from '@/features/categories/categoriesApiSlice'
import { useGetLicenseTaskSettingsQuery, useSaveLicenseTaskSettingsMutation } from '@/features/realms/realmsApiSlice'
import type { ILicenseTaskSettings, ILicenseTaskSettingsDTO } from '@/features/licenses/types/license'
import { RenewalPreviewCard } from './RenewalPreviewCard'

type FormValues = {
	enabled: boolean
	daysBefore: number
	categoryId: string
	priority: string
	title: string
	description: string
	skipAutoRenew: boolean
}

const toFormValues = (settings: ILicenseTaskSettings | undefined): FormValues => ({
	enabled: settings?.enabled ?? false,
	daysBefore: settings?.daysBefore ?? 30,
	categoryId: settings?.categoryId ?? '',
	priority: settings?.priority ?? '',
	title: settings?.title ?? '',
	description: settings?.description ?? '',
	skipAutoRenew: settings?.skipAutoRenew ?? false,
})

// Переменные шаблонов задачи — те же токены, что подставляет бэкенд.
const TEMPLATE_VARIABLES = ['{license}', '{vendor}', '{expiresAt}', '{daysLeft}', '{seats}', '{site}', '{holders}'] as const
const DAY_PRESETS = [7, 14, 30, 60] as const

const TASK_TITLE_ID = 'license-task-title'
const TASK_DESCRIPTION_ID = 'license-task-description'

/**
 * Секция «Задача на продление» страницы настроек лицензий: слева форма
 * (мастер-тумблер, пресеты дней, вставка переменных кликом), справа живой
 * предпросмотр заявки на образцовой лицензии. Отдельная форма со своим
 * сохранением; право (начальник области) проверяет бэкенд повторно.
 */
export const LicenseExpirySettingsSection: FC = () => {
	const realm = useAppSelector(getRealm)
	const { data, isLoading } = useGetLicenseTaskSettingsQuery(realm?.id ?? '', { skip: !realm?.id })
	const [save, { isLoading: saving }] = useSaveLicenseTaskSettingsMutation()
	const { data: categoriesData } = useGetAllCategoriesQuery()

	const methods = useForm<FormValues>({ defaultValues: toFormValues(undefined) })
	const { control, register, handleSubmit, reset, setValue, getValues, formState } = methods
	const [
		enabledValue,
		daysBeforeValue,
		priorityValue,
		categoryIdValue,
		titleValue,
		descriptionValue,
		skipAutoRenewValue,
	] = useWatch({
		control,
		name: ['enabled', 'daysBefore', 'priority', 'categoryId', 'title', 'description', 'skipAutoRenew'],
	})
	const lastFocusedFieldRef = useRef<'title' | 'description'>('description')

	const categoryName = (categoriesData?.data ?? []).find(c => c.id === categoryIdValue)?.name ?? ''

	useEffect(() => {
		if (data?.data) reset(toFormValues(data.data))
	}, [data, reset])

	const onSave = handleSubmit(async form => {
		if (!realm?.id) return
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
			skipAutoRenew: form.skipAutoRenew,
		}
		try {
			const saved = await save({ realmId: realm.id, dto }).unwrap()
			reset(toFormValues(saved.data))
			toast.success('Настройки задачи на продление сохранены')
		} catch {
			// Ошибку уже показал apiSlice.
		}
	})

	// Вставка токена в поле, которое было последним в фокусе (курсор — на месте вставки).
	const insertVariable = (token: string) => {
		const fieldName = lastFocusedFieldRef.current
		const element = document.getElementById(fieldName === 'title' ? TASK_TITLE_ID : TASK_DESCRIPTION_ID) as
			| HTMLInputElement
			| HTMLTextAreaElement
			| null
		const current = getValues(fieldName) ?? ''
		const start = element?.selectionStart ?? current.length
		const end = element?.selectionEnd ?? current.length
		setValue(fieldName, current.slice(0, start) + token + current.slice(end), { shouldDirty: true })
		requestAnimationFrame(() => {
			element?.focus()
			element?.setSelectionRange(start + token.length, start + token.length)
		})
	}

	if (isLoading) {
		return (
			<Box sx={{ py: 6, display: 'flex', justifyContent: 'center' }}>
				<Loader />
			</Box>
		)
	}

	const dayPresetSx = (active: boolean) =>
		({
			textTransform: 'none',
			fontSize: 11,
			fontWeight: 500,
			height: 24,
			px: 1,
			minWidth: 0,
			borderRadius: '6px',
			border: '1px solid',
			borderColor: active ? '#93c5fd' : '#e2e8f0',
			bgcolor: active ? '#eff6ff' : '#fff',
			color: active ? '#2563eb' : '#475569',
			'&:hover': { bgcolor: active ? '#eff6ff' : '#f8fafc' },
		}) as const

	return (
		<FormProvider {...methods}>
			<Box
				sx={{
					display: 'grid',
					gridTemplateColumns: { xs: '1fr', lg: '1.45fr 1fr' },
					gap: 2,
					alignItems: 'start',
				}}
			>
				<Box
					sx={{
						bgcolor: '#fff',
						border: '1px solid #e5e7eb',
						borderRadius: '12px',
						boxShadow: '0 1px 2px 0 rgba(0,0,0,0.05)',
						overflow: 'hidden',
					}}
				>
					<Box
						sx={{
							px: 2,
							py: 1.5,
							bgcolor: '#f9fafb',
							borderBottom: '1px solid #e5e7eb',
							display: 'flex',
							alignItems: 'center',
							gap: 2,
						}}
					>
						<Box
							sx={{
								width: 40,
								height: 40,
								borderRadius: '8px',
								bgcolor: enabledValue ? '#dbeafe' : '#f3f4f6',
								display: 'flex',
								alignItems: 'center',
								justifyContent: 'center',
								flexShrink: 0,
							}}
						>
							{enabledValue ? (
								<PlayIcon sx={{ fontSize: 18, color: '#2563eb' }} />
							) : (
								<PauseIcon sx={{ fontSize: 18, color: '#6b7280' }} />
							)}
						</Box>
						<Box sx={{ flexGrow: 1, minWidth: 0 }}>
							<Typography variant='subtitle2' sx={{ fontWeight: 600, color: '#374151' }}>
								Задача на продление
							</Typography>
							<Typography variant='caption' sx={{ color: '#6b7280' }}>
								Автоматическое создание заявки до истечения срока лицензии
							</Typography>
						</Box>
						<Box
							component='span'
							sx={{
								display: 'inline-flex',
								alignItems: 'center',
								px: 1.25,
								py: 0.375,
								borderRadius: '999px',
								bgcolor: enabledValue ? '#dcfce7' : '#e2e8f0',
								color: enabledValue ? '#15803d' : '#475569',
								fontSize: 12,
								fontWeight: 600,
								whiteSpace: 'nowrap',
								flexShrink: 0,
							}}
						>
							{enabledValue ? 'Включено' : 'Выключено'}
						</Box>
					</Box>

					<Box
						component='form'
						onSubmit={onSave}
						noValidate
						sx={{ display: 'flex', flexDirection: 'column' }}
					>
						<Box sx={{ p: 2.5, display: 'flex', flexDirection: 'column', gap: 2.25 }}>
							{/* Мастер-тумблер в затенённом блоке — как в мокапе. */}
							<Box
								sx={{
									display: 'flex',
									alignItems: 'center',
									gap: 1.5,
									p: 1.5,
									borderRadius: '10px',
									bgcolor: '#f8fafc',
									border: '1px solid #e2e8f0',
								}}
							>
								<Controller
									name='enabled'
									control={control}
									render={({ field }) => (
										<Switch
											checked={field.value}
											onChange={e => field.onChange(e.target.checked)}
										/>
									)}
								/>
								<Box>
									<Typography sx={{ fontSize: 13, fontWeight: 600, color: '#111827' }}>
										Создавать задачи на продление автоматически
									</Typography>
									<Typography sx={{ fontSize: 12, color: '#64748b' }}>
										Срабатывает ежедневно по расписанию для лицензий с включённой задачей в карточке
									</Typography>
								</Box>
							</Box>

							{/* Поля недоступны при выключенном правиле (полупрозрачно, как в мокапе). */}
							<Box
								sx={{
									display: 'flex',
									flexDirection: 'column',
									gap: 2,
									opacity: enabledValue ? 1 : 0.48,
									pointerEvents: enabledValue ? 'auto' : 'none',
									transition: 'opacity 0.2s ease',
								}}
							>
								<Box
									sx={{
										display: 'grid',
										gridTemplateColumns: { xs: '1fr', sm: '1fr 1fr 1fr' },
										gap: 1.5,
									}}
								>
									<Box>
										<TextField
											type='number'
											fullWidth
											label='За сколько дней'
											{...register('daysBefore', { valueAsNumber: true })}
										/>
										<Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 0.75, mt: 1 }}>
											{DAY_PRESETS.map(days => (
												<Button
													key={days}
													type='button'
													size='small'
													onClick={() => setValue('daysBefore', days, { shouldDirty: true })}
													sx={dayPresetSx(daysBeforeValue === days)}
												>
													{days} дн.
												</Button>
											))}
										</Box>
									</Box>
									<Controller
										name='priority'
										control={control}
										render={({ field }) => (
											<TextField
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
									id={TASK_TITLE_ID}
									label='Заголовок задачи'
									placeholder='Пусто — «Обновить лицензию: <название>»'
									onFocus={() => {
										lastFocusedFieldRef.current = 'title'
									}}
									{...register('title')}
								/>

								<Box>
									<TextField
										id={TASK_DESCRIPTION_ID}
										label='Описание задачи'
										placeholder='Пусто — составной текст со сроком, площадкой, местами и держателями'
										multiline
										fullWidth
										minRows={4}
										onFocus={() => {
											lastFocusedFieldRef.current = 'description'
										}}
										{...register('description')}
									/>
									<Box
										sx={{
											display: 'flex',
											alignItems: 'center',
											flexWrap: 'wrap',
											gap: 0.75,
											mt: 1,
											p: '8px 10px',
											bgcolor: '#f8fafc',
											border: '1px dashed #cbd5e1',
											borderRadius: '8px',
										}}
									>
										<Typography sx={{ fontSize: 11, color: '#475569', mr: 0.25 }}>
											Вставить переменную:
										</Typography>
										{TEMPLATE_VARIABLES.map(token => (
											<Button
												key={token}
												type='button'
												size='small'
												onClick={() => insertVariable(token)}
												sx={{
													textTransform: 'none',
													fontFamily: 'monospace',
													fontSize: 11,
													height: 24,
													px: 0.875,
													minWidth: 0,
													borderRadius: '5px',
													border: '1px solid #cbd5e1',
													bgcolor: '#fff',
													color: '#2563eb',
													'&:hover': { bgcolor: '#eff6ff', borderColor: '#93c5fd' },
												}}
											>
												{token}
											</Button>
										))}
									</Box>
								</Box>

								<Controller
									name='skipAutoRenew'
									control={control}
									render={({ field }) => (
										<FormControlLabel
											sx={{ m: 0 }}
											control={
												<Checkbox
													size='small'
													color='primary'
													checked={field.value}
													onChange={e => field.onChange(e.target.checked)}
												/>
											}
											label={
												<Typography sx={{ fontSize: 13, color: '#475569' }}>
													Не создавать задачу, если у лицензии включено автопродление вендором
												</Typography>
											}
										/>
									)}
								/>
							</Box>
						</Box>

						<Box
							sx={{
								px: 2.5,
								py: 1.75,
								borderTop: '1px solid #e5e7eb',
								bgcolor: '#f8fafc',
								display: 'flex',
								alignItems: 'center',
								justifyContent: 'space-between',
								gap: 1.5,
								flexWrap: 'wrap',
							}}
						>
							<Typography
								sx={{
									fontSize: 12,
									color: formState.isDirty ? '#b45309' : '#64748b',
								}}
							>
								{formState.isDirty ? 'Есть несохранённые изменения' : 'Все изменения сохранены'}
							</Typography>
							<Box sx={{ display: 'flex', gap: 1 }}>
								<Button
									type='button'
									variant='outlined'
									color='inherit'
									disabled={!formState.isDirty}
									onClick={() => reset(toFormValues(data?.data))}
									sx={{ textTransform: 'none' }}
								>
									Отменить
								</Button>
								<Button
									type='submit'
									variant='contained'
									disabled={!formState.isDirty || saving}
									startIcon={<SaveIcon sx={{ fontSize: 18 }} />}
									sx={{ textTransform: 'none', px: 2.5 }}
								>
									Сохранить изменения
								</Button>
							</Box>
						</Box>
					</Box>
				</Box>

				<RenewalPreviewCard
					enabled={enabledValue}
					daysBefore={daysBeforeValue}
					priority={priorityValue}
					categoryName={categoryName}
					title={titleValue}
					description={descriptionValue}
					skipAutoRenew={skipAutoRenewValue}
				/>
			</Box>
		</FormProvider>
	)
}
