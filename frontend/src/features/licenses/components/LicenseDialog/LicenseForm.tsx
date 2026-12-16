import { useRef, useState, type FC, type ReactNode } from 'react'
import {
	Autocomplete,
	Box,
	Button,
	Checkbox,
	Divider,
	FormControlLabel,
	Stack,
	TextField,
	ToggleButton,
	ToggleButtonGroup,
	Typography,
} from '@mui/material'
import { DatePicker } from '@mui/x-date-pickers/DatePicker'
import { BellIcon, CheckIcon, ChevronDownIcon, LockIcon } from 'lucide-mui'
import { Controller, useFormContext, useWatch } from 'react-hook-form'
import dayjs from 'dayjs'

import { Switch } from '@/components/Switch/Switch'
import { DateTextField } from '@/components/DatePicker/DatePicker'
import { SiteField } from '@/components/FormFields/SiteField'
import { useAppSelector } from '@/hooks/redux'
import { getRealm } from '@/features/realms/realmSlice'
import { useGetLicenseTaskSettingsQuery } from '@/features/realms/realmsApiSlice'
import type { ILicense } from '../../types/license'
import { useGetLicenseCategoriesQuery, useGetLicenseHintsQuery } from '../../licensesApiSlice'
import { useGetAllEquipmentShopsQuery } from '@/features/equipment/equipmentApiSlice'
import { CollapsibleSection } from '../CollapsibleSection'
import { SecretField } from '../SecretField'
import { Field, SectionLabel } from '../Field'
import type { LicenseFormValues } from './form'

const gridSx = { display: 'grid', gridTemplateColumns: { xs: '1fr', sm: '1fr 1fr' }, gap: 2 } as const
const span2Sx = { gridColumn: { xs: 'auto', sm: 'span 2' } } as const

const dateValue = (value: string | null) => (value ? dayjs(value) : null)
const dateString = (value: dayjs.Dayjs | null): string | null =>
	value && value.isValid() ? value.format('YYYY-MM-DD') : null

// Карточка-переключатель из мокапа: рамка, свитч, заголовок и описание.
const SwitchCard: FC<{
	title: string
	description: string
	checked: boolean
	onChange: (checked: boolean) => void
}> = ({ title, description, checked, onChange }) => (
	<Box
		sx={{
			display: 'flex',
			alignItems: 'flex-start',
			gap: 1.5,
			p: 1.5,
			border: '1px solid #e5e7eb',
			borderRadius: '10px',
			cursor: 'pointer',
			'&:hover': { bgcolor: '#f9fafb' },
		}}
		onClick={() => onChange(!checked)}
	>
		<Switch checked={checked} onChange={e => onChange(e.target.checked)} sx={{ mt: 0.25, flexShrink: 0 }} />
		<Box>
			<Typography sx={{ fontSize: 13, fontWeight: 600, color: '#111827' }}>{title}</Typography>
			<Typography sx={{ fontSize: 11, color: '#6b7280', mt: 0.25, lineHeight: 1.45 }}>{description}</Typography>
		</Box>
	</Box>
)

