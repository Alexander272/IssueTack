import { useMemo, useState, type FC } from 'react'
import {
	Box,
	Button,
	Checkbox,
	Dialog,
	DialogActions,
	DialogContent,
	DialogTitle,
	Divider,
	IconButton,
	InputAdornment,
	List,
	ListItemButton,
	ListItemIcon,
	ListItemText,
	Snackbar,
	Stack,
	TextField,
	Tooltip,
	Typography,
} from '@mui/material'
import { toast } from 'react-toastify'
import { SearchIcon, UserMinusIcon, XIcon } from 'lucide-mui'

import type { IFetchError } from '@/app/types/error'
import type { IUserData } from '@/features/user/types/user'
import type { IDepartment } from '../types/department'
import { useGetRealmUsersQuery, useSetUsersDepartmentMutation } from '@/features/user/usersApiSlice'

type DepartmentRef = Pick<IDepartment, 'id' | 'name' | 'siteId' | 'siteName' | 'abbreviation'>

type Props = {
	department: DepartmentRef
	onClose: () => void
}

const personLabel = (user: IUserData) =>
	user.firstName && user.lastName ? `${user.firstName} ${user.lastName}` : user.username

// DepartmentEmployeesDialog — сотрудники отдела в одном месте: текущие члены
// отдела (можно убрать) и кандидаты для массового назначения. Кандидаты с
// площадкой, не совпадающей с площадкой отдела, не предлагаются (бэкенд
// дополнительно валидирует и возвращает их в skipped).
export const DepartmentEmployeesDialog: FC<Props> = ({ department, onClose }) => {
	const [search, setSearch] = useState('')
	const [selected, setSelected] = useState<Set<string>>(new Set())
	// Последний убранный сотрудник — для отмены через снекбар.
	const [removedUser, setRemovedUser] = useState<IUserData | null>(null)

	const { data: usersData } = useGetRealmUsersQuery()
	const users = useMemo(() => usersData?.data ?? [], [usersData])

	const [setUsersDepartment, { isLoading }] = useSetUsersDepartmentMutation()

	const members = useMemo(() => users.filter(user => user.departmentId === department.id), [users, department.id])

	const candidates = useMemo(() => {
		const q = search.trim().toLowerCase()
		return users.filter(user => {
			if (user.departmentId === department.id) return false
			// Площадка отдела задана и площадка пользователя другая — предложить нельзя.
			if (department.siteId && user.siteId && user.siteId !== department.siteId) return false
			if (!q) return true
			return (
				personLabel(user).toLowerCase().includes(q) ||
				user.email?.toLowerCase().includes(q) ||
				user.username?.toLowerCase().includes(q)
			)
		})
	}, [users, department.id, department.siteId, search])

	const toggleUser = (id: string) => {
		setSelected(prev => {
			const next = new Set(prev)
			if (next.has(id)) next.delete(id)
			else next.add(id)
			return next
		})
	}

	const removeMember = async (user: IUserData) => {
		try {
			await setUsersDepartment({ userIds: [user.id], departmentId: null }).unwrap()
			setRemovedUser(user)
		} catch (error) {
			const fetchError = error as IFetchError
			toast.error(fetchError.data?.message, { autoClose: false })
		}
	}

	const undoRemove = async () => {
		if (!removedUser) return
		try {
			await setUsersDepartment({ userIds: [removedUser.id], departmentId: department.id }).unwrap()
		} catch (error) {
			const fetchError = error as IFetchError
			toast.error(fetchError.data?.message, { autoClose: false })
		} finally {
			setRemovedUser(null)
		}
	}

	const assignHandler = async () => {
		try {
			const result = await setUsersDepartment({
				userIds: [...selected],
				departmentId: department.id,
			}).unwrap()
			const data = result.data
			if (data.skipped.length > 0) {
				const nameById = new Map(users.map(u => [u.id, personLabel(u)]))
				const skippedNames = data.skipped.map(id => nameById.get(id) ?? id).join(', ')
				toast.warning(`Назначено: ${data.updated}. Пропущено (площадка не совпадает): ${skippedNames}`)
			} else {
				toast.success(`Назначено сотрудников в отдел: ${data.updated}`)
			}
			setSelected(new Set())
		} catch (error) {
			const fetchError = error as IFetchError
			toast.error(fetchError.data?.message, { autoClose: false })
		}
	}

	return (
		<>
			<Dialog
				open
				onClose={onClose}
				fullWidth
				maxWidth='md'
				slotProps={{ paper: { sx: { borderRadius: '16px', p: 1 } } }}
			>
				<DialogTitle
					sx={{ m: 0, p: 2, display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}
				>
					<Box>
						<Typography variant='h6' component='div' sx={{ fontWeight: 'bold' }}>
							Отдел «{department.name}»
						</Typography>
						<Typography variant='body2' color='text.secondary'>
							{department.siteName ? `Площадка: ${department.siteName}` : 'Без площадки'}
						</Typography>
					</Box>
					<IconButton size='large' onClick={onClose} sx={{ color: 'text.secondary' }}>
						<XIcon sx={{ fontSize: 20 }} />
					</IconButton>
				</DialogTitle>

				<DialogContent
					dividers
					sx={{ borderTop: '1px solid #f0f0f0', borderBottom: '1px solid #f0f0f0', py: 2 }}
				>
					<Stack
						direction={'row'}
						spacing={1}
						divider={<Divider flexItem orientation='vertical' />}
						sx={{ width: '100%' }}
					>
						<Stack sx={{ flexBasis: '50%' }}>
							<Typography variant='subtitle2' sx={{ fontWeight: 600, mb: 1 }}>
								Сотрудники отдела ({members.length})
							</Typography>
							{members.length === 0 ? (
								<Typography variant='body2' color='text.secondary' sx={{ mb: 2 }}>
									Пока никого нет
								</Typography>
							) : (
								<List dense disablePadding sx={{ maxHeight: 420, overflowY: 'auto' }}>
									{members.map(user => (
										<ListItemButton key={user.id} dense sx={{ cursor: 'default', pr: 1 }}>
											<ListItemText primary={personLabel(user)} secondary={user.email} />
											<Tooltip title='Убрать из отдела'>
												<IconButton
													size='small'
													edge='end'
													onClick={() => void removeMember(user)}
													disabled={isLoading}
													aria-label={`Убрать ${personLabel(user)} из отдела`}
													sx={{ ':hover': { svg: { color: '#dc2626' } } }}
												>
													<UserMinusIcon sx={{ fontSize: 18, color: '#9ca3af' }} />
												</IconButton>
											</Tooltip>
										</ListItemButton>
									))}
								</List>
							)}
						</Stack>

						<Stack sx={{ flexBasis: '50%', minHeight: 450 }}>
							<Typography variant='subtitle2' sx={{ fontWeight: 600, mb: 1 }}>
								Добавить сотрудников
							</Typography>
							<TextField
								placeholder='Поиск по имени или email…'
								size='small'
								value={search}
								onChange={e => setSearch(e.target.value)}
								slotProps={{
									input: {
										startAdornment: (
											<InputAdornment position='start'>
												<SearchIcon fontSize='small' />
											</InputAdornment>
										),
									},
								}}
								sx={{ mb: 1.5, background: '#fff' }}
								fullWidth
							/>
							<List
								dense
								sx={{
									maxHeight: 340,
									overflowY: 'auto',
									border: '1px solid #e2e8f0',
									borderRadius: '8px',
								}}
							>
								{candidates.map(user => (
									<ListItemButton key={user.id} onClick={() => toggleUser(user.id)} dense>
										<ListItemIcon>
											<Checkbox
												edge='start'
												checked={selected.has(user.id)}
												tabIndex={-1}
												disableRipple
											/>
										</ListItemIcon>
										<ListItemText
											primary={personLabel(user)}
											secondary={[
												user.email,
												user.departmentName ? `отдел: ${user.departmentName}` : null,
											]
												.filter(Boolean)
												.join(' · ')}
										/>
									</ListItemButton>
								))}
								{candidates.length === 0 && (
									<Typography
										variant='body2'
										color='text.secondary'
										sx={{ py: 3, textAlign: 'center' }}
									>
										Подходящих сотрудников нет
									</Typography>
								)}
							</List>
							<Typography variant='body2' color='text.secondary' sx={{ mt: 'auto' }}>
								Выбрано: {selected.size}
							</Typography>
						</Stack>
					</Stack>
				</DialogContent>

				<DialogActions sx={{ p: 2, gap: 1 }}>
					<Button
						onClick={onClose}
						variant='outlined'
						sx={{ borderRadius: '8px', textTransform: 'none', color: 'text.primary', borderColor: '#ddd' }}
					>
						Закрыть
					</Button>
					<Button
						onClick={() => void assignHandler()}
						variant='contained'
						disabled={selected.size === 0 || isLoading}
						sx={{ borderRadius: '8px', textTransform: 'none', px: 3 }}
					>
						Назначить ({selected.size})
					</Button>
				</DialogActions>
			</Dialog>

			<Snackbar
				open={removedUser !== null}
				autoHideDuration={6000}
				onClose={(_, reason) => {
					if (reason !== 'clickaway') setRemovedUser(null)
				}}
				message={removedUser ? `«${personLabel(removedUser)}» убран из отдела` : ''}
				action={
					<Button
						color='inherit'
						size='small'
						onClick={() => void undoRemove()}
						sx={{ textTransform: 'none' }}
					>
						Отменить
					</Button>
				}
			/>
		</>
	)
}
