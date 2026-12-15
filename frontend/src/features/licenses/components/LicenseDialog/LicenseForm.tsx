import { useRef, type FC, type ReactNode } from 'react'
import {
	Autocomplete,
	Box,
	Button,
	Checkbox,
	Divider,
	FormControlLabel,
	Stack,
	TextField,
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
import { useGetLicenseHintsQuery } from '../../licensesApiSlice'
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

	const [unlimited, perpetual, expiresAtValue, renewalTaskEnabledValue, purchaseDateValue] = useWatch({
		control,
		name: ['unlimited', 'perpetual', 'expiresAt', 'renewalTaskEnabled', 'purchaseDate'],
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
		name: 'vendor' | 'version' | 'shop',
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
	const presetBase = purchaseDateValue ? dayjs(purchaseDateValue) : dayjs()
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
		setValue('expiresAt', presetDate(months))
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
				{freeSoloField('vendor', 'Производитель / вендор', hints?.vendors ?? [], 'Microsoft')}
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
				<SectionLabel>Сроки и продление</SectionLabel>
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
									disabled={perpetual}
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
								onClick={() => setValue('perpetual', !perpetual)}
								sx={presetButtonSx(perpetual, true)}
							>
								Бессрочно
							</Button>
						</Box>
					</Box>
				</Box>
				<Stack spacing={1.5} sx={{ mt: 2 }}>
					<Controller
						name='autoRenew'
						control={control}
						render={({ field }) => (
							<SwitchCard
								title='Автопродление'
								description='Вендор продлевает подписку самостоятельно'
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
