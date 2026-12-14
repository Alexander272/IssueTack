import { type FC, useState } from 'react'
import {
	Autocomplete,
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
import { DatePicker } from '@mui/x-date-pickers/DatePicker'
import { FileKeyIcon, UserPlusIcon, XIcon } from 'lucide-mui'
import { Controller, FormProvider, useForm } from 'react-hook-form'
import { toast } from 'react-toastify'
import dayjs from 'dayjs'

import { DateTextField } from '@/components/DatePicker/DatePicker'
import { SiteField } from '@/components/FormFields/SiteField'
import { useGetRealmUsersQuery } from '@/features/user/usersApiSlice'
import { useGetAllEquipmentQuery } from '@/features/equipment/equipmentApiSlice'
import type { IEquipment } from '@/features/equipment/types/equipment'
import type { ILicense, ILicenseHolderInput } from '../types/license'
import { useAssignLicenseMutation } from '../licensesApiSlice'
import { LICENSE_ACCENT, solidButtonSx } from './detailConsts'
import { LicenseStatusBadge } from './LicenseStatusBadge'
import { Field } from './Field'

type Props = {
	open: boolean
	onClose: () => void
	license: ILicense
}

type RealmUser = { id: string; lastName: string; firstName: string; username: string }

const userLabel = (u: RealmUser) => {
	const full = `${u.lastName} ${u.firstName}`.trim()
	return full ? `${full} (${u.username})` : u.username
}

const equipmentLabel = (e: IEquipment) =>
	[e.name, e.inventoryNumber && `инв. №${e.inventoryNumber}`, e.serialNumber && `S/N ${e.serialNumber}`]
		.filter(Boolean)
		.join(' · ')

export const AssignLicenseDialog: FC<Props> = ({ open, onClose, license }) => {
	const [assign, { isLoading }] = useAssignLicenseMutation()
	const { data: usersData } = useGetRealmUsersQuery('all')
	const { data: equipmentData } = useGetAllEquipmentQuery({ limit: 200 })
	// Свободное ФИО — отдельным полем вне RHF-выбора пользователей: оно
	// добавляет ещё одного держателя к выбранным пользователям.
	const [freeName, setFreeName] = useState('')

	const methods = useForm<{
		users: RealmUser[]
		equipment: IEquipment | null
		siteId: string
		seats: number
		assignedAt: string | null
		comment: string
	}>({
		defaultValues: {
			users: [],
			equipment: null,
			siteId: license.siteId ?? '',
			seats: 1,
			assignedAt: dayjs().format('YYYY-MM-DD'),
			comment: '',
		},
	})
	const { control, handleSubmit } = methods

	const onSubmit = handleSubmit(async form => {
		const holders: ILicenseHolderInput[] = form.users.map(u => ({
			holderUserId: u.id,
			equipmentId: form.equipment?.id ?? undefined,
		}))
		const trimmedFreeName = freeName.trim()
		if (trimmedFreeName) {
			holders.push({ holderName: trimmedFreeName, equipmentId: form.equipment?.id ?? undefined })
		}
		if (holders.length === 0 && form.equipment) {
			holders.push({ equipmentId: form.equipment.id })
		}
		if (holders.length === 0) {
			toast.error('Укажите хотя бы одного держателя: пользователя, ФИО или оборудование')
			return
		}
		try {
			await assign({
				id: license.id,
				body: {
					holders,
					siteId: form.siteId || null,
					seats: Math.max(1, Number(form.seats) || 1),
					assignedAt: form.assignedAt ? dayjs(form.assignedAt).toISOString() : null,
					comment: form.comment,
				},
			}).unwrap()
			toast.success(holders.length > 1 ? `Выдано держателям: ${holders.length}` : 'Лицензия выдана')
			onClose()
		} catch {
			// Ошибку уже показал apiSlice (например, не хватает свободных мест).
		}
	})

	const equipment = equipmentData?.data ?? []
	const users = (usersData?.data ?? []) as RealmUser[]

	return (
		<Dialog open={open} onClose={onClose} maxWidth='sm' fullWidth slotProps={{ paper: { sx: { borderRadius: '12px' } } }}>
			<FormProvider {...methods}>
			<Box component='form' onSubmit={onSubmit} noValidate>
				<DialogTitle sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'flex-start', pb: 1 }}>
					<Box>
						<Typography variant='h6' sx={{ fontWeight: 700 }}>
							Выдать лицензию
						</Typography>
						<Typography variant='body2' sx={{ color: '#6b7280' }}>
							{license.name}
							{license.totalSeats > 0
								? ` · свободно ${Math.max(0, license.totalSeats - license.usedSeats)} из ${license.totalSeats} мест`
								: ' · лимит мест не задан'}
						</Typography>
					</Box>
					<IconButton size='small' onClick={onClose} aria-label='Закрыть'>
						<XIcon sx={{ fontSize: 20 }} />
					</IconButton>
				</DialogTitle>

				<DialogContent sx={{ display: 'flex', flexDirection: 'column', gap: 2, pt: 1 }}>
					{/* Карточка выдаваемого — как в диалоге выдачи оборудования: что
					    выдаём видно до полей, места — сразу. */}
					<Box
						sx={{
							display: 'flex',
							alignItems: 'center',
							gap: 1.5,
							p: 1.5,
							border: '1px solid #e9eef5',
							borderRadius: '12px',
							bgcolor: '#f8fafc',
						}}
					>
						<Box
							sx={{
								width: 40,
								height: 40,
								borderRadius: '10px',
								bgcolor: `${LICENSE_ACCENT}1a`,
								color: LICENSE_ACCENT,
								display: 'flex',
								alignItems: 'center',
								justifyContent: 'center',
								flexShrink: 0,
							}}
						>
							<FileKeyIcon sx={{ fontSize: 20 }} />
						</Box>
						<Box sx={{ flexGrow: 1, minWidth: 0 }}>
							<Typography sx={{ fontSize: '0.875rem', fontWeight: 600, color: '#111827' }} noWrap>
								{license.name}
							</Typography>
							<Typography variant='body2' sx={{ color: '#6b7280' }}>
								{license.totalSeats > 0
									? `Свободно ${Math.max(0, license.totalSeats - license.usedSeats)} из ${license.totalSeats} мест`
									: 'Лимит мест не задан'}
								{license.vendor ? ` · ${license.vendor}` : ''}
							</Typography>
						</Box>
						<LicenseStatusBadge license={license} />
					</Box>
					<Field label='Пользователи (можно несколько)'>
						<Controller
							name='users'
							control={control}
							render={({ field }) => (
								<Autocomplete
									multiple
									options={users}
									getOptionLabel={userLabel}
									isOptionEqualToValue={(o, v) => o.id === v.id}
									value={field.value}
									onChange={(_e, value) => field.onChange(value)}
									renderInput={params => (
										<TextField {...params} size='small' placeholder='Выберите пользователей, кто пользуется лицензией' />
									)}
								/>
							)}
						/>
					</Field>

					<Field label='Или свободное ФИО (без учётной записи)'>
						<TextField
							size='small'
							fullWidth
							value={freeName}
							onChange={e => setFreeName(e.target.value)}
							placeholder='Иванов Иван Иванович'
						/>
					</Field>

					<Field label='Оборудование (привязка к устройству)'>
						<Controller
							name='equipment'
							control={control}
							render={({ field }) => (
								<Autocomplete
									options={equipment}
									getOptionLabel={equipmentLabel}
									isOptionEqualToValue={(o, v) => o.id === v.id}
									value={field.value}
									onChange={(_e, value) => field.onChange(value)}
									renderInput={params => (
										<TextField {...params} size='small' placeholder='Необязательно: устройство, на котором установлена лицензия' />
									)}
								/>
							)}
						/>
					</Field>

					<Box sx={{ display: 'grid', gridTemplateColumns: '1fr 1fr 1fr', gap: 2 }}>
						<Field label='Мест на держателя'>
							<Controller
								name='seats'
								control={control}
								render={({ field }) => (
									<TextField
										size='small'
										fullWidth
										type='number'
										value={field.value}
										onChange={e => field.onChange(Number(e.target.value))}
									/>
								)}
							/>
						</Field>
						<Field label='Дата выдачи'>
							<Controller
								name='assignedAt'
								control={control}
								render={({ field }) => (
									<DatePicker
										value={field.value ? dayjs(field.value) : null}
										onChange={value =>
											field.onChange(value ? (value as dayjs.Dayjs).format('YYYY-MM-DD') : null)
										}
										slots={{ textField: DateTextField }}
										slotProps={{ textField: { size: 'small', fullWidth: true } }}
									/>
								)}
							/>
						</Field>
						<Field label='Площадка'>
							<SiteField name='siteId' />
						</Field>
					</Box>

					<Field label='Комментарий'>
						<Controller
							name='comment'
							control={control}
							render={({ field }) => <TextField size='small' fullWidth multiline minRows={2} {...field} />}
						/>
					</Field>
				</DialogContent>

				<DialogActions sx={{ px: 3, pb: 2 }}>
					<Button onClick={onClose} variant='outlined' sx={{ textTransform: 'none' }}>
						Отмена
					</Button>
					<Button
						type='submit'
						disabled={isLoading}
						startIcon={<UserPlusIcon sx={{ fontSize: 14 }} />}
						sx={solidButtonSx}
					>
						Выдать
					</Button>
				</DialogActions>
			</Box>
			</FormProvider>
		</Dialog>
	)
}
