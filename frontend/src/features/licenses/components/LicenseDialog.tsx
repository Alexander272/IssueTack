import { type FC, useState } from 'react'
import {
	Box,
	Button,
	Dialog,
	DialogActions,
	DialogContent,
	DialogTitle,
	Divider,
	FormControlLabel,
	IconButton,
	Switch,
	TextField,
	Typography,
	useMediaQuery,
	useTheme,
} from '@mui/material'
import { DatePicker } from '@mui/x-date-pickers/DatePicker'
import { CheckIcon, FileKeyIcon, Trash2Icon, XIcon } from 'lucide-mui'
import { Controller, FormProvider, useForm } from 'react-hook-form'
import { toast } from 'react-toastify'
import dayjs from 'dayjs'

import { DateTextField } from '@/components/DatePicker/DatePicker'
import { ConfirmDialog } from '@/components/Dialogs/ConfirmDialog'
import { SiteField } from '@/components/FormFields/SiteField'
import type { ILicense, ILicenseDTO } from '../types/license'
import {
	useCreateLicenseMutation,
	useDeleteLicenseMutation,
	useUpdateLicenseMutation,
} from '../licensesApiSlice'
import { Field, SectionLabel } from './Field'

type Props = {
	open: boolean
	onClose: () => void
	license: ILicense | null
	canDelete: boolean
	onDeleted?: () => void
}

type FormValues = {
	name: string
	vendor: string
	externalId: string
	version: string
	edition: string
	login: string
	password: string
	licenseKey: string
	totalSeats: number
	purchaseDate: string | null
	expiresAt: string | null
	autoRenew: boolean
	supplier: string
	purchasePrice: string
	siteId: string
	renewalTaskEnabled: boolean
	notes: string
}

const toFormValues = (license: ILicense | null): FormValues =>
	license
		? {
				name: license.name,
				vendor: license.vendor,
				externalId: license.externalId,
				version: license.version,
				edition: license.edition,
				login: license.login,
				password: license.password,
				licenseKey: license.licenseKey,
				totalSeats: license.totalSeats,
				purchaseDate: license.purchaseDate,
				expiresAt: license.expiresAt,
				autoRenew: license.autoRenew,
				supplier: license.supplier,
				purchasePrice: license.purchasePrice ?? '',
				siteId: license.siteId ?? '',
				renewalTaskEnabled: license.renewalTaskEnabled,
				notes: license.notes,
			}
		: {
				name: '',
				vendor: '',
				externalId: '',
				version: '',
				edition: '',
				login: '',
				password: '',
				licenseKey: '',
				totalSeats: 0,
				purchaseDate: null,
				expiresAt: null,
				autoRenew: false,
				supplier: '',
				purchasePrice: '',
				siteId: '',
				renewalTaskEnabled: true,
				notes: '',
			}

const dateValue = (value: string | null) => (value ? dayjs(value) : null)
const dateString = (value: dayjs.Dayjs | null): string | null =>
	value && value.isValid() ? value.format('YYYY-MM-DD') : null

