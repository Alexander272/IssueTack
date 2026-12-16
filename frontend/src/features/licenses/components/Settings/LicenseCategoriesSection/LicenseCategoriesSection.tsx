import { type FC, useMemo, useState } from 'react'
import {
	Box,
	Button,
	Dialog,
	DialogActions,
	DialogContent,
	DialogTitle,
	IconButton,
	Stack,
	Table,
	TableBody,
	TableCell,
	TableHead,
	TableRow,
	TextField,
	Typography,
} from '@mui/material'
import { PlusIcon, XIcon } from 'lucide-mui'
import { toast } from 'react-toastify'

import { ConfirmDialog } from '@/components/Dialogs/ConfirmDialog'
import { Loader } from '@/components/Fallback/Loader'
import { useGetAllGroupsQuery } from '@/features/groups/groupsApiSlice'
import { useGetRealmUsersQuery } from '@/features/user/usersApiSlice'
import type { ILicenseCategory, ILicenseCategoryAccess } from '../../../types/license'
import {
	useCreateLicenseCategoryMutation,
	useDeleteLicenseCategoryAccessMutation,
	useDeleteLicenseCategoryMutation,
	useGetLicenseCategoriesQuery,
	useGetLicenseCategoryAccessQuery,
	useSetLicenseCategoryAccessMutation,
	useUpdateLicenseCategoryMutation,
} from '../../../licensesApiSlice'
import { CategoryRow } from './CategoryRow'
import { GrantDialog } from './GrantDialog'
import { emptyDraft, userLabel, type GrantDraft } from './types'

const headCellSx = {
	fontSize: 11,
	fontWeight: 700,
	color: '#64748b',
	textTransform: 'uppercase',
} as const

/**
 * Единая секция «Категории и права доступа» (вариант Б): таблица категорий,
 * где у каждой строки видны выданные гранты и действия (добавить доступ,
 * переименовать, удалить). Категория без грантов открыта всем с license:read.
 * Мутации категорий/грантов гейтит бэкенд (supervisor).
 */
