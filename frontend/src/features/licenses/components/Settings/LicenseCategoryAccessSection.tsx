import { type FC, useMemo, useState } from 'react'
import {
	Autocomplete,
	Box,
	Button,
	Checkbox,
	FormControlLabel,
	MenuItem,
	TextField,
	Typography,
} from '@mui/material'
import { toast } from 'react-toastify'

import { ConfirmDialog } from '@/components/Dialogs/ConfirmDialog'
import { Loader } from '@/components/Fallback/Loader'
import { useGetAllGroupsQuery } from '@/features/groups/groupsApiSlice'
import { useGetRealmUsersQuery } from '@/features/user/usersApiSlice'
import type { IUserData } from '@/features/user/types/user'
import type { ILicenseCategoryAccess, ILicenseCategoryAccessDTO } from '../../types/license'
import {
	useDeleteLicenseCategoryAccessMutation,
	useGetLicenseCategoryAccessQuery,
	useGetLicenseCategoriesQuery,
	useSetLicenseCategoryAccessMutation,
} from '../../licensesApiSlice'
import { DetailCard } from '../DetailCard'

type SubjectType = ILicenseCategoryAccess['subjectType']

interface CategoryAccessForm {
	categoryId: string
	subjectType: SubjectType
	subjectId: string
	canRead: boolean
	canWrite: boolean
}

const EMPTY_FORM: CategoryAccessForm = {
	categoryId: '',
	subjectType: 'user',
	subjectId: '',
	canRead: false,
	canWrite: false,
}

// ФИО пользователя; при отсутствии имени — логин.
const userLabel = (user: Pick<IUserData, 'username' | 'firstName' | 'lastName'>): string => {
	const name = [user.firstName, user.lastName].filter(Boolean).join(' ').trim()
	return name || user.username
}

/**
 * Секция «Доступ по категориям» страницы настроек лицензий: для каждой
 * категории список грантов доступа (субъект — пользователь или группа) с
 * чекбоксами чтения/записи. Категория без грантов видна всем с license:read.
 * Гранты ведёт только начальник реалма — гейт проверяет бэкенд.
 */
