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
	useMediaQuery,
	useTheme,
} from '@mui/material'
import { DatePicker } from '@mui/x-date-pickers/DatePicker'
import { FileKeyIcon, InfoIcon, UserPlusIcon, XIcon } from 'lucide-mui'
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
import { LICENSE_ACCENT } from './detailConsts'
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
	const theme = useTheme()
	const isMobile = useMediaQuery(theme.breakpoints.down('sm'))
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
		<Dialog
			open={open}
			onClose={onClose}
			fullWidth
			fullScreen={isMobile}
			maxWidth='sm'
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
							Выдача лицензии
						</Typography>
						<Typography variant='caption' sx={{ color: 'text.secondary' }}>
							Передача мест лицензии держателям
						</Typography>
					</Box>
					<IconButton onClick={onClose} sx={{ color: 'text.secondary' }}>
						<XIcon sx={{ fontSize: 18 }} />
					</IconButton>
				</DialogTitle>

				<DialogContent dividers sx={{ display: 'flex', flexDirection: 'column', gap: 2, px: { xs: 1.5, sm: 3 }, py: { xs: 2, sm: 2 } }}>
					{/* Карточка выдаваемого — как в диалоге выдачи оборудования: что
					    выдаём видно до полей, места — сразу. */}
					<Box
						sx={{
							display: 'flex',
							alignItems: 'center',
							gap: 1.5,
							p: 2,
							borderRadius: '10px',
							border: '1px solid',
							borderColor: 'primary.main',
							bgcolor: 'rgba(234, 238, 252, 0.5)',
						}}
					>
						<Box
							sx={{
								display: 'flex',
								alignItems: 'center',
								justifyContent: 'center',
								width: 48,
								height: 48,
								borderRadius: '8px',
								bgcolor: `${LICENSE_ACCENT}1a`,
								flexShrink: 0,
							}}
						>
							<FileKeyIcon sx={{ fontSize: 22, color: LICENSE_ACCENT }} />
						</Box>
						<Box sx={{ minWidth: 0, flex: 1 }}>
							<Box sx={{ display: 'flex', alignItems: 'center', gap: 1, flexWrap: 'wrap' }}>
								<Typography sx={{ fontSize: '0.875rem', fontWeight: 600 }}>{license.name}</Typography>
								<LicenseStatusBadge license={license} />
							</Box>
							<Typography variant='caption' sx={{ color: 'text.secondary' }}>
								{license.totalSeats > 0
									? `Свободно ${Math.max(0, license.totalSeats - license.usedSeats)} из ${license.totalSeats} мест`
									: 'Лимит мест не задан'}
								{license.vendor ? ` · ${license.vendor}` : ''}
							</Typography>
						</Box>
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

				<DialogActions
					sx={{ justifyContent: 'space-between', bgcolor: 'grey.50', px: { xs: 1.5, sm: 2 }, py: 2 }}
				>
					<Box sx={{ display: 'flex', alignItems: 'center', gap: 0.75, color: 'text.secondary' }}>
						<InfoIcon sx={{ fontSize: 16, color: 'info.main' }} />
						<Typography variant='body2'>
							{license.totalSeats > 0
								? `Свободно мест: ${Math.max(0, license.totalSeats - license.usedSeats)}`
								: 'Лимит мест не задан — выдача не ограничена'}
						</Typography>
					</Box>

					<Box sx={{ display: 'flex', gap: 1 }}>
						<Button
							type='button'
							onClick={onClose}
							variant='outlined'
							sx={{
								textTransform: 'none',
								color: 'text.primary',
								borderColor: 'grey.300',
								backgroundColor: 'white',
							}}
						>
							Отмена
						</Button>
						<Button type='submit' variant='contained' disabled={isLoading} sx={{ textTransform: 'none', px: 3 }}>
							<UserPlusIcon sx={{ fontSize: 18, mr: 1 }} />
							Выдать
						</Button>
					</Box>
				</DialogActions>
			</Box>
			</FormProvider>
		</Dialog>
	)
}
