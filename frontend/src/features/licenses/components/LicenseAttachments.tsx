import { useCallback, useState, type FC } from 'react'
import { Box, Button, IconButton, Stack, Typography } from '@mui/material'
import { Paperclip, Trash2 } from 'lucide-mui'
import { toast } from 'react-toastify'

import { FileDropZone } from '@/features/tasks/modules/attachments/FileDropZone'

import type { IAttachment } from '@/features/tasks/types/task'
import {
	useDeleteLicenseAttachmentMutation,
	useGetLicenseAttachmentsQuery,
	useLazyGetLicenseAttachmentContentQuery,
	useUploadLicenseAttachmentMutation,
} from '../licensesApiSlice'

const formatSize = (bytes: number): string => {
	if (!bytes) return '0 Б'
	const units = ['Б', 'КБ', 'МБ', 'ГБ']
	const i = Math.min(Math.floor(Math.log(bytes) / Math.log(1024)), units.length - 1)
	return `${(bytes / 1024 ** i).toFixed(i === 0 ? 0 : 1)} ${units[i]}`
}

type Props = {
	licenseId: string
	canWrite: boolean
}

// Вкладка «Вложения» карточки лицензии: договоры, счета, сертификаты.
// Права проверяет бэкенд (license:read/write/delete в реалме лицензии);
// загрузка/удаление показываются только при праве на запись.
export const LicenseAttachments: FC<Props> = ({ licenseId, canWrite }) => {
	const { data } = useGetLicenseAttachmentsQuery(licenseId)
	const [upload] = useUploadLicenseAttachmentMutation()
	const [remove] = useDeleteLicenseAttachmentMutation()
	const [fetchContent] = useLazyGetLicenseAttachmentContentQuery()
	const [confirmDeleteId, setConfirmDeleteId] = useState<string | null>(null)

	const files = data?.data ?? []

	// Мгновенная загрузка (как во вложениях заявок): FileDropZone сам фильтрует
	// размер и зовёт onUpload с drop/paste/клик-выбора; ошибки — счётчиком.
	const handleUpload = useCallback(
		async (selected: File[]) => {
			if (!selected.length) return
			const results = await Promise.allSettled(
				selected.map(file => upload({ id: licenseId, file }).unwrap()),
			)
			const failed = results.filter(result => result.status === 'rejected').length
			if (failed > 0) {
				toast.error(`Не удалось загрузить вложения: ${failed} из ${selected.length}`)
			}
		},
		[upload, licenseId],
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
			<Box sx={{ display: 'flex', alignItems: 'center' }}>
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
			</Box>

			{canWrite && <FileDropZone onUpload={handleUpload} />}

			{files.length === 0 ? (
				<Typography sx={{ color: 'text.secondary', fontSize: '0.875rem' }}>
					Нет вложений: договоры, счета и сертификаты лицензии.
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
							{canWrite &&
								(confirmDeleteId === file.id ? (
									<Box sx={{ display: 'flex', alignItems: 'center', gap: 1, flexShrink: 0 }}>
										<Typography sx={{ fontSize: '0.8125rem' }}>Удалить?</Typography>
										<Button
											size='small'
											color='error'
											onClick={async () => {
												await remove({ id: licenseId, attId: file.id }).unwrap()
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
								))}
						</Box>
					))}
				</Stack>
			)}
		</Stack>
	)
}
