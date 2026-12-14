import { type FC } from 'react'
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
import { ArrowRightLeftIcon, InfoIcon, XIcon } from 'lucide-mui'
import { Controller, FormProvider, useForm } from 'react-hook-form'
import { toast } from 'react-toastify'
import dayjs from 'dayjs'

import { DateTextField } from '@/components/DatePicker/DatePicker'
import { useGetRealmUsersQuery } from '@/features/user/usersApiSlice'
import { useGetAllEquipmentQuery } from '@/features/equipment/equipmentApiSlice'
import type { IEquipment } from '@/features/equipment/types/equipment'
import type { ILicense, ILicenseAssignment } from '../types/license'
import { useTransferLicenseAssignmentMutation } from '../licensesApiSlice'
import { licenseHolderLabel } from '../utils/licenseStatus'
import { Field } from './Field'

type Props = {
	open: boolean
	onClose: () => void
	license: ILicense
	assignment: ILicenseAssignment
}

type RealmUser = { id: string; lastName: string; firstName: string; username: string }

const userLabel = (u: RealmUser) => {
	const full = `${u.lastName} ${u.firstName}`.trim()
	return full ? `${full} (${u.username})` : u.username
}

const equipmentLabel = (e: IEquipment) =>
	[e.name, e.inventoryNumber && `инв. №${e.inventoryNumber}`].filter(Boolean).join(' · ')

export const TransferLicenseDialog: FC<Props> = ({ open, onClose, license, assignment }) => {
	const theme = useTheme()
	const isMobile = useMediaQuery(theme.breakpoints.down('sm'))
	const [transfer, { isLoading }] = useTransferLicenseAssignmentMutation()
	const { data: usersData } = useGetRealmUsersQuery('all')
	const { data: equipmentData } = useGetAllEquipmentQuery({ limit: 200 })

	const methods = useForm<{
		user: RealmUser | null
		holderName: string
		equipment: IEquipment | null
		seats: number
		transferredAt: string | null
		comment: string
	}>({
		defaultValues: {
			user: null,
			holderName: '',
			equipment: null,
			seats: assignment.seats,
			transferredAt: dayjs().format('YYYY-MM-DD'),
			comment: '',
		},
	})
	const { control, handleSubmit } = methods

	const onSubmit = handleSubmit(async form => {
		if (!form.user && !form.holderName.trim() && !form.equipment) {
			toast.error('Укажите нового держателя: пользователя, ФИО или оборудование')
			return
		}
		try {
			await transfer({
				id: license.id,
				assignmentId: assignment.id,
				body: {
					holderUserId: form.user?.id ?? null,
					holderName: form.holderName.trim() || undefined,
					equipmentId: form.equipment?.id ?? null,
					seats: Math.max(1, Number(form.seats) || assignment.seats),
					transferredAt: form.transferredAt ? dayjs(form.transferredAt).toISOString() : null,
					comment: form.comment,
				},
			}).unwrap()
			toast.success('Лицензия передана')
			onClose()
		} catch {
			// Ошибку уже показал apiSlice.
		}
	})

	const users = (usersData?.data ?? []) as RealmUser[]
	const equipment = equipmentData?.data ?? []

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
								Передать лицензию
							</Typography>
							<Typography variant='caption' sx={{ color: 'text.secondary' }}>
								{license.name} · сейчас у: {licenseHolderLabel(assignment)}
							</Typography>
						</Box>
						<IconButton onClick={onClose} sx={{ color: 'text.secondary' }}>
							<XIcon sx={{ fontSize: 18 }} />
						</IconButton>
					</DialogTitle>

					<DialogContent
						dividers
						sx={{ display: 'flex', flexDirection: 'column', gap: 2, px: { xs: 1.5, sm: 3 }, py: { xs: 2, sm: 2 } }}
					>
						<Field label='Новый держатель (пользователь)'>
							<Controller
								name='user'
								control={control}
								render={({ field }) => (
									<Autocomplete
										options={users}
										getOptionLabel={userLabel}
										isOptionEqualToValue={(o, v) => o.id === v.id}
										value={field.value}
										onChange={(_e, value) => field.onChange(value)}
										renderInput={params => <TextField {...params} size='small' placeholder='Выберите сотрудника' />}
									/>
								)}
							/>
						</Field>

						<Field label='Или свободное ФИО'>
							<Controller
								name='holderName'
								control={control}
								render={({ field }) => (
									<TextField size='small' fullWidth placeholder='Иванов Иван Иванович' {...field} />
								)}
							/>
						</Field>

						<Field label='Или оборудование'>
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
										renderInput={params => <TextField {...params} size='small' placeholder='Устройство, на которое переносится лицензия' />}
									/>
								)}
							/>
						</Field>

						<Box sx={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 2 }}>
							<Field label='Мест'>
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
							<Field label='Дата переноса'>
								<Controller
									name='transferredAt'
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
						</Box>

						<Field label='Комментарий (причина переноса)'>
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
							<Typography variant='body2'>Прежняя выдача будет закрыта</Typography>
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
								<ArrowRightLeftIcon sx={{ fontSize: 18, mr: 1 }} />
								Передать
							</Button>
						</Box>
					</DialogActions>
				</Box>
			</FormProvider>
		</Dialog>
	)
}