export const LicenseDialog: FC<Props> = ({ open, onClose, license, canDelete, onDeleted }) => {
	const theme = useTheme()
	const isMobile = useMediaQuery(theme.breakpoints.down('sm'))
	const isEdit = Boolean(license)
	const [createLicense, { isLoading: creating }] = useCreateLicenseMutation()
	const [updateLicense, { isLoading: updating }] = useUpdateLicenseMutation()
	const [deleteLicense, { isLoading: deleting }] = useDeleteLicenseMutation()
	const [deleteOpen, setDeleteOpen] = useState(false)
	const isLoading = creating || updating

	const methods = useForm<FormValues>({
		defaultValues: toFormValues(license),
		mode: 'onChange',
	})
	const { control, register, handleSubmit, formState } = methods

	const onSubmit = handleSubmit(async form => {
		if (!form.name.trim()) {
			toast.error('Укажите название лицензии')
			return
		}
		if (form.purchaseDate && form.expiresAt && form.expiresAt < form.purchaseDate) {
			toast.error('Дата окончания не может быть раньше даты покупки')
			return
		}
		const dto: ILicenseDTO = {
			id: license?.id ?? null,
			name: form.name.trim(),
			vendor: form.vendor.trim(),
			externalId: form.externalId.trim(),
			version: form.version.trim(),
			edition: form.edition.trim(),
			login: form.login.trim(),
			password: form.password,
			licenseKey: form.licenseKey.trim(),
			totalSeats: Math.max(0, Number(form.totalSeats) || 0),
			purchaseDate: form.purchaseDate || null,
			expiresAt: form.expiresAt || null,
			autoRenew: form.autoRenew,
			supplier: form.supplier.trim(),
			purchasePrice: form.purchasePrice.trim() || null,
			siteId: form.siteId || null,
			renewalTaskEnabled: form.renewalTaskEnabled,
			notes: form.notes,
		}
		try {
			if (isEdit) {
				await updateLicense(dto).unwrap()
				toast.success('Лицензия обновлена')
			} else {
				await createLicense(dto).unwrap()
				toast.success('Лицензия создана')
			}
			onClose()
		} catch {
			// Ошибку уже показал apiSlice.
		}
	})

	const handleDelete = async () => {
		if (!license) return
		try {
			await deleteLicense(license.id).unwrap()
			toast.success('Лицензия удалена')
			setDeleteOpen(false)
			onDeleted?.()
			onClose()
		} catch {
			setDeleteOpen(false)
		}
	}

	const dateField = (name: 'purchaseDate' | 'expiresAt', label: string) => (
		<Field label={label}>
			<Controller
				name={name}
				control={control}
				render={({ field }) => (
					<DatePicker
						value={dateValue(field.value)}
						onChange={value => field.onChange(dateString(value as dayjs.Dayjs | null))}
						slots={{ textField: DateTextField }}
						slotProps={{ textField: { size: 'small', fullWidth: true } }}
					/>
				)}
			/>
		</Field>
	)

	return (
		<Dialog
			open={open}
			onClose={onClose}
			fullWidth
			fullScreen={isMobile}
			maxWidth='md'
			slotProps={{
				paper: {
					sx: {
						borderRadius: { xs: 0, sm: '16px' },
						maxHeight: { xs: 'none', sm: '90vh' },
					},
				},
			}}
		>
			<FormProvider {...methods}>
				<Box component='form' onSubmit={onSubmit} noValidate>
					<DialogTitle
						component='div'
						sx={{
							m: 0,
							px: { xs: 1.5, sm: 2 },
							py: 2,
							display: 'flex',
							justifyContent: 'space-between',
							alignItems: 'flex-start',
						}}
					>
						<Box>
							<Typography variant='h6' sx={{ fontWeight: 'bold' }}>
								{isEdit ? 'Редактирование лицензии' : 'Новая лицензия'}
							</Typography>
							<Typography variant='caption' sx={{ color: 'text.secondary' }}>
								{isEdit ? 'Обновите реквизиты лицензии' : 'Лицензия будет добавлена в реестр'}
							</Typography>
						</Box>
						<IconButton onClick={onClose} sx={{ color: 'text.secondary' }}>
							<XIcon sx={{ fontSize: 18 }} />
						</IconButton>
					</DialogTitle>

					<DialogContent dividers sx={{ px: { xs: 1.5, sm: 3 }, py: { xs: 2, sm: 3 } }}>
						<Box sx={{ display: 'flex', flexDirection: 'column', gap: 3 }}>
							{/* Первая группа полей — без подписи, как в форме оборудования. */}
							<Box sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr', sm: '1fr 1fr' }, gap: 2 }}>
									<Field label='Название' required>
										<TextField size='small' fullWidth {...register('name', { required: true })} placeholder='Microsoft 365 Business' />
									</Field>
									<Field label='Производитель / вендор'>
										<TextField size='small' fullWidth {...register('vendor')} placeholder='Microsoft' />
									</Field>
									<Field label='Ключ лицензии'>
										<TextField
											size='small'
											fullWidth
											autoComplete='off'
											{...register('licenseKey')}
											placeholder={license?.keyMasked ? 'Ключ скрыт' : 'XXXXX-XXXXX-…'}
											helperText={
												license?.keyMasked
													? 'Ключ виден только при праве на запись. Оставьте пустым, чтобы не менять.'
													: undefined
											}
										/>
									</Field>
									<Field label='Всего мест (0 — без лимита)'>
										<TextField size='small' fullWidth type='number' {...register('totalSeats')} />
									</Field>
									<Field label='Идентификатор лицензии'>
										<TextField size='small' fullWidth {...register('externalId')} placeholder='Номер/ID у поставщика' />
									</Field>
									<Field label='Версия продукта'>
										<TextField size='small' fullWidth {...register('version')} placeholder='Office 2021, Windows 11…' />
									</Field>
									<Field label='Редакция / вид лицензии'>
										<TextField size='small' fullWidth {...register('edition')} placeholder='Home & Business, Professional, OEM…' />
									</Field>
								</Box>

							<Divider />

							<Box>
								<SectionLabel>Учётные данные аккаунта</SectionLabel>
								<Box sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr', sm: '1fr 1fr' }, gap: 2 }}>
									<Field label='Логин'>
										<TextField size='small' fullWidth autoComplete='off' {...register('login')} placeholder='user@corp.local' />
									</Field>
									<Field label='Пароль'>
										<TextField
											size='small'
											fullWidth
											type='password'
											autoComplete='new-password'
											{...register('password')}
											placeholder={license?.passwordMasked ? 'Пароль скрыт' : ''}
											helperText={
												license?.passwordMasked
													? 'Пароль виден только при праве на запись. Оставьте пустым, чтобы не менять.'
													: undefined
											}
										/>
									</Field>
								</Box>
							</Box>

							<Divider />

							<Box>
								<SectionLabel>Сроки и покупка</SectionLabel>
								<Box sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr', sm: '1fr 1fr' }, gap: 2 }}>
									{dateField('purchaseDate', 'Дата покупки')}
									{dateField('expiresAt', 'Действует до')}
									<Field label='Поставщик'>
										<TextField size='small' fullWidth {...register('supplier')} />
									</Field>
									<Field label='Цена покупки'>
										<TextField size='small' fullWidth {...register('purchasePrice')} placeholder='12345.67' />
									</Field>
								</Box>
							</Box>

							<Divider />

							<Box>
								<SectionLabel>Дополнительно</SectionLabel>
								<Box sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr', sm: '1fr 1fr' }, gap: 2 }}>
									<Field label='Площадка'>
										<SiteField name='siteId' />
									</Field>
									<Field label='Примечание'>
										<TextField size='small' fullWidth {...register('notes')} multiline minRows={1} />
									</Field>
								</Box>
							</Box>
						</Box>
						<Box sx={{ display: 'flex', gap: 3, mt: 2, flexWrap: 'wrap' }}>
							<Controller
								name='autoRenew'
								control={control}
								render={({ field }) => (
									<FormControlLabel
										control={<Switch size='small' checked={field.value} onChange={e => field.onChange(e.target.checked)} />}
										label='Автопродление'
									/>
								)}
							/>
							<Controller
								name='renewalTaskEnabled'
								control={control}
								render={({ field }) => (
									<FormControlLabel
										control={<Switch size='small' checked={field.value} onChange={e => field.onChange(e.target.checked)} />}
										label='Задача на продление'
									/>
								)}
							/>
						</Box>
						{license?.keyMasked && (
							<Typography variant='caption' sx={{ color: '#92400e', display: 'block', mt: 1 }}>
								У вас нет права на просмотр ключа — поле придёт пустым и ключ не изменится.
							</Typography>
						)}
					</DialogContent>

					<DialogActions
						sx={{
							justifyContent: 'space-between',
							bgcolor: 'grey.50',
							px: { xs: 1.5, sm: 2 },
							py: 2,
						}}
					>
						{isEdit ? (
							canDelete ? (
								<Button
									type='button'
									variant='outlined'
									color='error'
									onClick={() => setDeleteOpen(true)}
									disabled={deleting}
									startIcon={<Trash2Icon sx={{ fontSize: 18 }} />}
									sx={{ textTransform: 'none' }}
								>
									Удалить
								</Button>
							) : (
								<Box />
							)
						) : (
							<Box sx={{ display: 'flex', alignItems: 'center', gap: 1, color: 'text.secondary' }}>
								<FileKeyIcon sx={{ fontSize: 16, color: 'primary.main' }} />
								<Typography variant='body2'>Лицензия будет добавлена в реестр</Typography>
							</Box>
						)}

						<Box sx={{ display: 'flex', gap: 1 }}>
							<Button
								type='button'
								onClick={onClose}
								variant='outlined'
								sx={{ textTransform: 'none', color: 'text.primary', borderColor: 'grey.300' }}
							>
								Отмена
							</Button>
							<Button
								type='submit'
								variant='contained'
								disabled={isLoading || !formState.isValid}
								startIcon={isEdit ? undefined : <CheckIcon sx={{ fontSize: 16 }} />}
								sx={{ textTransform: 'none', px: 3 }}
							>
								{isEdit ? 'Сохранить' : 'Создать'}
							</Button>
						</Box>
					</DialogActions>
				</Box>
			</FormProvider>

			<ConfirmDialog
				open={deleteOpen}
				title='Удаление лицензии'
				message={`Вы уверены, что хотите удалить «${license?.name ?? ''}»? Выдачи будут удалены, история задач на продление — тоже. Действие необратимо.`}
				confirmLabel='Удалить'
				confirmColor='error'
				onConfirm={handleDelete}
				onCancel={() => setDeleteOpen(false)}
				loading={deleting}
			/>
		</Dialog>
	)
}
