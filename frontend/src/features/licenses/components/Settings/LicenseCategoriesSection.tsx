import { type FC, useState } from 'react'
import { Box, Button, IconButton, TextField, Typography } from '@mui/material'
import { CheckIcon, PencilIcon, PlusIcon, Trash2Icon, XIcon } from 'lucide-mui'
import { toast } from 'react-toastify'

import { ConfirmDialog } from '@/components/Dialogs/ConfirmDialog'
import { Loader } from '@/components/Fallback/Loader'
import type { ILicenseCategory } from '../../types/license'
import {
	useCreateLicenseCategoryMutation,
	useDeleteLicenseCategoryMutation,
	useGetLicenseCategoriesQuery,
	useUpdateLicenseCategoryMutation,
} from '../../licensesApiSlice'
import { DetailCard } from '../DetailCard'

/**
 * Секция «Категории» страницы настроек лицензий: справочник категорий по
 * назначению продукта (антивирус, офисные, CAD…). Ведёт только начальник
 * реалма — гейт проверяет бэкенд; страница настроек и так за шестерёнкой
 * менеджера. Удаление категории обнуляет ссылку у лицензий (FK SET NULL).
 */
export const LicenseCategoriesSection: FC = () => {
	const { data, isLoading } = useGetLicenseCategoriesQuery()
	const categories = data?.data ?? []
	const [createCategory] = useCreateLicenseCategoryMutation()
	const [updateCategory] = useUpdateLicenseCategoryMutation()
	const [deleteCategory] = useDeleteLicenseCategoryMutation()

	const [newName, setNewName] = useState('')
	const [editingId, setEditingId] = useState<string | null>(null)
	const [editName, setEditName] = useState('')
	const [deleteTarget, setDeleteTarget] = useState<ILicenseCategory | null>(null)

	const handleCreate = async () => {
		const name = newName.trim()
		if (!name) return
		try {
			await createCategory({ name }).unwrap()
			toast.success('Категория добавлена')
			setNewName('')
		} catch {
			// Ошибку уже показал apiSlice.
		}
	}

	const startEdit = (category: ILicenseCategory) => {
		setEditingId(category.id)
		setEditName(category.name)
	}

	const handleSaveEdit = async () => {
		const name = editName.trim()
		if (!editingId || !name) return
		try {
			await updateCategory({ id: editingId, name }).unwrap()
			toast.success('Категория обновлена')
			setEditingId(null)
		} catch {
			// Ошибку уже показал apiSlice.
		}
	}

	const handleDelete = async () => {
		if (!deleteTarget) return
		try {
			await deleteCategory(deleteTarget.id).unwrap()
			toast.success('Категория удалена')
		} catch {
			// Ошибку уже показал apiSlice.
		}
		setDeleteTarget(null)
	}

	return (
		<DetailCard title='Категории лицензий' divided>
			<Typography variant='body2' sx={{ color: '#6b7280', mb: 2 }}>
				Назначение продукта: антивирус, офисные, CAD и т.п. Категорию видно в карточке лицензии и можно выбрать
				фильтром в реестре. Ведёт справочник начальник реалма.
			</Typography>

			<Box sx={{ display: 'flex', gap: 1, flexWrap: 'wrap', mb: 2 }}>
				<TextField
					value={newName}
					onChange={e => setNewName(e.target.value)}
					placeholder='Новая категория, например «Антивирус»'
					size='small'
					sx={{ flex: 1, minWidth: 220 }}
					onKeyDown={e => {
						if (e.key === 'Enter') void handleCreate()
					}}
				/>
				<Button
					variant='contained'
					startIcon={<PlusIcon sx={{ fontSize: 16 }} />}
					disabled={!newName.trim()}
					onClick={() => void handleCreate()}
					sx={{ textTransform: 'none', height: 40 }}
				>
					Добавить
				</Button>
			</Box>

			{isLoading ? (
				<Box sx={{ py: 4, display: 'flex', justifyContent: 'center' }}>
					<Loader />
				</Box>
			) : categories.length === 0 ? (
				<Typography variant='body2' sx={{ color: '#6b7280' }}>
					Категорий пока нет — добавьте первую выше или укажите категорию в импорте лицензий.
				</Typography>
			) : (
				<Box>
					{categories.map(category => (
						<Box
							key={category.id}
							sx={{
								display: 'flex',
								alignItems: 'center',
								gap: 1,
								py: 0.75,
								borderBottom: '1px solid #f1f5f9',
								'&:last-child': { borderBottom: 'none' },
							}}
						>
							{editingId === category.id ? (
								<>
									<TextField
										value={editName}
										onChange={e => setEditName(e.target.value)}
										size='small'
										autoFocus
										sx={{ flex: 1, minWidth: 180 }}
										onKeyDown={e => {
											if (e.key === 'Enter') void handleSaveEdit()
										}}
									/>
									<IconButton size='small' onClick={() => void handleSaveEdit()} aria-label='Сохранить название'>
										<CheckIcon sx={{ fontSize: 18, color: '#16a34a' }} />
									</IconButton>
									<IconButton size='small' onClick={() => setEditingId(null)} aria-label='Отменить переименование'>
										<XIcon sx={{ fontSize: 18, color: '#9ca3af' }} />
									</IconButton>
								</>
							) : (
								<>
									<Typography sx={{ flexGrow: 1, fontSize: 14, color: '#111827' }}>{category.name}</Typography>
									<IconButton size='small' onClick={() => startEdit(category)} aria-label={`Переименовать ${category.name}`}>
										<PencilIcon sx={{ fontSize: 16, color: '#64748b' }} />
									</IconButton>
									<IconButton
										size='small'
										onClick={() => setDeleteTarget(category)}
										aria-label={`Удалить категорию ${category.name}`}
									>
										<Trash2Icon sx={{ fontSize: 16, color: '#dc2626' }} />
									</IconButton>
								</>
							)}
						</Box>
					))}
				</Box>
			)}

			<ConfirmDialog
				open={Boolean(deleteTarget)}
				title='Удаление категории'
				message={`Удалить категорию «${deleteTarget?.name ?? ''}»? Лицензии из неё останутся без категории.`}
				confirmLabel='Удалить'
				confirmColor='error'
				onConfirm={handleDelete}
				onCancel={() => setDeleteTarget(null)}
			/>
		</DetailCard>
	)
}
