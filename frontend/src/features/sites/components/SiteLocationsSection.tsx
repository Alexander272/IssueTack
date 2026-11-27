import { type FC, useMemo, useRef, useState } from 'react'
import { Box, Button, IconButton, TextField, Tooltip, Typography } from '@mui/material'
import { ArchiveIcon, ArchiveRestoreIcon, CheckIcon, PencilIcon, SearchIcon, Trash2Icon, XIcon } from 'lucide-mui'

import type { ISiteLocation } from '../types/site'
import {
	useArchiveSiteLocationMutation,
	useCreateSiteLocationMutation,
	useDeleteSiteLocationMutation,
	useGetSiteLocationsQuery,
	useUpdateSiteLocationMutation,
} from '../sitesApiSlice'
import { ConfirmDialog } from '@/components/Dialogs/ConfirmDialog'

type Props = {
	siteId: string
	disabled?: boolean
}

const EMPTY_LOCATIONS: ISiteLocation[] = []

// Расположения площадки — единственное место, где они создаются, переименовываются
// и удаляются. Формы оборудования только выбирают готовые записи из селекта.
// Ошибки бэкенда (в том числе EQ025 при удалении используемого расположения)
// показывает onQueryStarted мутации; состояние здесь остаётся неизменным, чтобы
// пользователь мог поправить значение или отменить действие.
export const SiteLocationsSection: FC<Props> = ({ siteId, disabled = false }) => {
	const { data } = useGetSiteLocationsQuery(siteId, { skip: !siteId })
	const locations = data?.data ?? EMPTY_LOCATIONS

	const [newName, setNewName] = useState('')
	const [search, setSearch] = useState('')
	const [editingId, setEditingId] = useState<string | null>(null)
	const [editingName, setEditingName] = useState('')
	const [archiveTarget, setArchiveTarget] = useState<ISiteLocation | null>(null)
	const [deleteTarget, setDeleteTarget] = useState<ISiteLocation | null>(null)
	const [isBatchAdding, setIsBatchAdding] = useState(false)
	// Защита от двойного коммита: blur и Enter/click могут сработать вместе.
	const committingRef = useRef(false)

	const [create, { isLoading: isCreating }] = useCreateSiteLocationMutation()
	const [update, { isLoading: isUpdating }] = useUpdateSiteLocationMutation()
	const [archiveLocation, { isLoading: isArchiving }] = useArchiveSiteLocationMutation()
	const [remove, { isLoading: isDeleting }] = useDeleteSiteLocationMutation()

	const busy = isCreating || isUpdating || isDeleting || isArchiving || isBatchAdding || disabled

	const { activeLocations, archivedLocations } = useMemo(() => {
		const q = locations.length > 6 ? search.trim().toLowerCase() : ''
		const sorted = [...locations].sort((a, b) => a.name.localeCompare(b.name, 'ru'))
		const filtered = q ? sorted.filter(location => location.name.toLowerCase().includes(q)) : sorted
		return {
			activeLocations: filtered.filter(location => !location.isArchived),
			archivedLocations: filtered.filter(location => location.isArchived),
		}
	}, [locations, search])

	const addNames = async (raw: string) => {
		const names = raw
			.split(/\r?\n/)
			.map(name => name.trim())
			.filter(Boolean)
		if (!names.length || busy) return

		const existing = new Set(locations.map(location => location.name.toLowerCase()))
		const unique = names.filter(name => {
			const key = name.toLowerCase()
			if (existing.has(key)) return false
			existing.add(key)
			return true
		})
		if (!unique.length) {
			setNewName('')
			return
		}

		setIsBatchAdding(true)
		try {
			for (const name of unique) {
				await create({ siteId, body: { name } }).unwrap()
			}
			setNewName('')
		} catch {
			// Тост с текстом ошибки уже показан в sitesApiSlice; уже созданные
			// расположения сохраняются, оставшиеся можно добавить повторно.
		} finally {
			setIsBatchAdding(false)
		}
	}

	const handleCreate = async () => {
		await addNames(newName)
	}

	const startEdit = (location: ISiteLocation) => {
		setEditingId(location.id)
		setEditingName(location.name)
		committingRef.current = false
	}

	const handleUpdate = async () => {
		const name = editingName.trim()
		const original = locations.find(location => location.id === editingId)
		if (!editingId || busy || committingRef.current) return
		if (!name || name === original?.name) {
			setEditingId(null)
			return
		}
		committingRef.current = true
		try {
			await update({ siteId, locationId: editingId, body: { name } }).unwrap()
			setEditingId(null)
		} catch {
			// Тост с текстом ошибки уже показан в sitesApiSlice.
		} finally {
			committingRef.current = false
		}
	}

	const cancelEdit = () => {
		setEditingId(null)
		committingRef.current = false
	}

	const handleArchive = async (location: ISiteLocation) => {
		if (busy) return
		try {
			await archiveLocation({ siteId, locationId: location.id, isArchived: !location.isArchived }).unwrap()
		} catch {
			// Тост с текстом ошибки уже показан в sitesApiSlice.
		}
	}

	const confirmArchive = async () => {
		if (!archiveTarget) return
		try {
			await archiveLocation({ siteId, locationId: archiveTarget.id, isArchived: true }).unwrap()
			setArchiveTarget(null)
		} catch {
			// При конфликте (в расположении есть оборудование) диалог остаётся открытым —
			// пользователь видит причину и может отменить архивацию.
		}
	}

	const handleDelete = async () => {
		if (!deleteTarget) return
		try {
			await remove({ siteId, locationId: deleteTarget.id }).unwrap()
			setDeleteTarget(null)
		} catch {
			// При конфликте (расположение используется) диалог остаётся открытым —
			// пользователь видит причину и может отменить удаление.
		}
	}

	const renderLocationRow = (location: ISiteLocation) => {
		const isEditing = editingId === location.id
		return (
			<Box
				key={location.id}
				sx={{
					display: 'flex',
					alignItems: 'center',
					gap: 1,
					minHeight: 44,
					px: 0.5,
					borderBottom: '1px solid #f3f4f6',
					'&:last-of-type': { borderBottom: 0 },
					opacity: location.isArchived ? 0.72 : 1,
				}}
			>
				{isEditing ? (
					<>
						<TextField
							size='small'
							fullWidth
							autoFocus
							value={editingName}
							disabled={busy}
							onChange={event => setEditingName(event.target.value)}
							onBlur={() => void handleUpdate()}
							onKeyDown={event => {
								if (event.key === 'Enter') {
									event.preventDefault()
									void handleUpdate()
								}
								if (event.key === 'Escape') {
									event.preventDefault()
									cancelEdit()
								}
							}}
						/>
						<Tooltip title='Сохранить'>
							<span>
								<IconButton
									type='button'
									size='small'
									disabled={busy || !editingName.trim()}
									onMouseDown={event => event.preventDefault()}
									onClick={() => void handleUpdate()}
								>
									<CheckIcon sx={{ fontSize: 18, color: '#16a34a' }} />
								</IconButton>
							</span>
						</Tooltip>
						<Tooltip title='Отмена'>
							<IconButton
								type='button'
								size='small'
								onMouseDown={event => event.preventDefault()}
								onClick={cancelEdit}
							>
								<XIcon sx={{ fontSize: 18, color: '#9ca3af' }} />
							</IconButton>
						</Tooltip>
					</>
				) : (
					<>
						<Typography
							sx={{
								flex: 1,
								minWidth: 0,
								fontSize: '0.875rem',
								color: location.isArchived ? '#6b7280' : 'text.primary',
								overflow: 'hidden',
								textOverflow: 'ellipsis',
								whiteSpace: 'nowrap',
							}}
						>
							{location.name}
							{location.isArchived ? (
								<Typography component='span' sx={{ ml: 1, fontSize: '0.75rem', color: '#9ca3af' }}>
									В архиве
								</Typography>
							) : null}
						</Typography>
						{!location.isArchived && (
							<Tooltip title='Переименовать'>
								<span>
									<IconButton type='button' size='small' disabled={busy} onClick={() => startEdit(location)}>
										<PencilIcon sx={{ fontSize: 16, color: '#9ca3af' }} />
									</IconButton>
								</span>
							</Tooltip>
						)}
						<Tooltip title={location.isArchived ? 'Восстановить' : 'В архив'}>
							<span>
								<IconButton
									type='button'
									size='small'
									disabled={busy}
									onClick={() => (location.isArchived ? void handleArchive(location) : setArchiveTarget(location))}
								>
									{location.isArchived ? (
										<ArchiveRestoreIcon sx={{ fontSize: 16, color: '#9ca3af' }} />
									) : (
										<ArchiveIcon sx={{ fontSize: 16, color: '#9ca3af' }} />
									)}
								</IconButton>
							</span>
						</Tooltip>
						<Tooltip title='Удалить'>
							<span>
								<IconButton type='button' size='small' disabled={busy} onClick={() => setDeleteTarget(location)}>
									<Trash2Icon sx={{ fontSize: 16, color: '#9ca3af' }} />
								</IconButton>
							</span>
						</Tooltip>
					</>
				)}
			</Box>
		)
	}

	return (
		<Box sx={{ mt: 1, border: '1px solid #e5e7eb', borderRadius: '10px', p: 2 }}>
			<Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'baseline', gap: 1 }}>
				<Typography variant='subtitle2' sx={{ fontWeight: 600, color: 'text.primary' }}>
					Расположения ({locations.filter(location => !location.isArchived).length})
				</Typography>
			</Box>
			<Typography variant='caption' sx={{ display: 'block', color: '#6b7280', mt: 0.25, mb: 1.5 }}>
				Комнаты, стеллажи и склады. В оборудовании их только выбирают.
			</Typography>

			<Box sx={{ display: 'flex', gap: 1, mb: 1 }}>
				<TextField
					size='small'
					fullWidth
					placeholder='Новое расположение'
					value={newName}
					disabled={busy}
					onChange={event => setNewName(event.target.value)}
					onPaste={event => {
						const text = event.clipboardData.getData('text')
						if (!/\n/.test(text.trim())) return
						event.preventDefault()
						void addNames(text)
					}}
					onKeyDown={event => {
						if (event.key === 'Enter') {
							event.preventDefault()
							void handleCreate()
						}
					}}
				/>
				<Button
					type='button'
					variant='contained'
					disableElevation
					disabled={busy || !newName.trim()}
					onClick={() => void handleCreate()}
					sx={{ textTransform: 'none', whiteSpace: 'nowrap', px: 2 }}
				>
					Добавить
				</Button>
			</Box>

			{locations.length > 6 && (
				<TextField
					size='small'
					fullWidth
					placeholder='Поиск по расположениям'
					value={search}
					onChange={event => setSearch(event.target.value)}
					slotProps={{
						input: {
							startAdornment: <SearchIcon sx={{ fontSize: 16, color: '#9ca3af', mr: 1 }} />,
						},
					}}
					sx={{ mb: 1 }}
				/>
			)}

			<Box sx={{ maxHeight: 236, overflowY: 'auto', borderTop: '1px solid #e5e7eb' }}>
				{activeLocations.length === 0 && archivedLocations.length === 0 ? (
					<Typography variant='body2' sx={{ color: '#6b7280', py: 2, textAlign: 'center' }}>
						{locations.length ? 'Ничего не найдено' : 'Пока нет расположений. Добавьте первое выше.'}
					</Typography>
				) : (
					<>
						{activeLocations.map(renderLocationRow)}
						{archivedLocations.length > 0 && (
							<>
								<Typography
									variant='caption'
									sx={{ display: 'block', px: 0.5, pt: 1.5, pb: 0.5, color: '#9ca3af', fontWeight: 600 }}
								>
									В архиве
								</Typography>
								{archivedLocations.map(renderLocationRow)}
							</>
						)}
					</>
				)}
			</Box>

			<Typography variant='caption' sx={{ display: 'block', color: '#9ca3af', mt: 1 }}>
				Можно вставить несколько строк сразу — каждая станет отдельным расположением.
			</Typography>

			<ConfirmDialog
				open={Boolean(archiveTarget)}
				title='Архивация расположения'
				message={`Переместить расположение «${archiveTarget?.name ?? ''}» в архив? Оно перестанет отображаться в выборе места, но останется в истории. Если в нём сейчас находится оборудование, архивация будет запрещена.`}
				confirmLabel='В архив'
				confirmColor='primary'
				onConfirm={confirmArchive}
				onCancel={() => setArchiveTarget(null)}
				loading={isArchiving}
				loadingLabel='Архивация...'
			/>

			<ConfirmDialog
				open={Boolean(deleteTarget)}
				title='Удаление расположения'
				message={`Удалить расположение «${deleteTarget?.name ?? ''}»? Если оно указано у оборудования, в выдачах или актах, удаление будет отказано — в этом случае его можно архивировать.`}
				confirmLabel='Удалить'
				confirmColor='error'
				onConfirm={handleDelete}
				onCancel={() => setDeleteTarget(null)}
				loading={isDeleting}
			/>
		</Box>
	)
}
