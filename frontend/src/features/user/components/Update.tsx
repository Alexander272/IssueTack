import { useEffect, useState, type FC } from 'react'
import {
	Dialog,
	DialogTitle,
	DialogContent,
	DialogActions,
	Button,
	TextField,
	MenuItem,
	IconButton,
	Typography,
	Select,
	Stack,
} from '@mui/material'
import { Controller, FormProvider, useFieldArray, useForm, useFormContext, useWatch } from 'react-hook-form'
import { toast } from 'react-toastify'
import { XIcon } from 'lucide-mui'

import type { IFetchError } from '@/app/types/error'
import type { IUserData, IUserDataDTO, IUserRealm } from '@/features/user/types/user'
import type { IRole } from '../types/role'
import { useGetRolesQuery } from '@/features/user/roleApiSlice'
import { useGetAllRealmsQuery } from '@/features/realms/realmsApiSlice'
import { useUpdateUserMutation, useSetUserDepartmentMutation } from '../usersApiSlice'
import { useGetAllDepartmentsQuery } from '@/features/departments/departmentsApiSlice'
import { departmentLabel } from '@/features/departments/utils/departmentLabel'
import { Fallback } from '@/components/Fallback/Fallback'
import { BoxFallback } from '@/components/Fallback/BoxFallback'

type Props = {
	user: IUserData
	onClose: () => void
}