export const LicenseCategoryAccessSection: FC = () => {
	const { data: categoriesData, isLoading: categoriesLoading } = useGetLicenseCategoriesQuery()
	const { data: accessData } = useGetLicenseCategoryAccessQuery()
	const { data: usersData } = useGetRealmUsersQuery('all')
	const { data: groupsData } = useGetAllGroupsQuery()
	const [setAccess] = useSetLicenseCategoryAccessMutation()
	const [deleteAccess] = useDeleteLicenseCategoryAccessMutation()

	const categories = useMemo(() => categoriesData?.data ?? [], [categoriesData])
	const grants = useMemo(() => accessData?.data ?? [], [accessData])
	const users = useMemo(() => usersData?.data ?? [], [usersData])
	const groups = useMemo(() => groupsData?.data ?? [], [groupsData])

	const [form, setForm] = useState<CategoryAccessForm>(EMPTY_FORM)
	const [deleteTarget, setDeleteTarget] = useState<ILicenseCategoryAccess | null>(null)

	const subjectOptions = useMemo(() => {
		if (form.subjectType === 'user') {
			return users.map(u => ({ id: u.id, label: userLabel(u) }))
		}
		return groups.map(g => ({ id: g.id, label: g.name }))
	}, [form.subjectType, users, groups])

	// Подпись субъекта гранта: ФИО пользователя или имя группы.
	const subjectLabel = (subjectType: SubjectType, subjectId: string): string => {
		if (subjectType === 'user') {
			const user = users.find(u => u.id === subjectId)
			return user ? userLabel(user) : subjectId
		}
		const group = groups.find(g => g.id === subjectId)
		return group ? group.name : subjectId
	}

	// Обновление гранта идемпотентным upsert: патч apply к текущим значениям.
	const updateGrantAccess = async (
		grant: ILicenseCategoryAccess,
		patch: Partial<Pick<ILicenseCategoryAccess, 'canRead' | 'canWrite'>>,
	) => {
		const dto: ILicenseCategoryAccessDTO = {
			categoryId: grant.categoryId,
			subjectType: grant.subjectType,
			subjectId: grant.subjectId,
			canRead: patch.canRead ?? grant.canRead,
			canWrite: patch.canWrite ?? grant.canWrite,
		}
		try {
			await setAccess(dto).unwrap()
		} catch {
			// Ошибку уже показал apiSlice.
		}
	}

	const handleFormSubmit = async () => {
		if (!form.categoryId) {
			toast.error('Выберите категорию')
			return
		}
		if (!form.subjectId) {
			toast.error('Выберите субъект')
			return
		}
		const dto: ILicenseCategoryAccessDTO = {
			categoryId: form.categoryId,
			subjectType: form.subjectType,
			subjectId: form.subjectId,
			canRead: form.canRead,
			canWrite: form.canWrite,
		}
		try {
			await setAccess(dto).unwrap()
			toast.success('Грант доступа сохранён')
			setForm(EMPTY_FORM)
		} catch {
			// Ошибку уже показал apiSlice.
		}
	}

	const handleDeleteGrant = async () => {
		if (!deleteTarget) return
		try {
			await deleteAccess(deleteTarget.id).unwrap()
			toast.success('Грант удалён')
		} catch {
			// Ошибку уже показал apiSlice.
		}
		setDeleteTarget(null)
	}

	if (categoriesLoading) {
		return (
			<DetailCard title='Доступ по категориям'>
				<Box sx={{ py: 4, display: 'flex', justifyContent: 'center' }}>
					<Loader />
				</Box>
			</DetailCard>
		)
	}

return (
	<DetailCard title='Доступ по категориям' divided>
		<Typography variant='body2' sx={{ color: '#6b7280', mb: 2 }}>
			Грант задаёт, какие акторы (пользователь или группа) могут читать и писать лицензии категории.
			Категория без грантов видна всем с правом чтения.
		</Typography>

		<Box sx={{ mb: 2 }}>
			<Box sx={{ display: 'flex', gap: 1, flexWrap: 'wrap', alignItems: 'center' }}>
				<Autocomplete
					size='small'
					options={categories}
					getOptionLabel={o => o.name}
					getOptionKey={o => o.id}
					value={form.categoryId ? (categories.find(c => c.id === form.categoryId) ?? null) : null}
					onChange={(_e, val) => setForm(f => ({ ...f, categoryId: val?.id ?? '' }))}
					renderInput={params => <TextField {...params} label='Категория' placeholder='Выберите категорию' />}
					sx={{ flex: 1, minWidth: 200 }}
				/>
				<TextField
					select
					label='Тип субъекта'
					size='small'
					value={form.subjectType}
					onChange={e => {
						const subjectType = e.target.value as SubjectType
						setForm(f => ({ ...f, subjectType, subjectId: '' }))
					}}
					sx={{ minWidth: 150 }}
				>
					<MenuItem value='user'>Пользователь</MenuItem>
					<MenuItem value='group'>Группа</MenuItem>
				</TextField>
				<TextField
					select
					label='Субъект'
					size='small'
					value={form.subjectId}
					onChange={e => setForm(f => ({ ...f, subjectId: e.target.value }))}
					disabled={subjectOptions.length === 0}
					sx={{ minWidth: 200 }}
				>
					{subjectOptions.map(option => (
						<MenuItem key={option.id} value={option.id}>
							{option.label}
						</MenuItem>
					))}
				</TextField>
				<FormControlLabel
					control={
						<Checkbox
							size='small'
							checked={form.canRead}
							onChange={e => setForm(f => ({ ...f, canRead: e.target.checked }))}
						/>
					}
					label='Чтение'
				/>
				<FormControlLabel
					control={
						<Checkbox
							size='small'
							checked={form.canWrite}
							onChange={e => setForm(f => ({ ...f, canWrite: e.target.checked }))}
						/>
					}
					label='Запись'
				/>
				<Button
					variant='contained'
					onClick={() => void handleFormSubmit()}
					sx={{ textTransform: 'none', height: 40, alignSelf: 'center' }}
				>
					Сохранить
				</Button>
			</Box>
		</Box>

		{categories.map(category => {
			const categoryGrants = grants.filter(g => g.categoryId === category.id)
			return (
				<Box key={category.id} sx={{ mb: 2 }}>
					<Typography sx={{ fontSize: 14, fontWeight: 600, color: '#111827' }}>{category.name}</Typography>
					{categoryGrants.length === 0 ? (
						<Typography variant='caption' sx={{ color: '#6b7280' }}>
							Без грантов
						</Typography>
					) : (
						categoryGrants.map(grant => (
							<Box key={grant.id} sx={{ display: 'flex', alignItems: 'center', gap: 1, py: 0.5 }}>
								<Typography sx={{ flexGrow: 1, fontSize: 13, color: '#111827' }}>
									{subjectLabel(grant.subjectType, grant.subjectId)}
								</Typography>
								<FormControlLabel
									control={
										<Checkbox
											size='small'
											checked={grant.canRead}
											onChange={e => void updateGrantAccess(grant, { canRead: e.target.checked })}
										/>
									}
									label='Чтение'
								/>
								<FormControlLabel
									control={
										<Checkbox
											size='small'
											checked={grant.canWrite}
											onChange={e => void updateGrantAccess(grant, { canWrite: e.target.checked })}
										/>
									}
									label='Запись'
								/>
								<Button
									size='small'
									onClick={() => setDeleteTarget(grant)}
									sx={{ textTransform: 'none', color: '#dc2626' }}
								>
									Удалить
								</Button>
							</Box>
						))
					)}
				</Box>
			)
		})}

		<ConfirmDialog
			open={Boolean(deleteTarget)}
			title='Удаление гранта'
			message={`Удалить грант «${deleteTarget ? subjectLabel(deleteTarget.subjectType, deleteTarget.subjectId) : ''}»?`}
			confirmLabel='Удалить'
			confirmColor='error'
			onConfirm={() => void handleDeleteGrant()}
			onCancel={() => setDeleteTarget(null)}
		/>
	</DetailCard>
)
}
