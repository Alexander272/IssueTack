import { useState, type FC } from 'react'
import {
	Box,
	Button,
	IconButton,
	Paper,
	Stack,
	Table,
	TableBody,
	TableCell,
	TableContainer,
	TableHead,
	TableRow,
	Tooltip,
	Typography,
} from '@mui/material'
import { PencilIcon, PlusIcon, UploadIcon, UsersIcon } from 'lucide-mui'

import type { IDepartment, IDepartmentDTO } from '../types/department'
import { useGetAllDepartmentsQuery } from '../departmentsApiSlice'
import { DepartmentDialog } from '../components/DepartmentDialog'
import { DepartmentEmployeesDialog } from '../components/DepartmentEmployeesDialog'
import { DepartmentImportDialog } from '../components/DepartmentImportDialog'
import { useGetRealmUsersQuery } from '@/features/user/usersApiSlice'

const thStyle = { py: 2, px: 4, color: 'text.secondary', fontSize: '0.875rem' }

export const DepartmentsView: FC = () => {
	const { data } = useGetAllDepartmentsQuery()
	const departments = data?.data ?? []

	const { data: usersData } = useGetRealmUsersQuery()
	const usersByDepartment = new Map<string, number>()
	for (const user of usersData?.data ?? []) {
		if (user.departmentId)
			usersByDepartment.set(user.departmentId, (usersByDepartment.get(user.departmentId) ?? 0) + 1)
	}

	const [editDepartment, setEditDepartment] = useState<IDepartmentDTO | null>(null)
	const [dialogOpen, setDialogOpen] = useState(false)
	const [employeesDepartment, setEmployeesDepartment] = useState<IDepartment | null>(null)
	const [importOpen, setImportOpen] = useState(false)

	const openCreate = () => {
		setEditDepartment(null)
		setDialogOpen(true)
	}

	const openEdit = (department: IDepartment) => {
		setEditDepartment({
			id: department.id,
			siteId: department.siteId,
			name: department.name,
			abbreviation: department.abbreviation,
		})
		setDialogOpen(true)
	}

	const closeDialog = () => {
		setEditDepartment(null)
		setDialogOpen(false)
	}

	return (
		<Box sx={{ flexGrow: 1, overflow: 'auto', p: 3 }}>
			<Box
				sx={{
					display: 'flex',
					flexDirection: { xs: 'column', sm: 'row' },
					justifyContent: 'space-between',
					alignItems: { xs: 'flex-start', sm: 'center' },
					gap: { xs: 2, sm: 0 },
					mb: 4,
				}}
			>
				<Box>
					<Typography variant='h5' sx={{ fontWeight: 'bold', color: '#1f2937' }}>
						Отделы
					</Typography>
					<Typography variant='body2' sx={{ color: '#6b7280', display: { xs: 'none', sm: 'block' } }}>
						Управление отделами организаций-заказчиков
					</Typography>
				</Box>
				<Stack direction='row' spacing={1}>
					<Button
						variant='outlined'
						sx={{ borderRadius: '8px', textTransform: 'none', fontWeight: 500, gap: 1 }}
						onClick={() => setImportOpen(true)}
					>
						<UploadIcon sx={{ color: 'primary.main', fontSize: 16 }} />
						Импорт
					</Button>
					<Button
						variant='outlined'
						sx={{ borderRadius: '8px', textTransform: 'none', fontWeight: 500, gap: 1 }}
						onClick={openCreate}
					>
						<PlusIcon sx={{ color: 'primary.main', fontSize: 16 }} />
						Добавить отдел
					</Button>
				</Stack>
			</Box>

			{departments.length === 0 ? (
				<Box sx={{ textAlign: 'center', py: 6, color: '#6b7280' }}>
					<Typography>Отделы не найдены</Typography>
				</Box>
			) : (
				<TableContainer
					component={Paper}
					elevation={0}
					sx={{
						borderRadius: 3,
						border: '1px solid',
						borderColor: 'divider',
						overflow: 'hidden',
						overflowX: 'auto',
					}}
				>
					<Table sx={{ minWidth: 760 }}>
						<TableHead>
							<TableRow sx={{ borderBottom: '1px solid #f3f4f6' }}>
								<TableCell sx={thStyle}>Название</TableCell>
								<TableCell sx={thStyle}>Площадка</TableCell>
								<TableCell sx={thStyle}>Сотрудников</TableCell>
								<TableCell align='right' sx={{ p: 0, width: 120 }}></TableCell>
							</TableRow>
						</TableHead>
						<TableBody sx={{ '& tr:not(:last-child)': { borderBottom: '1px solid #f3f4f6' } }}>
							{departments.map(department => (
								<TableRow key={department.id} hover sx={{ '&:hover': { bgcolor: '#fafafa' } }}>
									<TableCell sx={{ py: 1.5, px: 4 }}>
										<Typography sx={{ fontWeight: 600, color: '#111827', fontSize: '0.875rem' }}>
											{department.name}
											{department.abbreviation && (
												<Typography sx={{ fontSize: '0.75rem', color: '#9ca3af' }}>{department.abbreviation}</Typography>
											)}
										</Typography>
									</TableCell>
									<TableCell sx={{ py: 2, px: 4 }}>
										<Typography sx={{ fontSize: '0.875rem', color: '#6b7280' }}>
											{department.siteName || '—'}
										</Typography>
									</TableCell>
									<TableCell sx={{ py: 2, px: 4, color: '#111827', fontSize: '0.875rem' }}>
										{usersByDepartment.get(department.id) ?? 0}
									</TableCell>
									<TableCell align='center' sx={{ p: 0, pr: 1 }}>
										<Stack direction='row' sx={{ justifyContent: 'flex-end' }}>
											<Tooltip title='Сотрудники отдела'>
												<IconButton
													onClick={() => setEmployeesDepartment(department)}
													size='large'
													sx={{ ':hover': { svg: { color: '#3b82f6' } } }}
												>
													<UsersIcon sx={{ fontSize: 18, color: '#9ca3af' }} />
												</IconButton>
											</Tooltip>
											<Tooltip title='Редактировать'>
												<IconButton
													onClick={() => openEdit(department)}
													size='large'
													sx={{ ':hover': { svg: { color: '#3b82f6' } } }}
												>
													<PencilIcon sx={{ fontSize: 18, color: '#9ca3af' }} />
												</IconButton>
											</Tooltip>
										</Stack>
									</TableCell>
								</TableRow>
							))}
						</TableBody>
					</Table>
				</TableContainer>
			)}

			{dialogOpen && (
				<DepartmentDialog
					department={editDepartment}
					open={dialogOpen}
					onClose={closeDialog}
					onCreated={department => setEmployeesDepartment({ ...department, createdAt: '', updatedAt: '' })}
				/>
			)}

			<DepartmentImportDialog open={importOpen} onClose={() => setImportOpen(false)} />

			{employeesDepartment && (
				<DepartmentEmployeesDialog
					department={employeesDepartment}
					onClose={() => setEmployeesDepartment(null)}
				/>
			)}
		</Box>
	)
}
