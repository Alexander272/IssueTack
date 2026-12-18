import { useState, type FC } from 'react'
import {
	Autocomplete,
	Box,
	Button,
	Dialog,
	DialogActions,
	DialogContent,
	DialogTitle,
	IconButton,
	MenuItem,
	TextField,
	Typography,
	useMediaQuery,
	useTheme,
} from '@mui/material'
import { DatePicker } from '@mui/x-date-pickers/DatePicker'
import { ArrowRightLeftIcon, InfoIcon, PlusIcon, XIcon } from 'lucide-mui'
import { Controller, FormProvider, useForm } from 'react-hook-form'
import { toast } from 'react-toastify'
import dayjs from 'dayjs'

import { DateTextField } from '@/components/DatePicker/DatePicker'
import { useGetRealmUsersQuery } from '@/features/user/usersApiSlice'
import { useGetAllDepartmentsQuery } from '@/features/departments/departmentsApiSlice'
import { departmentLabel } from '@/features/departments/utils/departmentLabel'
import { useGetAllEquipmentQuery } from '@/features/equipment/equipmentApiSlice'
import type { IEquipment } from '@/features/equipment/types/equipment'
import { equipmentOptionMeta, filterEquipmentUnits } from '@/features/equipment/utils/equipmentOption'
import { EquipmentOptionRow } from '@/features/equipment/components/EquipmentOptionRow'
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

type RealmUser = { id: string; lastName: string; firstName: string; username: string; departmentId?: string | null }

const userLabel = (u: RealmUser) => {
	const full = `${u.lastName} ${u.firstName}`.trim()
	return full ? `${full} (${u.username})` : u.username
}

export const TransferLicenseDialog: FC<Props> = ({ open, onClose, license, assignment }) => {
	const theme = useTheme()
	const isMobile = useMediaQuery(theme.breakpoints.down('sm'))
	const [transfer, { isLoading }] = useTransferLicenseAssignmentMutation()
	const { data: usersData } = useGetRealmUsersQuery('all')
	const { data: departmentsData } = useGetAllDepartmentsQuery()
	const departmentOptions = (departmentsData?.data ?? []).filter(
		d => !d.siteId || !assignment.siteId || d.siteId === assignment.siteId,
	)
	const { data: equipmentData } = useGetAllEquipmentQuery({ licenseList: true })
	// Свободное ФИО нужно далеко не всегда (как в выдаче) — поле раскрывается
	// по кнопке, а не висит постоянно между пользователем и оборудованием.
	const [showFreeName, setShowFreeName] = useState(false)

	const methods = useForm<{
		user: RealmUser | null
		holderName: string
		equipment: IEquipment | null
		departmentId: string
		seats: number
		transferredAt: string | null
		comment: string
	}>({
		defaultValues: {
			user: null,
			holderName: '',
			equipment: null,
			departmentId: assignment.departmentId ?? '', 
			seats: assignment.seats,
			transferredAt: dayjs().format('YYYY-MM-DD'),
			comment: '',
		},
	})
	const { control, handleSubmit, setValue } = methods

	const onSubmit = handleSubmit(async form => {
		if (!form.user && !form.holderName.trim() && !form.equipment) {
			toast.error('Укажите, за кого закрепить: сотрудника, ФИО или устройство')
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
					departmentId: form.departmentId || null,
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
							<Typography variant='caption' component='p' sx={{ color: 'text.secondary' }}>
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
						<Field label='Закрепить за сотрудником'>
							<Controller
								name='user'
								control={control}
								render={({ field }) => (
									<Autocomplete
										options={users}
										getOptionLabel={userLabel}
										getOptionKey={option => option.id}
										isOptionEqualToValue={(o, v) => o.id === v.id}
										value={field.value}
										onChange={(_e, value) => {
											field.onChange(value)
											// Системный сотрудник: отдел подставляем из его профиля.
											if (value) setValue('departmentId', value.departmentId ?? '')
										}}
										renderInput={params => <TextField {...params} placeholder='Выберите сотрудника' />}
									/>
								)}
							/>
						</Field>

						{showFreeName ? (
							<Field label='Свободное ФИО (без учётной записи)'>
								<Controller
									name='holderName'
									control={control}
									render={({ field }) => (
										<TextField
											autoFocus
											fullWidth
											placeholder='Иванов Иван Иванович'
											slotProps={{
												input: {
													endAdornment: (
														<IconButton
															size='small'
															title='Убрать поле'
															onClick={() => {
																field.onChange('')
																setShowFreeName(false)
															}}
														>
															<XIcon sx={{ fontSize: 16 }} />
														</IconButton>
													),
												},
											}}
											{...field}
										/>
									)}
								/>
							</Field>
						) : (
							<Button
								size='small'
								variant='text'
								startIcon={<PlusIcon sx={{ fontSize: 14 }} />}
								onClick={() => setShowFreeName(true)}
								sx={{ textTransform: 'none', justifyContent: 'flex-start', px: 0.5, alignSelf: 'flex-start' }}
							>
								Свободное ФИО (без учётной записи)
							</Button>
						)}

						<Field label='Или оборудование'>
							<Controller
								name='equipment'
								control={control}
								render={({ field }) => (
									<Autocomplete
										options={equipment}
										getOptionLabel={option => equipmentOptionMeta(option).label}
										getOptionKey={option => option.id}
										filterOptions={filterEquipmentUnits}
										isOptionEqualToValue={(o, v) => o.id === v.id}
										value={field.value}
										onChange={(_e, value) => field.onChange(value)}
										renderOption={(props, option) => {
											const { key, ...rest } = props
											const meta = equipmentOptionMeta(option)
											return <EquipmentOptionRow key={key} optionProps={rest} label={meta.label} details={meta.details} />
										}}
										renderInput={params => <TextField {...params} placeholder='Устройство, на которое переносится лицензия' />}
									/>
								)}
							/>
						</Field>

						<Field label='Отдел'>
							<Controller
								name='departmentId'
								control={control}
								render={({ field }) => (
									<TextField
										{...field}
										select
										fullWidth
										value={field.value}
										onChange={e => field.onChange(e.target.value)}
									>
										<MenuItem value=''>
											<em>Не указан</em>
										</MenuItem>
										{departmentOptions.map(department => (
											<MenuItem key={department.id} value={department.id}>
												{departmentLabel(department)}
											</MenuItem>
										))}
									</TextField>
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
											slotProps={{ textField: { fullWidth: true } }}
										/>
									)}
								/>
							</Field>
						</Box>

						<Field label='Комментарий (причина переноса)'>
							<Controller
								name='comment'
								control={control}
								render={({ field }) => (
									<TextField
										fullWidth
										multiline
										minRows={2}
										placeholder='Необязательно: например, сотрудник перешёл в другой отдел'
										{...field}
									/>
								)}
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