export const LicenseCategoriesSection: FC = () => {
	const { data, isLoading } = useGetLicenseCategoriesQuery()
	const { data: accessData } = useGetLicenseCategoryAccessQuery()
	const { data: usersData } = useGetRealmUsersQuery('all')
	const { data: groupsData } = useGetAllGroupsQuery()
	const [create, { isLoading: creating }] = useCreateLicenseCategoryMutation()
	const [update, { isLoading: updating }] = useUpdateLicenseCategoryMutation()
	const [removeCategory, { isLoading: deletingCategory }] = useDeleteLicenseCategoryMutation()
	const [setAccess] = useSetLicenseCategoryAccessMutation()
	const [deleteAccess, { isLoading: deletingGrant }] = useDeleteLicenseCategoryAccessMutation()

	const categories = useMemo(() => data?.data ?? [], [data])
	const grants = useMemo(() => accessData?.data ?? [], [accessData])
	// Только пользователи, синхронизированные из Keycloak (не mattermost/системные).
	const users = useMemo(() => (usersData?.data ?? []).filter(u => u.source === 'keycloak'), [usersData])
	const groups = useMemo(() => groupsData?.data ?? [], [groupsData])

	const [newName, setNewName] = useState('')
	const [editing, setEditing] = useState<ILicenseCategory | null>(null)
	const [editingName, setEditingName] = useState('')
	const [deleteTarget, setDeleteTarget] = useState<ILicenseCategory | null>(null)
	const [grantDraft, setGrantDraft] = useState<GrantDraft | null>(null)
	const [grantDelete, setGrantDelete] = useState<ILicenseCategoryAccess | null>(null)

	const grantsByCategory = useMemo(() => {
		const map = new Map<string, ILicenseCategoryAccess[]>()
		for (const g of grants) {
			const list = map.get(g.categoryId) ?? []
			list.push(g)
			map.set(g.categoryId, list)
		}
		return map
	}, [grants])

	const subjectLabel = (g: ILicenseCategoryAccess) => {
		if (g.subjectType === 'user') {
			const u = users.find(x => x.id === g.subjectId)
			return u ? userLabel(u) : g.subjectId
		}
		return groups.find(gr => gr.id === g.subjectId)?.name || g.subjectId
	}

	const subjectOptions = useMemo(() => {
		if (!grantDraft) return []
		if (grantDraft.subjectType === 'user') return users.map(u => ({ id: u.id, label: userLabel(u) }))
		return groups.map(g => ({ id: g.id, label: g.name }))
	}, [grantDraft, users, groups])

	const handleCreate = async () => {
		const name = newName.trim()
		if (!name) return
		try {
			await create({ name }).unwrap()
			setNewName('')
			toast.success('Категория добавлена')
		} catch {
			/* apiSlice */
		}
	}

	const handleRename = async () => {
		if (!editing) return
		const name = editingName.trim()
		if (!name) return
		try {
			await update({ id: editing.id, name }).unwrap()
			setEditing(null)
			toast.success('Категория переименована')
		} catch {
			/* apiSlice */
		}
	}

	const handleDeleteCategory = async () => {
		if (!deleteTarget) return
		try {
			await removeCategory(deleteTarget.id).unwrap()
			setDeleteTarget(null)
			toast.success('Категория удалена')
		} catch {
			/* apiSlice */
		}
	}

	const submitGrant = async () => {
		if (!grantDraft?.categoryId || !grantDraft.subjectId) {
			toast.error('Выберите категорию и получателя доступа')
			return
		}
		try {
			await setAccess({
				categoryId: grantDraft.categoryId,
				subjectType: grantDraft.subjectType,
				subjectId: grantDraft.subjectId,
				canRead: true,
				canWrite: grantDraft.level === 'write',
			}).unwrap()
			setGrantDraft(null)
			toast.success('Правило доступа сохранено')
		} catch {
			/* apiSlice */
		}
	}

	const toggleGrant = async (g: ILicenseCategoryAccess) => {
		try {
			await setAccess({
				categoryId: g.categoryId,
				subjectType: g.subjectType,
				subjectId: g.subjectId,
				canRead: true,
				canWrite: !g.canWrite,
			}).unwrap()
		} catch {
			/* apiSlice */
		}
	}

	const confirmDeleteGrant = async () => {
		if (!grantDelete) return
		try {
			await deleteAccess(grantDelete.id).unwrap()
			setGrantDelete(null)
			toast.success('Правило доступа удалено')
		} catch {
			/* apiSlice */
		}
	}

	if (isLoading) return <Loader />

	return (
		<Box
			sx={{
				bgcolor: '#fff',
				border: '1px solid #e5e7eb',
				borderRadius: '12px',
				boxShadow: '0 1px 2px 0 rgba(0,0,0,0.05)',
				overflow: 'hidden',
			}}
		>
			<Box
				sx={{
					px: 2.5,
					py: 2,
					borderBottom: '1px solid #e5e7eb',
					bgcolor: '#f9fafb',
					display: 'flex',
					justifyContent: 'space-between',
					gap: 2,
					flexWrap: 'wrap',
					alignItems: 'flex-start',
				}}
			>
				<Box>
					<Typography variant='subtitle2' sx={{ fontWeight: 600, color: '#374151' }}>
						Категории и права доступа
					</Typography>
					<Typography sx={{ color: '#6b7280', fontSize: 13 }}>
						Если правила не заданы, категория видна всем пользователям с правом чтения лицензий.
					</Typography>
				</Box>
				<Stack direction='row' spacing={1} sx={{ width: { xs: '100%', sm: 'auto' }, alignItems: 'center' }}>
					<TextField
						size='small'
						placeholder='Новая категория...'
						value={newName}
						onChange={e => setNewName(e.target.value)}
						onKeyDown={e => {
							if (e.key === 'Enter') {
								e.preventDefault()
								void handleCreate()
							}
						}}
						sx={{ minWidth: { xs: 0, sm: 260 }, flex: 1 }}
					/>
					<Button
						variant='outlined'
						onClick={handleCreate}
						disabled={creating || !newName.trim()}
						startIcon={<PlusIcon sx={{ fontSize: 16 }} />}
						sx={{ height: 40, textTransform: 'none', whiteSpace: 'nowrap' }}
					>
						Добавить
					</Button>
				</Stack>
			</Box>

			<Box sx={{ overflowX: 'auto' }}>
				<Table size='small'>
					<TableHead>
						<TableRow sx={{ bgcolor: '#f8fafc' }}>
							<TableCell sx={{ ...headCellSx, width: 240 }}>Категория</TableCell>
							<TableCell sx={headCellSx}>Права доступа</TableCell>
							<TableCell align='right' sx={{ ...headCellSx, width: 220 }}>
								Действия
							</TableCell>
						</TableRow>
					</TableHead>
					<TableBody>
						{categories.length === 0 ? (
							<TableRow>
								<TableCell colSpan={3} sx={{ py: 4, color: '#6b7280', textAlign: 'center' }}>
									Категорий пока нет. Добавьте первую категорию.
								</TableCell>
							</TableRow>
						) : (
							categories.map(cat => (
								<CategoryRow
									key={cat.id}
									category={cat}
									grants={grantsByCategory.get(cat.id) ?? []}
									subjectLabel={subjectLabel}
									onAddAccess={categoryId => setGrantDraft(emptyDraft(categoryId))}
									onEdit={c => {
										setEditing(c)
										setEditingName(c.name)
									}}
									onDelete={setDeleteTarget}
									onToggleGrant={g => void toggleGrant(g)}
									onDeleteGrant={setGrantDelete}
								/>
							))
						)}
					</TableBody>
				</Table>
			</Box>

			<GrantDialog
				open={!!grantDraft}
				draft={grantDraft}
				categories={categories}
				subjectOptions={subjectOptions}
				onClose={() => setGrantDraft(null)}
				onChange={setGrantDraft}
				onSubmit={() => void submitGrant()}
			/>

			<Dialog
				open={!!editing}
				onClose={() => setEditing(null)}
				maxWidth='xs'
				fullWidth
				slotProps={{ paper: { sx: { borderRadius: { xs: 0, sm: '16px' } } } }}
			>
				<DialogTitle
					component='div'
					sx={{ m: 0, px: { xs: 1.5, sm: 2 }, py: 2, display: 'flex', justifyContent: 'space-between', alignItems: 'flex-start' }}
				>
					<Box>
						<Typography variant='h6' sx={{ fontWeight: 'bold' }}>
							Переименовать категорию
						</Typography>
						<Typography variant='caption' component='p' sx={{ color: 'text.secondary' }}>
							Измените название категории лицензий
						</Typography>
					</Box>
					<IconButton onClick={() => setEditing(null)} sx={{ color: 'text.secondary' }}>
						<XIcon sx={{ fontSize: 18 }} />
					</IconButton>
				</DialogTitle>
				<DialogContent dividers sx={{ px: { xs: 1.5, sm: 3 }, py: 2.5 }}>
					<TextField
						autoFocus
						size='small'
						fullWidth
						label='Название'
						value={editingName}
						onChange={e => setEditingName(e.target.value)}
						onKeyDown={e => {
							if (e.key === 'Enter') {
								e.preventDefault()
								void handleRename()
							}
						}}
					/>
				</DialogContent>
				<DialogActions sx={{ bgcolor: 'grey.50', px: { xs: 1.5, sm: 2 }, py: 2 }}>
					<Button
						onClick={() => setEditing(null)}
						variant='outlined'
						sx={{ textTransform: 'none', color: 'text.primary', borderColor: 'grey.300' }}
					>
						Отмена
					</Button>
					<Button
						variant='contained'
						onClick={() => void handleRename()}
						disabled={updating || !editingName.trim()}
						sx={{ textTransform: 'none', px: 3 }}
					>
						Сохранить
					</Button>
				</DialogActions>
			</Dialog>

			<ConfirmDialog
				open={!!deleteTarget}
				title='Удалить категорию?'
				message={`Категория «${deleteTarget?.name ?? ''}» будет удалена. Лицензии этой категории останутся, но категория у них очистится.`}
				confirmLabel='Удалить'
				confirmColor='error'
				loading={deletingCategory}
				onCancel={() => setDeleteTarget(null)}
				onConfirm={() => void handleDeleteCategory()}
			/>

			<ConfirmDialog
				open={!!grantDelete}
				title='Удалить правило доступа?'
				message='Правило будет удалено. Если у категории не останется правил, она снова станет доступна всем с правом чтения лицензий.'
				confirmLabel='Удалить'
				confirmColor='error'
				loading={deletingGrant}
				onCancel={() => setGrantDelete(null)}
				onConfirm={() => void confirmDeleteGrant()}
			/>
		</Box>
	)
}
