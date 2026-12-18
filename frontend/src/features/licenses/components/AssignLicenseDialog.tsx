import { useEffect, useRef, useState, type FC } from 'react'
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
import { FileKeyIcon, InfoIcon, PlusIcon, UserPlusIcon, XIcon } from 'lucide-mui'
import { Controller, FormProvider, useForm, useWatch } from 'react-hook-form'
import { toast } from 'react-toastify'
import dayjs from 'dayjs'

import { DateTextField } from '@/components/DatePicker/DatePicker'
import { SiteField } from '@/components/FormFields/SiteField'
import { useGetRealmUsersQuery } from '@/features/user/usersApiSlice'
import { useGetAllDepartmentsQuery } from '@/features/departments/departmentsApiSlice'
import { departmentLabel } from '@/features/departments/utils/departmentLabel'
import { useGetAllEquipmentQuery } from '@/features/equipment/equipmentApiSlice'
import type { IEquipment } from '@/features/equipment/types/equipment'
import { equipmentOptionMeta, filterEquipmentUnits } from '@/features/equipment/utils/equipmentOption'
import { EquipmentOptionRow } from '@/features/equipment/components/EquipmentOptionRow'
import { NotifierSelector } from '@/features/tasks/components/TaskCreateForm/NotifierSelector'
import { pluralize } from '@/utils/plural'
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

