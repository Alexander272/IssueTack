import { useCallback, useRef, useState, type ChangeEvent, type FC } from 'react'
import { Box, Button, IconButton, Stack, Typography } from '@mui/material'
import { Paperclip, Trash2, Upload } from 'lucide-mui'

import type { IEquipment } from '../../types/equipment'
import type { IAttachment } from '@/features/tasks/types/task'
import {
	useDeleteEquipmentAttachmentMutation,
	useGetEquipmentAttachmentsQuery,
	useLazyGetEquipmentAttachmentContentQuery,
	useUploadEquipmentAttachmentMutation,
} from '../../equipmentApiSlice'
import { softButtonSx } from './consts'

const formatSize = (bytes: number): string => {
	if (!bytes) return '0 Б'
	const units = ['Б', 'КБ', 'МБ', 'ГБ']
	const i = Math.min(Math.floor(Math.log(bytes) / Math.log(1024)), units.length - 1)
	return `${(bytes / 1024 ** i).toFixed(i === 0 ? 0 : 1)} ${units[i]}`
}

type Props = {
	unit: IEquipment
}

// Вкладка «Вложения» карточки единицы: фото, документы, гарантийные сканы.
// Права проверяет бэкенд (equipment:read/write/delete в реалме единицы);
// здесь только показываем действия — серверная ошибка уходит в toast слайса.
export const EquipmentAttachments: FC<Props> = ({ unit }) => {
	const { data } = useGetEquipmentAttachmentsQuery(unit.id)
	const [upload] = useUploadEquipmentAttachmentMutation()
	const [remove] = useDeleteEquipmentAttachmentMutation()
	const [fetchContent] = useLazyGetEquipmentAttachmentContentQuery()
	const [confirmDeleteId, setConfirmDeleteId] = useState<string | null>(null)
	const inputRef = useRef<HTMLInputElement>(null)

	const files = data?.data ?? []

	const handleFiles = useCallback(
		async (e: ChangeEvent<HTMLInputElement>) => {
			const selected = Array.from(e.target.files ?? [])
			e.target.value = ''
			if (!selected.length) return
			await Promise.all(selected.map(file => upload({ id: unit.id, file }).unwrap()))
		},
		[upload, unit.id],
	)

	const handleDownload = useCallback(
		async (file: IAttachment) => {
			const { url } = await fetchContent(file.id).unwrap()
			const link = document.createElement('a')
			link.href = url
			link.download = file.fileName
			document.body.appendChild(link)
			link.click()
			link.remove()
		},
		[fetchContent],
	)

	return (
		<Stack spacing={2}>
			<Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
				<Typography sx={{ fontWeight: 700, fontSize: '0.9375rem', display: 'flex', alignItems: 'center', gap: 1 }}>
					<Paperclip sx={{ fontSize: 16 }} />
					Вложения
					{files.length > 0 && (
						<Typography
							component='span'
							sx={{ fontSize: '0.75rem', bgcolor: '#e5e7eb', color: '#374151', px: 1, py: 0.25, borderRadius: '999px' }}
						>
							{files.length}
						</Typography>
					)}
				</Typography>
				<Button
					size='small'
					startIcon={<Upload sx={{ fontSize: 14 }} />}
					sx={softButtonSx}
					onClick={() => inputRef.current?.click()}
				>
					Загрузить
				</Button>
				<input ref={inputRef} type='file' multiple hidden onChange={handleFiles} />
			</Box>

			{files.length === 0 ? (
				<Typography sx={{ color: 'text.secondary', fontSize: '0.875rem' }}>
					Нет вложений: фото, документы и гарантийные сканы единицы.
				</Typography>
			) : (
				<Stack spacing={1}>
					{files.map(file => (
						<Box
							key={file.id}
							sx={{
								display: 'flex',
								alignItems: 'center',
								gap: 1.5,
								border: '1px solid',
								borderColor: 'divider',
								borderRadius: 2,
								px: 1.5,
								py: 1,
							}}
						>
							<Paperclip sx={{ fontSize: 18, color: 'text.secondary', flexShrink: 0 }} />
							<Box sx={{ flex: 1, minWidth: 0 }}>
								<Typography
									component='span'
									onClick={() => handleDownload(file)}
									sx={{ fontSize: '0.875rem', cursor: 'pointer', '&:hover': { textDecoration: 'underline' } }}
								>
									{file.fileName}
								</Typography>
								<Typography sx={{ fontSize: '0.75rem', color: 'text.secondary' }}>
									{formatSize(file.fileSize)}
									{file.createdAt ? ` · ${new Date(file.createdAt).toLocaleDateString('ru-RU')}` : ''}
								</Typography>
							</Box>
							{confirmDeleteId === file.id ? (
								<Box sx={{ display: 'flex', alignItems: 'center', gap: 1, flexShrink: 0 }}>
									<Typography sx={{ fontSize: '0.8125rem' }}>Удалить?</Typography>
									<Button
										size='small'
										color='error'
										onClick={async () => {
											await remove({ id: unit.id, attId: file.id }).unwrap()
											setConfirmDeleteId(null)
										}}
									>
										Да
									</Button>
									<Button size='small' onClick={() => setConfirmDeleteId(null)}>
										Нет
									</Button>
								</Box>
							) : (
								<IconButton size='small' aria-label='Удалить вложение' onClick={() => setConfirmDeleteId(file.id)}>
									<Trash2 sx={{ fontSize: 17 }} />
								</IconButton>
							)}
						</Box>
					))}
				</Stack>
			)}
		</Stack>
	)
}
