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
import { MonitorIcon, UserPlusIcon, XIcon } from 'lucide-mui'
import { toast } from 'react-toastify'

import { useGetRealmUsersQuery } from '@/features/user/usersApiSlice'
import { useGetAllEquipmentQuery, useGetAllEquipmentTypesQuery } from '@/features/equipment/equipmentApiSlice'
import type { IEquipment } from '@/features/equipment/types/equipment'
import { equipmentOptionMeta, filterEquipmentUnits } from '@/features/equipment/utils/equipmentOption'
import { EquipmentOptionRow } from '@/features/equipment/components/EquipmentOptionRow'
import type { ILicenseAssignment } from '../types/license'
import { useLinkLicenseHolderMutation } from '../licensesApiSlice'
import { licenseHolderLabel } from '../utils/licenseStatus'
import { filterUnitsForLicenseList } from '../utils/licenseEquipment'
import { Field } from './Field'

type RealmUser = { id: string; lastName: string; firstName: string; username: string }

const userLabel = (u: RealmUser) => {
	const full = `${u.lastName} ${u.firstName}`.trim()
	return full ? `${full} (${u.username})` : u.username
}

type Props = {
	licenseId: string
	assignment: ILicenseAssignment
	mode: 'user' | 'equipment'
	onClose: () => void
}

// Привязка свободной выдачи (импорт не разрешил держателя) к сотруднику или
// оборудованию. Ручные выдачи диалогом выдачи привязываются сразу и сюда не
// попадают: пункт меню виден только у свободных ФИО (см. LicenseAssignmentsTab).
export const LinkHolderDialog: FC<Props> = ({ licenseId, assignment, mode, onClose }) => {
	const theme = useTheme()
	const isMobile = useMediaQuery(theme.breakpoints.down('sm'))
	const [linkHolder, { isLoading }] = useLinkLicenseHolderMutation()
	const { data: usersData } = useGetRealmUsersQuery('all', { skip: mode !== 'user' })
	const { data: equipmentData } = useGetAllEquipmentQuery({ limit: 200 }, { skip: mode !== 'equipment' })
	const { data: equipmentTypesData } = useGetAllEquipmentTypesQuery(undefined, { skip: mode !== 'equipment' })

	const [selectedUser, setSelectedUser] = useState<RealmUser | null>(null)
	const [selectedEquipment, setSelectedEquipment] = useState<IEquipment | null>(null)
	const selected = mode === 'user' ? selectedUser : selectedEquipment

	const users = (usersData?.data ?? []) as RealmUser[]
	const equipment = filterUnitsForLicenseList(equipmentData?.data ?? [], equipmentTypesData?.data)

	const handleSubmit = async () => {
		if (!selected) return
		await linkHolder({
			id: licenseId,
			assignmentId: assignment.id,
			body: mode === 'user' ? { holderUserId: selectedUser!.id } : { equipmentId: selectedEquipment!.id },
		}).unwrap()
		toast.success('Уточнено, за кем закреплена')
		onClose()
	}

	return (
		<Dialog
			open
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
						{mode === 'user' ? 'Привязать к сотруднику' : 'Привязать к оборудованию'}
					</Typography>
					<Typography variant='caption' component='p' sx={{ color: 'text.secondary' }}>
						Сейчас: «{licenseHolderLabel(assignment)}»
					</Typography>
				</Box>
				<IconButton onClick={onClose} sx={{ color: 'text.secondary' }}>
					<XIcon sx={{ fontSize: 18 }} />
				</IconButton>
			</DialogTitle>

			<DialogContent dividers sx={{ display: 'flex', flexDirection: 'column', gap: 2, px: { xs: 1.5, sm: 3 }, py: 2 }}>
				{mode === 'user' ? (
					<Field label='Сотрудник'>
						<Autocomplete
							options={users}
							getOptionLabel={userLabel}
							getOptionKey={option => option.id}
							isOptionEqualToValue={(o, v) => o.id === v.id}
							value={selectedUser}
							onChange={(_e, value) => setSelectedUser(value)}
							noOptionsText='Нет пользователей'
							renderInput={params => <TextField {...params} placeholder='Выберите сотрудника' />}
						/>
					</Field>
				) : (
					<Field label='Оборудование'>
						<Autocomplete
							options={equipment}
							getOptionLabel={option => equipmentOptionMeta(option).label}
							getOptionKey={option => option.id}
							filterOptions={filterEquipmentUnits}
							isOptionEqualToValue={(o, v) => o.id === v.id}
							value={selectedEquipment}
							onChange={(_e, value) => setSelectedEquipment(value)}
							noOptionsText='Нет оборудования'
							renderOption={(props, option) => {
								const { key, ...rest } = props
								const meta = equipmentOptionMeta(option)
								return <EquipmentOptionRow key={key} optionProps={rest} label={meta.label} details={meta.details} />
							}}
							renderInput={params => <TextField {...params} placeholder='Выберите устройство' />}
						/>
					</Field>
				)}
			</DialogContent>

			<DialogActions sx={{ justifyContent: 'space-between', bgcolor: 'grey.50', px: { xs: 1.5, sm: 2 }, py: 2 }}>
				<Button type='button' onClick={onClose} variant='outlined' sx={{ textTransform: 'none', color: 'text.primary', borderColor: 'grey.300', backgroundColor: 'white' }}>
					Отмена
				</Button>
				<Button
					variant='contained'
					disabled={!selected || isLoading}
					onClick={handleSubmit}
					startIcon={mode === 'user' ? <UserPlusIcon sx={{ fontSize: 18 }} /> : <MonitorIcon sx={{ fontSize: 18 }} />}
					sx={{ textTransform: 'none', px: 3 }}
				>
					Привязать
				</Button>
			</DialogActions>
		</Dialog>
	)
}