// Секции формы лицензии (презентационная часть диалога — как EquipmentForm у
// оборудования): оболочка держит заголовок/футер и отправку, здесь только поля.
export const LicenseForm: FC<{ license: ILicense | null }> = ({ license }) => {
	const { control, register, setValue, getValues } = useFormContext<LicenseFormValues>()
	// Прежнее число мест до включения «Без лимита»: при снятии чекбокса поле
	// восстанавливается, а не остаётся с нулём из периода без лимита.
	const prevSeatsRef = useRef<number | null>(null)
	const { data: hintsData } = useGetLicenseHintsQuery()
	const hints = hintsData?.data
	const { data: categoriesData } = useGetLicenseCategoriesQuery()
	const categoryOptions = categoriesData?.data ?? []
	// Магазины — общий с оборудованием справочник плюс уже встречавшиеся в
	// лицензиях (бэкенд их объединяет в hints.shops; здесь только equipment-часть).
	const { data: equipmentShopsData } = useGetAllEquipmentShopsQuery()
	const shopOptions = Array.from(
		new Set([...(equipmentShopsData?.data?.map(s => s.name) ?? []), ...(hints?.shops ?? [])]),
	)

	// Настройка задачи на продление реалма — для подсказки со сроком создания
	// задачи. Эндпоинт supervisor-only: без права молча нет подсказки.
	const realm = useAppSelector(getRealm)
	const { data: taskSettingsData } = useGetLicenseTaskSettingsQuery(realm?.id ?? '', { skip: !realm?.id })
	const taskSettings = taskSettingsData?.data

	const [
		unlimited,
		perpetual,
		expiresAtValue,
		renewalTaskEnabledValue,
		purchaseDateValue,
		activationDateValue,
		termMonthsValue,
	] = useWatch({
		control,
		name: ['unlimited', 'perpetual', 'expiresAt', 'renewalTaskEnabled', 'purchaseDate', 'activationDate', 'termMonths'],
	})

	// Причина смены ключа не спрашивается (бэкенд фиксирует «Продление») —
	// поле вернётся в форму вместе с потребностью в разных причинах.

	const dateField = (name: 'purchaseDate' | 'activationDate' | 'expiresAt', label: string, disabled = false) => (
		<Field label={label}>
			<Controller
				name={name}
				control={control}
				render={({ field }) => (
					<DatePicker
						disabled={disabled}
						value={dateValue(field.value)}
						onChange={value => field.onChange(dateString(value as dayjs.Dayjs | null))}
						slots={{ textField: DateTextField }}
						slotProps={{ textField: { fullWidth: true } }}
					/>
				)}
			/>
		</Field>
	)

	// freeSolo-подсказка (магазин у оборудования): выбрать из уже встречавшихся
	// или ввести новое значение с клавиатуры.
	const freeSoloField = (
		name: 'version' | 'shop',
		label: string,
		options: string[],
		placeholder: string,
	) => (
		<Field label={label}>
			<Controller
				name={name}
				control={control}
				render={({ field }) => (
					<Autocomplete
						freeSolo
						options={options}
						value={field.value || ''}
						onChange={(_e, value) => field.onChange(value ?? '')}
						onInputChange={(_e, value) => field.onChange(value)}
						popupIcon={<ChevronDownIcon sx={{ fontSize: 18, color: 'text.secondary' }} />}
						renderInput={params => <TextField {...params} fullWidth placeholder={placeholder} />}
					/>
				)}
			/>
		</Field>
	)

	// Подсказка со сроком создания задачи: дата = expiresAt - days_before из
	// настроек реалма (как renewLine в мокапе; без настроек точной даты нет).
	const renewLine: ReactNode = (() => {
		if (!renewalTaskEnabledValue || perpetual || !expiresAtValue || !taskSettings?.enabled) return null
		const taskDate = dayjs(expiresAtValue).subtract(taskSettings.daysBefore, 'day')
		const inPast = taskDate.isBefore(dayjs(), 'day')
		return (
			<Box
				sx={{
					display: 'flex',
					alignItems: 'center',
					gap: 1,
					px: 1.5,
					py: 1,
					borderRadius: '10px',
					border: '1px solid #bfdbfe',
					bgcolor: '#eff6ff',
					color: '#1e40af',
					fontSize: 11.5,
				}}
			>
				<BellIcon sx={{ fontSize: 12, flexShrink: 0 }} />
				<Box component='span'>
					{inPast ? (
						<>
							Задача на продление будет создана при следующем запуске после сохранения (срок{' '}
							<b>{dayjs(expiresAtValue).format('DD.MM.YYYY')}</b> уже в окне за {taskSettings.daysBefore}{' '}
							дн.)
						</>
					) : (
						<>
							Задача на продление будет создана <b>{taskDate.format('DD.MM.YYYY')}</b> — за{' '}
							{taskSettings.daysBefore} дн. до {dayjs(expiresAtValue).format('DD.MM.YYYY')}
						</>
					)}
				</Box>
			</Box>
		)
	})()

	// Пресеты срока действия из мокапа: от даты покупки или от сегодня.
	// Пресеты даты — от активации, если она задана (срок обычно идёт от неё),
	// иначе от покупки, иначе от сегодня.
	const presetBase = activationDateValue ? dayjs(activationDateValue) : purchaseDateValue ? dayjs(purchaseDateValue) : dayjs()
	const presetDate = (months: number) => presetBase.add(months, 'month').format('YYYY-MM-DD')
	const presetButtonSx = (active: boolean, perpetualButton = false) =>
		({
			textTransform: 'none',
			fontSize: 11,
			fontWeight: 500,
			height: 28,
			px: 1.25,
			borderRadius: '8px',
			border: '1px solid',
			borderColor: active ? (perpetualButton ? '#c7d2fe' : '#bfdbfe') : '#e5e7eb',
			bgcolor: active ? (perpetualButton ? '#e0e7ff' : '#eff6ff') : '#f9fafb',
			color: active ? (perpetualButton ? '#3730a3' : '#1e40af') : '#475467',
			'&:hover': {
				bgcolor: perpetualButton ? '#e0e7ff' : '#eff6ff',
				borderColor: perpetualButton ? '#c7d2fe' : '#bfdbfe',
				color: perpetualButton ? '#3730a3' : '#1e40af',
			},
		}) as const
	const applyPreset = (months: number) => {
		setValue('perpetual', false)
		setValue('termMonths', 0)
		setValue('expiresAt', presetDate(months))
	}

	// Пресет срока с активации: ставит termMonths; дату окончания сразу
	// показываем превью при известной активации (бэкенд пересчитает при
	// сохранении в любом случае), без активации дата пуста до её ввода.
	const applyTermPreset = (months: number) => {
		setValue('perpetual', false)
		setValue('termMonths', months)
		setValue(
			'expiresAt',
			activationDateValue ? dayjs(activationDateValue).add(months, 'month').format('YYYY-MM-DD') : null,
		)
	}
	// Режим секции «Сроки и продление» (мокап сегментом): активированная —
	// даты вручную, неактивированная — срок, который начнётся с активации.
	// Инициализируется из данных карточки; переключение явно чистит
	// противоположные поля (неактивированной дата активации не нужна).
	const [activationMode, setActivationMode] = useState<'activated' | 'unactivated'>(() =>
		license?.id && !license.activationDate && !license.expiresAt && license.termMonths ? 'unactivated' : 'activated',
	)
	const switchActivationMode = (mode: 'activated' | 'unactivated') => {
		setActivationMode(mode)
		if (mode === 'unactivated') {
			setValue('activationDate', null)
			setValue('expiresAt', null)
			setValue('perpetual', false)
		} else {
			setValue('termMonths', 0)
		}
	}

	const credentialsBadge = (
		<Box
			component='span'
			sx={{
				display: 'inline-flex',
				alignItems: 'center',
				gap: 0.5,
				px: 1,
				py: 0.25,
				borderRadius: '6px',
				bgcolor: '#fffbeb',
				border: '1px solid #fde68a',
				color: '#92400a',
				fontSize: 10,
				fontWeight: 600,
				whiteSpace: 'nowrap',
			}}
		>
			<LockIcon sx={{ fontSize: 10 }} />
			Защищено
		</Box>
	)

	return (
		<Box sx={{ display: 'flex', flexDirection: 'column', gap: 3 }}>
			{/* Что это — без подписи секции, как первая группа в форме оборудования. */}
			<Box sx={gridSx}>
				<Box sx={span2Sx}>
					<Field label='Название' required>
						<TextField
							fullWidth
							{...register('name', { required: true })}
							placeholder='Microsoft 365 Business'
						/>
					</Field>
				</Box>
				<Field label='Категория'>
					<Controller
						name='categoryId'
						control={control}
						render={({ field }) => (
							<Autocomplete
								options={categoryOptions}
								getOptionLabel={option => option.name}
								getOptionKey={option => option.id}
								isOptionEqualToValue={(option, value) => option.id === value.id}
								value={categoryOptions.find(option => option.id === field.value) ?? null}
								onChange={(_e, value) => field.onChange(value?.id ?? '')}
								noOptionsText='Категорий пока нет — добавьте в настройках лицензий'
								renderInput={params => <TextField {...params} placeholder='Необязательно' />}
							/>
						)}
					/>
				</Field>
				{freeSoloField('version', 'Версия продукта', hints?.versions ?? [], 'Office 2021, Windows 11…')}
				<Field label='Редакция / вид лицензии'>
					<TextField fullWidth {...register('edition')} placeholder='Home & Business, Professional, OEM…' />
				</Field>
				<Field label='Площадка'>
					<SiteField name='siteId' />
				</Field>
			</Box>

			<Divider />

			<Box>
				<SectionLabel>Места и ключ</SectionLabel>
				<Box sx={gridSx}>
					{/* «Без лимита» — инлайн в подписи поля мест (как в мокапе v3),
					    а не отдельной строкой над сеткой. */}
					<Box>
						<Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', mb: 0.5 }}>
							<Typography variant='caption' sx={{ fontWeight: 600 }}>
								Всего мест
							</Typography>
							<Controller
								name='unlimited'
								control={control}
								render={({ field }) => (
									<FormControlLabel
										sx={{ m: 0, my: -0.25, gap: 0.25 }}
										control={
											<Checkbox
												size='small'
												color='primary'
												sx={{ p: 0.25 }}
												checked={field.value}
												onChange={e => {
													field.onChange(e.target.checked)
													if (e.target.checked) {
														prevSeatsRef.current = Number(getValues('totalSeats')) || null
														setValue('totalSeats', 0)
													} else {
														const prev = prevSeatsRef.current
														setValue('totalSeats', prev && prev > 0 ? prev : 1)
													}
												}}
											/>
										}
										label={
											<Typography sx={{ fontSize: 12, fontWeight: 500, color: '#475569' }}>
												Без лимита
											</Typography>
										}
									/>
								)}
							/>
						</Box>
						<TextField
							fullWidth
							type='number'
							disabled={unlimited}
							{...register('totalSeats')}
							placeholder='25'
						/>
					</Box>
					<Box>
						<Field label='Ключ лицензии'>
							<Controller
								name='licenseKey'
								control={control}
								render={({ field }) => (
									<SecretField
										{...field}
										fullWidth
										placeholder={license?.keyMasked ? 'Ключ скрыт' : 'XXXXX-XXXXX-XXXXX'}
										helperText={
											license?.keyMasked ? 'Оставьте пустым, чтобы не менять.' : undefined
										}
									/>
								)}
							/>
						</Field>
					</Box>
				</Box>
			</Box>

			<Divider />

			<Box>
				<Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 2, flexWrap: 'wrap', mb: 1.5 }}>
					<Typography
						variant='caption'
						sx={{ color: 'text.secondary', fontWeight: 600, textTransform: 'uppercase', letterSpacing: '0.04em' }}
					>
						Сроки и продление
					</Typography>
					<ToggleButtonGroup
						exclusive
						size='small'
						value={activationMode}
						onChange={(_e, value: 'activated' | 'unactivated' | null) => value && switchActivationMode(value)}
						aria-label='Статус активации'
						sx={{
							// Сегмент по мокапу: мягкий контейнер, белая активная кнопка,
							// обычный регистр (MUI по умолчанию жмёт в UPPERCASE).
							bgcolor: '#f8fafc',
							border: '1px solid #e2e8f0',
							borderRadius: '8px',
							p: 0.25,
							gap: 0.25,
							'& .MuiToggleButton-root': {
								border: 'none',
								borderRadius: '6px',
								textTransform: 'none',
								px: 1.375,
								py: 0.5,
								color: 'text.secondary',
								'&:hover': { bgcolor: 'transparent' },
								'&.Mui-selected': {
									bgcolor: '#fff',
									color: 'text.primary',
									fontWeight: 600,
									boxShadow: '0 1px 2px rgba(15, 23, 42, 0.08)',
									'&:hover': { bgcolor: '#fff' },
								},
							},
						}}
					>
						<ToggleButton value='activated'>Активирована</ToggleButton>
						<ToggleButton value='unactivated'>Ещё не активирована</ToggleButton>
					</ToggleButtonGroup>
				</Box>
				{activationMode === 'activated' && (<>
				<Box sx={gridSx}>
					{dateField('activationDate', 'Дата активации')}
					<Box>
						{/* Плашка бессрочности у подписи поля (как в мокапе): отдельного
						    чекбокса нет — режим переключает кнопка «Бессрочно» в пресетах. */}
						<Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', mb: 0.5 }}>
							<Typography variant='caption' sx={{ fontWeight: 600 }}>
								Действует до
							</Typography>
							{perpetual && (
								<Box
									component='span'
									sx={{
										display: 'inline-flex',
										alignItems: 'center',
										gap: 0.5,
										px: 1,
										py: 0.25,
										borderRadius: '6px',
										bgcolor: '#eef2ff',
										border: '1px solid #e0e7ff',
										color: '#4338ca',
										fontSize: 11,
										fontWeight: 600,
										whiteSpace: 'nowrap',
										mt: '-2px',
										mb: '-1px',
									}}
								>
									<CheckIcon sx={{ fontSize: 12 }} />
									Бессрочная лицензия
								</Box>
							)}
						</Box>
						<Controller
							name='expiresAt'
							control={control}
							render={({ field }) => (
								<DatePicker
									disabled={perpetual || termMonthsValue > 0}
									value={dateValue(field.value)}
									onChange={value => field.onChange(dateString(value as dayjs.Dayjs | null))}
									slots={{ textField: DateTextField }}
									slotProps={{ textField: { fullWidth: true } }}
								/>
							)}
						/>
						<Box
							sx={{ display: 'flex', flexWrap: 'wrap', gap: 0.75, mt: 1 }}
							role='group'
							aria-label='Быстрый выбор срока действия'
						>
							{[
								{ label: '+1 мес.', months: 1 },
								{ label: '+6 мес.', months: 6 },
								{ label: '+1 год', months: 12 },
							].map(preset => (
								<Button
									key={preset.label}
									size='small'
									onClick={() => applyPreset(preset.months)}
									sx={presetButtonSx(!perpetual && expiresAtValue === presetDate(preset.months))}
								>
									{preset.label}
								</Button>
							))}
							<Button
								size='small'
								onClick={() => {
									setValue('perpetual', !perpetual)
									if (!perpetual) setValue('termMonths', 0)
								}}
								sx={presetButtonSx(perpetual, true)}
							>
								Бессрочно
							</Button>
						</Box>
					</Box>
				</Box>
				</>)}

				{activationMode === 'unactivated' && (
					<Stack spacing={1.5}>
						<Box
							sx={{
								px: 1.5,
								py: 1.25,
								borderRadius: '8px',
								bgcolor: '#f0f9ff',
								border: '1px solid #bae6fd',
								color: '#0369a1',
								fontSize: 13,
							}}
						>
							Отсчёт срока действия начнётся автоматически с момента активации.
						</Box>
						<Field label='Срок действия после активации'>
							<Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 0.75 }} role='group' aria-label='Срок действия после активации'>
								{[
									{ label: '6 мес.', months: 6 },
									{ label: '1 год', months: 12 },
									{ label: '2 года', months: 24 },
									{ label: '3 года', months: 36 },
								].map(preset => (
									<Button
										key={preset.months}
										size='small'
										onClick={() => applyTermPreset(preset.months)}
										sx={presetButtonSx(!perpetual && termMonthsValue === preset.months)}
									>
										{preset.label}
									</Button>
								))}
								<Button
									size='small'
									onClick={() => {
										setValue('perpetual', true)
										setValue('termMonths', 0)
									}}
									sx={presetButtonSx(perpetual, true)}
								>
									Бессрочно
								</Button>
							</Box>
							{!perpetual && (
								<Box sx={{ display: 'flex', alignItems: 'center', gap: 1, mt: 1 }}>
									<TextField
										type='number'
										value={termMonthsValue || ''}
										onChange={e => {
											const v = parseInt(e.target.value, 10)
											setValue('termMonths', Number.isNaN(v) ? 0 : v)
										}}
										slotProps={{
											input: {
												endAdornment: <Typography sx={{ fontSize: 12, color: 'text.secondary' }}>мес.</Typography>,
											},
										}}
										sx={{ width: 140 }}
									/>
									<Typography variant='caption' sx={{ color: 'text.secondary' }}>
										или своё значение
									</Typography>
								</Box>
							)}
						</Field>
					</Stack>
				)}

				<Stack spacing={1.5} sx={{ mt: 2 }}>
					<Controller
						name='autoRenew'
						control={control}
						render={({ field }) => (
							<SwitchCard
								title='Автопродление'
								description='Подписка продлевается сама, задачу создавать не нужно'
								checked={field.value}
								onChange={field.onChange}
							/>
						)}
					/>
					<Controller
						name='renewalTaskEnabled'
						control={control}
						render={({ field }) => (
							<SwitchCard
								title='Задача на продление'
								description='Заявка-напоминание ответственной группе до истечения срока'
								checked={field.value}
								onChange={field.onChange}
							/>
						)}
					/>
					{renewLine}
				</Stack>
			</Box>

			<CollapsibleSection
				title='Закупка'
				badge={
					<Box
						component='span'
						sx={{
							display: 'inline-flex',
							alignItems: 'center',
							px: 1,
							py: 0.25,
							borderRadius: '999px',
							bgcolor: '#f3f4f6',
							color: '#6b7280',
							fontSize: 11,
							fontWeight: 500,
							whiteSpace: 'nowrap',
						}}
					>
						Опционально
					</Box>
				}
				defaultOpen={Boolean(license?.shop || license?.orderNumber || license?.purchaseDate)}
			>
				<Box sx={gridSx}>
					{freeSoloField('shop', 'Магазин', shopOptions, 'Softline, Merlion…')}
					{dateField('purchaseDate', 'Дата покупки')}
					<Field label='Номер заказа / счёта'>
						<TextField fullWidth {...register('orderNumber')} placeholder='Номер заказа / счёта' />
					</Field>
					<Field label='Идентификатор у поставщика'>
						<TextField fullWidth {...register('externalId')} placeholder='Номер договора / ID подписки' />
					</Field>
				</Box>
			</CollapsibleSection>

			<CollapsibleSection
				title='Учётные данные аккаунта'
				badge={credentialsBadge}
				defaultOpen={Boolean(license?.login || license?.password || license?.passwordMasked)}
			>
				<Box sx={gridSx}>
					<Field label='Логин'>
						<TextField fullWidth autoComplete='off' {...register('login')} placeholder='user@corp.local' />
					</Field>
					<Field label='Пароль'>
						<Controller
							name='password'
							control={control}
							render={({ field }) => (
								<SecretField
									{...field}
									fullWidth
									placeholder={license?.passwordMasked ? 'Пароль скрыт' : undefined}
								/>
							)}
						/>
					</Field>
				</Box>
			</CollapsibleSection>

			<CollapsibleSection title='Дополнительно' defaultOpen={Boolean(license?.notes)}>
				<Field label='Примечание'>
					<TextField
						fullWidth
						{...register('notes')}
						multiline
						minRows={4}
						placeholder='Например: используется только в бухгалтерии'
					/>
				</Field>
			</CollapsibleSection>
		</Box>
	)
}
