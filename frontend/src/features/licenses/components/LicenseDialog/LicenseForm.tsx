import { useRef, type FC } from 'react'
import { Autocomplete, Box, Checkbox, Divider, FormControlLabel, TextField, Typography } from '@mui/material'
import { DatePicker } from '@mui/x-date-pickers/DatePicker'
import { ChevronDownIcon, LockIcon } from 'lucide-mui'
import { Controller, useFormContext, useWatch } from 'react-hook-form'
import dayjs from 'dayjs'

import type { ILicense } from '../../types/license'
import type { LicenseFormValues } from './form'
import { useGetLicenseCategoriesQuery, useGetLicenseHintsQuery } from '../../licensesApiSlice'
import { useGetAllEquipmentShopsQuery } from '@/features/equipment/equipmentApiSlice'
import { DateTextField } from '@/components/DatePicker/DatePicker'
import { SiteField } from '@/components/FormFields/SiteField'
import { FileDropZone } from '@/features/tasks/modules/attachments/FileDropZone'
import { CollapsibleSection } from '../CollapsibleSection'
import { SecretField } from '../SecretField'
import { Field, SectionLabel } from '../Field'
import { LicenseTermsSection } from './LicenseTermsSection'

const gridSx = { display: 'grid', gridTemplateColumns: { xs: '1fr', sm: '1fr 1fr' }, gap: 2 } as const
const span2Sx = { gridColumn: { xs: 'auto', sm: 'span 2' } } as const

const dateValue = (value: string | null) => (value ? dayjs(value) : null)
const dateString = (value: dayjs.Dayjs | null): string | null =>
	value && value.isValid() ? value.format('YYYY-MM-DD') : null

type Props = {
	license: ILicense | null
	// Очередь файлов секции «Дополнительно»: живут в оболочке диалога и
	// загружаются уже после сохранения лицензии (отмена ничего не применяет).
	pendingFiles?: File[]
	onPendingFilesChange?: (files: File[]) => void
}

// Секции формы лицензии (презентационная часть диалога — как EquipmentForm у
// оборудования): оболочка держит заголовок/футер и отправку, здесь только поля.
export const LicenseForm: FC<Props> = ({ license, pendingFiles = [], onPendingFilesChange }) => {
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

	const unlimited = useWatch({ control, name: 'unlimited' })

	const dateField = (name: 'purchaseDate', label: string) => (
		<Field label={label}>
			<Controller
				name={name}
				control={control}
				render={({ field }) => (
					<DatePicker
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
	const freeSoloField = (name: 'version' | 'shop', label: string, options: string[], placeholder: string) => (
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
		<Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5 }}>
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
				<Box sx={span2Sx}>
					<Field label='Редакция / вид лицензии'>
						<TextField fullWidth {...register('edition')} placeholder='Home & Business, Professional, OEM…' />
					</Field>
				</Box>
			</Box>

			<Divider />

			<Box>
				<SectionLabel>Места и ключи</SectionLabel>
				<Box sx={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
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
							<Field label='Площадка'>
								<SiteField name='siteId' />
							</Field>
						</Box>
					</Box>
					<Box sx={gridSx}>
						<Box>
							<Field
								label='Ключ лицензии'
								hint={
									license?.keyMasked
										? 'Код, который вводят на компьютере при установке. Оставьте пустым, чтобы не менять.'
										: 'Код, который вводят на компьютере при установке'
								}
							>
								<Controller
									name='licenseKey'
									control={control}
									render={({ field }) => (
										<SecretField
											{...field}
											fullWidth
											placeholder={license?.keyMasked ? 'Ключ скрыт' : 'XXXXX-XXXXX-XXXXX'}
										/>
									)}
								/>
							</Field>
						</Box>
						<Box>
							<Field
								label='Ключ на карточке'
								hint={
									license?.cardKeyMasked
										? 'Активация на сайте поставщика; для переустановки и переноса. Оставьте пустым, чтобы не менять.'
										: 'Активация на сайте поставщика; для переустановки и переноса'
								}
							>
								<Controller
									name='cardKey'
									control={control}
									render={({ field }) => (
										<SecretField
											{...field}
											fullWidth
											placeholder={license?.cardKeyMasked ? 'Ключ скрыт' : 'Код с карточки поставщика'}
										/>
									)}
								/>
							</Field>
						</Box>
					</Box>
				</Box>
			</Box>

			<Divider />

			<LicenseTermsSection license={license} />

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

			<CollapsibleSection
				title='Дополнительно'
				defaultOpen={Boolean(license?.notes) || pendingFiles.length > 0}
			>
				<Field label='Примечание'>
					<TextField
						fullWidth
						{...register('notes')}
						multiline
						minRows={4}
						placeholder='Например: используется только в бухгалтерии'
					/>
				</Field>
				{/* Файлы — только при создании: при редактировании существующие
				    вложения живут во вкладке карточки, а очередь без них путает. */}
				{!license && (
					<Field label='Файлы'>
						<FileDropZone files={pendingFiles} onChange={onPendingFilesChange} />
					</Field>
				)}
			</CollapsibleSection>
		</Box>
	)
}