export const UpdateModal: FC<Props> = ({ user, onClose }) => {
	const { data: roles, isFetching: isFetchingRoles } = useGetRolesQuery()
	const { data: realms, isFetching: isFetchingRealms } = useGetAllRealmsQuery()

	const methods = useForm<IUserDataDTO>({ defaultValues: { ...user, realms: [] } })
	const { control, handleSubmit, reset } = methods
	const { fields } = useFieldArray({ control, name: 'realms' })

	const [update, { isLoading }] = useUpdateUserMutation()
	const [setDepartment] = useSetUserDepartmentMutation()
	const { data: departmentsData } = useGetAllDepartmentsQuery()
	// Отдел привязан к площадке: пользователю с площадкой показываем отделы его
	// площадки и общие (без площадки); бэкенд это дублирует валидацией.
	const departmentOptions = (departmentsData?.data ?? []).filter(
		d => !d.siteId || !user.siteId || d.siteId === user.siteId,
	)
	const [departmentId, setDepartmentId] = useState(user.departmentId ?? '')

	useEffect(() => {
		if (realms?.data && user) {
			const userRealmsMap = new Map(user.realms?.map(r => [r.realmId, r]))

			const initialRealms = realms.data.map(realm => {
				const userBinding = userRealmsMap.get(realm.id)
				return {
					id: userBinding?.id || null,
					userId: user.id,
					realmId: realm.id,
					realm: realm,
					roleId: userBinding?.roleId || '00000000-0000-0000-0000-000000000000',
					role: userBinding?.role,
					isActive: userBinding?.isActive ?? true,
					createdAt: userBinding?.createdAt || '',
				}
			})

			reset({ ...user, realms: initialRealms })
		}
	}, [realms, user, reset])

	const saveHandler = handleSubmit(async form => {
		console.log('save user', form)
		const payload = {
			...form,
			realms: form.realms.filter(r => r.roleId || r.createdAt),
		}

		try {
			await update(payload).unwrap()
			if ((departmentId || null) !== (user.departmentId ?? null)) {
				await setDepartment({ id: user.id, departmentId: departmentId || null }).unwrap()
			}
			toast.success('Пользователь обновлен')
			onClose()
		} catch (error) {
			const fetchError = error as IFetchError
			toast.error(fetchError.data?.message, { autoClose: false })
		}
	})

	if (isFetchingRealms || isFetchingRoles) return <Fallback />

	return (
		<Dialog
			open={Boolean(user)}
			onClose={onClose}
			fullWidth
			maxWidth='sm'
			slotProps={{
				paper: {
					sx: {
						borderRadius: '16px',
						p: 1,
					},
				},
			}}
		>
			<DialogTitle sx={{ m: 0, p: 2, display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
				<Typography variant='h6' component='div' sx={{ fontWeight: 'bold' }}>
					Добавить пользователя
				</Typography>
				<IconButton size='large' onClick={onClose} sx={{ color: 'text.secondary' }}>
					<XIcon sx={{ fontSize: 20 }} />
				</IconButton>
			</DialogTitle>

			{isLoading && <BoxFallback />}

			{/* Body */}
			<DialogContent dividers sx={{ borderTop: '1px solid #f0f0f0', borderBottom: '1px solid #f0f0f0', py: 3 }}>
				<Stack direction={'row'} spacing={2} sx={{ mb: 2, width: '100%' }}>
					<Stack sx={{ width: '50%' }}>
						<Typography variant='caption' sx={{ fontWeight: 600, mb: 1, display: 'block' }}>
							Имя
						</Typography>
						<Controller
							control={control}
							name='firstName'
							disabled
							render={({ field }) => <TextField {...field} fullWidth />}
						/>
					</Stack>

					<Stack sx={{ width: '50%' }}>
						<Typography variant='caption' sx={{ fontWeight: 600, mb: 1, display: 'block' }}>
							Фамилия
						</Typography>
						<Controller
							control={control}
							name='lastName'
							disabled
							render={({ field }) => <TextField {...field} fullWidth />}
						/>
					</Stack>
				</Stack>

				<Stack direction={'row'} spacing={2} sx={{ mb: 2 }}>
					<Stack sx={{ width: '50%' }}>
						<Typography variant='caption' sx={{ fontWeight: 600, mb: 1, display: 'block' }}>
							Email
						</Typography>
						<Controller
							control={control}
							name='email'
							disabled
							render={({ field }) => <TextField {...field} fullWidth />}
						/>
					</Stack>

					<Stack sx={{ width: '50%' }}>
						<Typography variant='caption' sx={{ fontWeight: 600, mb: 1, display: 'block' }}>
							ID Mattermost
						</Typography>
						<Controller
							control={control}
							name='mattermostId'
							render={({ field }) => <TextField {...field} fullWidth />}
						/>
					</Stack>
				</Stack>

				<Stack direction={'row'} spacing={2} sx={{ mb: 2 }}>
					<Stack sx={{ width: '50%' }}>
						<Typography variant='caption' sx={{ fontWeight: 600, mb: 1, display: 'block' }}>
							Отдел
						</Typography>
						<Select
							value={departmentId}
							onChange={e => setDepartmentId(e.target.value)}
							fullWidth
							displayEmpty
						>
							<MenuItem value=''>
								<em>Не задан</em>
							</MenuItem>
							{departmentOptions.map(department => (
								<MenuItem key={department.id} value={department.id}>
									{departmentLabel(department)}
								</MenuItem>
							))}
						</Select>
					</Stack>
				</Stack>

				<FormProvider {...methods}>
					{fields.map((field, index) => (
						<RealmRow key={field.id} field={field} index={index} rolesData={roles?.data || []} />
					))}
				</FormProvider>
			</DialogContent>

			{/* Footer */}
			<DialogActions sx={{ p: 2, gap: 1 }}>
				<Button
					onClick={onClose}
					variant='outlined'
					sx={{ borderRadius: '8px', textTransform: 'none', color: 'text.primary', borderColor: '#ddd' }}
				>
					Отмена
				</Button>
				<Button
					onClick={saveHandler}
					variant='contained'
					sx={{ borderRadius: '8px', textTransform: 'none', px: 3 }}
				>
					Сохранить
				</Button>
			</DialogActions>
		</Dialog>
	)
}

type RealmRowProps = {
	field: IUserRealm
	index: number
	rolesData: IRole[]
}

const RealmRow: FC<RealmRowProps> = ({ field, index, rolesData }) => {
	const { control } = useFormContext()

	const roleId = useWatch({ control, name: `realms.${index}.roleId` })

	return (
		<Stack direction={'row'} spacing={2} sx={{ width: '100%', mb: 2 }}>
			<Stack sx={{ width: '25%' }}>
				<Typography variant='caption' sx={{ fontWeight: 600, mb: 1, display: 'block' }}>
					Область
				</Typography>
				<Typography sx={{ pt: '9px' }}>{field.realm?.name}</Typography>
			</Stack>

			<Stack sx={{ flex: 1 }}>
				<Typography variant='caption' sx={{ fontWeight: 600, mb: 1, display: 'block' }}>
					Роль
				</Typography>
				<Controller
					control={control}
					name={`realms.${index}.roleId`}
					render={({ field: selectField }) => (
						<Select {...selectField} fullWidth displayEmpty>
							<MenuItem value='00000000-0000-0000-0000-000000000000'>
								<em>Нет роли</em>
							</MenuItem>
							{rolesData.map(role => (
								<MenuItem key={role.id} value={role.id} disabled={!role.isEditable}>
									{role.name}
								</MenuItem>
							))}
						</Select>
					)}
				/>
			</Stack>

			{/* Статус показываем только если роль выбрана */}
			<Stack sx={{ flex: 1 }}>
				<Typography variant='caption' sx={{ fontWeight: 600, mb: 1, display: 'block' }}>
					Статус
				</Typography>
				<Controller
					control={control}
					name={`realms.${index}.isActive`}
					render={({ field: statusField }) => (
						<Select
							value={statusField.value ? 'active' : 'inactive'}
							onChange={e => statusField.onChange(e.target.value === 'active')}
							fullWidth
							disabled={!roleId}
						>
							<MenuItem value={'active'}>Активный</MenuItem>
							<MenuItem value={'inactive'}>Неактивный</MenuItem>
						</Select>
					)}
				/>
			</Stack>
		</Stack>
	)
}