export const AssignLicenseDialog: FC<Props> = ({ open, onClose, license }) => {
	const theme = useTheme()
	const isMobile = useMediaQuery(theme.breakpoints.down('sm'))
	const [assign, { isLoading }] = useAssignLicenseMutation()
	const { data: usersData } = useGetRealmUsersQuery('all')
	const { data: departmentsData } = useGetAllDepartmentsQuery()
	const { data: equipmentData } = useGetAllEquipmentQuery({ licenseList: true })
	// Свободное ФИО — отдельным полем вне RHF-выбора пользователей: оно
	// добавляет ещё одного держателя к выбранным пользователям. Нужно далеко
	// не всегда, поэтому поле раскрывается по кнопке, а не висит постоянно.
	const [freeName, setFreeName] = useState('')
	const [showFreeName, setShowFreeName] = useState(false)

	const methods = useForm<{
		users: string[]
		equipment: IEquipment | null
		// Отдел держателей: для системных пользователей подставляется их отдел,
		// для свободного ФИО и устройства выбирается вручную. Один отдел на
		// выдачу (пакетную): у каждого держателя в DTO уходит свой снимок.
		departmentId: string
		siteId: string
		seats: number
		assignedAt: string | null
		comment: string
	}>({
		defaultValues: {
			users: [],
			equipment: null,
			departmentId: '',
			siteId: license.siteId ?? '',
			seats: 1,
			assignedAt: dayjs().format('YYYY-MM-DD'),
			comment: '',
		},
	})
	const { control, handleSubmit, getValues, setValue } = methods
	const [watchedUsers, watchedEquipment, watchedSeats, watchedSiteId] = useWatch({
		control,
		name: ['users', 'equipment', 'seats', 'siteId'],
	})

	const users = usersData?.data ?? []
	const equipment = equipmentData?.data ?? []

	// Автоподстановка площадки (как в мокапе): от первого выбранного
	// пользователя или оборудования — пока площадку не тронули вручную
	// (текущее значение равно дефолту лицензии или предыдущей автоподстановке).
	const autoSiteId = watchedEquipment?.siteId ?? users.find(u => u.id === watchedUsers?.[0])?.siteId ?? null
	const prevAutoSiteRef = useRef<string | null>(null)
	useEffect(() => {
		if (!autoSiteId) return
		const current = getValues('siteId')
		if (current === (license.siteId ?? '') || current === prevAutoSiteRef.current) {
			if (current !== autoSiteId) setValue('siteId', autoSiteId)
			prevAutoSiteRef.current = autoSiteId
		}
	}, [autoSiteId, getValues, license.siteId, setValue])
	// Автоподстановка отдела: один системный пользователь без свободного ФИО и
	// устройства — подставляем его отдел (как площадку выше).
	const autoDepartmentId =
		watchedUsers?.length === 1 && !freeName.trim() && !watchedEquipment
			? (users.find(u => u.id === watchedUsers[0])?.departmentId ?? '')
			: null
	const prevAutoDeptRef = useRef<string | null>(null)
	useEffect(() => {
		if (autoDepartmentId === null) return
		const current = getValues('departmentId')
		if (current === '' || current === prevAutoDeptRef.current) {
			if (current !== autoDepartmentId) setValue('departmentId', autoDepartmentId)
			prevAutoDeptRef.current = autoDepartmentId
		}
	}, [autoDepartmentId, getValues, setValue])
	const departmentOptions = (departmentsData?.data ?? []).filter(
		d => !d.siteId || !watchedSiteId || d.siteId === watchedSiteId,
	)
	// Отдел привязан к площадке: ручной выбор отдела с площадкой подставляет и её.
	const applyDepartmentSite = (departmentId: string) => {
		const department = departmentOptions.find(d => d.id === departmentId)
		if (department?.siteId && department.siteId !== getValues('siteId')) {
			setValue('siteId', department.siteId)
		}
	}

	const showAutoSiteHint = Boolean(
		autoSiteId && watchedSiteId === autoSiteId && autoSiteId !== (license.siteId ?? ''),
	)

	// Живой расчёт мест для футера: сколько уйдёт и сколько останется;
	// превышение блокирует отправку (бэкенд всё равно откажет по лимиту).
	const holdersCount =
		(watchedUsers?.length ?? 0) +
		(freeName.trim() ? 1 : 0) +
		(watchedUsers?.length === 0 && !freeName.trim() && watchedEquipment ? 1 : 0)
	const neededSeats = holdersCount * Math.max(1, Number(watchedSeats) || 1)
	const freeSeats = license.totalSeats > 0 ? Math.max(0, license.totalSeats - license.usedSeats) : null
	const exceedsFreeSeats = freeSeats !== null && neededSeats > freeSeats

	const onSubmit = handleSubmit(async form => {
		const holders: ILicenseHolderInput[] = form.users.map(id => ({
			holderUserId: id,
			equipmentId: form.equipment?.id ?? undefined,
			departmentId: form.departmentId || undefined,
		}))
		const trimmedFreeName = freeName.trim()
		if (trimmedFreeName) {
			holders.push({ holderName: trimmedFreeName, equipmentId: form.equipment?.id ?? undefined, departmentId: form.departmentId || undefined })
		}
		if (holders.length === 0 && form.equipment) {
			holders.push({ equipmentId: form.equipment.id, departmentId: form.departmentId || undefined })
		}
		if (holders.length === 0) {
			toast.error('Укажите хотя бы одного: сотрудника, ФИО или устройство')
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
			toast.success('Лицензия выдана')
			onClose()
		} catch {
			// Ошибку уже показал apiSlice (например, не хватает свободных мест).
		}
	})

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
							<Typography variant='caption' component='p' sx={{ color: 'text.secondary' }}>
								Выдача мест сотруднику или устройству
							</Typography>
						</Box>
						<IconButton onClick={onClose} sx={{ color: 'text.secondary' }}>
							<XIcon sx={{ fontSize: 18 }} />
						</IconButton>
					</DialogTitle>

					<DialogContent
						dividers
						sx={{
							display: 'flex',
							flexDirection: 'column',
							gap: 2,
							px: { xs: 1.5, sm: 3 },
							py: { xs: 2, sm: 2 },
						}}
					>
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
								borderColor: `${LICENSE_ACCENT}63`,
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
									<Typography sx={{ fontSize: '0.875rem', fontWeight: 600 }}>
										{license.name}
									</Typography>
									<LicenseStatusBadge license={license} singleLine />
								</Box>
								<Typography variant='caption' sx={{ color: 'text.secondary' }}>
									{license.totalSeats > 0
										? `Свободно ${Math.max(0, license.totalSeats - license.usedSeats)} из ${license.totalSeats} мест`
										: 'Лимит мест не задан'}
								</Typography>
							</Box>
						</Box>
						<Field label='Пользователи (можно несколько)'>
							<Controller
								name='users'
								control={control}
								render={({ field }) => (
									<NotifierSelector options={users} value={field.value} onChange={field.onChange} />
								)}
							/>
						</Field>

						{showFreeName ? (
							<Field label='Свободное ФИО (без учётной записи)'>
								<TextField
									autoFocus
									fullWidth
									value={freeName}
									onChange={e => setFreeName(e.target.value)}
									placeholder='Иванов Иван Иванович'
									slotProps={{
										input: {
											endAdornment: (
												<IconButton
													size='small'
													title='Убрать поле'
													onClick={() => {
														setFreeName('')
														setShowFreeName(false)
													}}
												>
													<XIcon sx={{ fontSize: 16 }} />
												</IconButton>
											),
										},
									}}
								/>
							</Field>
						) : (
							<Button
								size='small'
								variant='text'
								startIcon={<PlusIcon sx={{ fontSize: 14 }} />}
								onClick={() => setShowFreeName(true)}
								sx={{
									textTransform: 'none',
									justifyContent: 'flex-start',
									px: 0.5,
									alignSelf: 'flex-start',
								}}
							>
								Свободное ФИО (без учётной записи)
							</Button>
						)}

						<Field label='Оборудование (привязка к устройству)'>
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
											return (
												<EquipmentOptionRow
													key={key}
													optionProps={rest}
													label={meta.label}
													details={meta.details}
												/>
											)
										}}
										renderInput={params => (
											<TextField
												{...params}
												placeholder='Необязательно: устройство, на котором установлена лицензия'
											/>
										)}
									/>
								)}
							/>
						</Field>

						<Box sx={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 2 }}>
							<Field label='Мест на каждого'>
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
							<Field label='Дата выдачи'>
								<Controller
									name='assignedAt'
									control={control}
									render={({ field }) => (
										<DatePicker
											value={field.value ? dayjs(field.value) : null}
											onChange={value =>
												field.onChange(
													value ? (value as dayjs.Dayjs).format('YYYY-MM-DD') : null,
												)
											}
											slots={{ textField: DateTextField }}
											slotProps={{ textField: { fullWidth: true } }}
										/>
									)}
								/>
							</Field>
						</Box>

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
										onChange={e => {
											field.onChange(e.target.value)
											applyDepartmentSite(e.target.value)
										}}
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

						<Field label='Площадка'>
							<SiteField name='siteId' />
							{showAutoSiteHint && (
								<Typography
									variant='caption'
									sx={{ color: 'text.secondary', display: 'block', mt: 0.5 }}
								>
									Подставлено автоматически
								</Typography>
							)}
						</Field>

						<Field label='Комментарий'>
							<Controller
								name='comment'
								control={control}
								render={({ field }) => (
									<TextField
										fullWidth
										multiline
										minRows={2}
										placeholder='Необязательно: например, основание выдачи или № заявки'
										{...field}
									/>
								)}
							/>
						</Field>
					</DialogContent>

					<DialogActions
						sx={{ justifyContent: 'space-between', bgcolor: 'grey.50', px: { xs: 1.5, sm: 2 }, py: 2 }}
					>
						{/* Живой расчёт мест (как в мокапе): сколько спишется и сколько
					    останется; превышение — красным и блокирует отправку. */}
						<Box
							sx={{
								display: 'flex',
								alignItems: 'center',
								gap: 0.75,
								color: exceedsFreeSeats ? 'error.main' : 'text.secondary',
								fontWeight: exceedsFreeSeats ? 600 : 400,
							}}
						>
							<InfoIcon sx={{ fontSize: 16, color: exceedsFreeSeats ? 'error.main' : 'info.main' }} />
							<Typography variant='body2'>
								{freeSeats === null
									? 'Лимит мест не задан — выдача не ограничена'
									: neededSeats === 0
										? `Свободно мест: ${freeSeats}`
										: exceedsFreeSeats
											? `Требуется ${neededSeats} из ${freeSeats} свободных мест`
											: `К списанию: ${neededSeats} ${pluralize(neededSeats, ['место', 'места', 'мест'])} · Останется: ${freeSeats - neededSeats}`}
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
							<Button
								type='submit'
								variant='contained'
								disabled={isLoading || exceedsFreeSeats}
								sx={{ textTransform: 'none', px: 3 }}
							>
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
