import { type FC, useState } from 'react'
import {
	Box,
	Button,
	Dialog,
	DialogActions,
	DialogContent,
	DialogTitle,
	IconButton,
	Typography,
	useMediaQuery,
	useTheme,
} from '@mui/material'
import { CheckIcon, Trash2Icon, XIcon } from 'lucide-mui'
import { FormProvider, useForm, useWatch } from 'react-hook-form'
import { toast } from 'react-toastify'
import dayjs from 'dayjs'

import { ConfirmDialog } from '@/components/Dialogs/ConfirmDialog'
import type { ILicense } from '../types/license'
import {
	useCreateLicenseMutation,
	useDeleteLicenseMutation,
	useUpdateLicenseMutation,
	useUploadLicenseAttachmentMutation,
} from '../licensesApiSlice'
import { LicenseForm } from './LicenseDialog/LicenseForm'
import { buildLicenseDTO, toFormValues, validateLicenseForm, type LicenseFormValues } from './LicenseDialog/form'

type Props = {
	open: boolean
	onClose: () => void
	license: ILicense | null
	canDelete: boolean
	onDeleted?: () => void
}

// Модалка создания/редактирования лицензии — каркас как EquipmentDialog:
// шапка без фона, серый футер с подсказкой слева; секции полей — LicenseForm.
export const LicenseDialog: FC<Props> = ({ open, onClose, license, canDelete, onDeleted }) => {
	const theme = useTheme()
	const isMobile = useMediaQuery(theme.breakpoints.down('sm'))
	const isEdit = Boolean(license)
	const [createLicense, { isLoading: creating }] = useCreateLicenseMutation()
	const [updateLicense, { isLoading: updating }] = useUpdateLicenseMutation()
	const [deleteLicense, { isLoading: deleting }] = useDeleteLicenseMutation()
	const [uploadAttachment] = useUploadLicenseAttachmentMutation()
	const [deleteOpen, setDeleteOpen] = useState(false)
	// Файлы из секции «Дополнительно»: очередь в форме, загрузка — после сохранения.
	const [pendingFiles, setPendingFiles] = useState<File[]>([])
	const [uploadingFiles, setUploadingFiles] = useState(false)
	const isLoading = creating || updating || uploadingFiles

	const methods = useForm<LicenseFormValues>({
		defaultValues: toFormValues(license),
		mode: 'onChange',
	})
	const { control, handleSubmit, formState } = methods

	// Живая сводка футера (как в мокапе): места/срок/напоминание на лету.
	const [unlimited, totalSeatsValue, perpetual, expiresAtValue, renewalOn] = useWatch({
		control,
		name: ['unlimited', 'totalSeats', 'perpetual', 'expiresAt', 'renewalTaskEnabled'],
	})
	const footerSummary = (() => {
		const parts = [unlimited ? 'Места: ∞' : `Места: ${Number(totalSeatsValue) || 1}`]
		if (perpetual) parts.push('Срок: бессрочно')
		else if (expiresAtValue) parts.push(`До: ${dayjs(expiresAtValue).format('DD.MM.YYYY')}`)
		if (renewalOn && !perpetual) parts.push('Напоминание вкл.')
		return parts.join(' • ')
	})()

	const onSubmit = handleSubmit(async form => {
		const validationError = validateLicenseForm(form)
		if (validationError) {
			toast.error(validationError)
			return
		}
		const dto = buildLicenseDTO(form, license)
		try {
			let licenseId: string
			if (isEdit) {
				await updateLicense(dto).unwrap()
				licenseId = license!.id
				toast.success('Лицензия обновлена')
			} else {
				const created = await createLicense(dto).unwrap()
				licenseId = created.id
				toast.success('Лицензия создана')
			}
			if (pendingFiles.length > 0) {
				setUploadingFiles(true)
				try {
					const results = await Promise.allSettled(
						pendingFiles.map(file => uploadAttachment({ id: licenseId, file }).unwrap()),
					)
					const failed = results.filter(result => result.status === 'rejected').length
					if (failed > 0) {
						toast.error(
							`Лицензия сохранена, но не удалось загрузить вложения: ${failed} из ${pendingFiles.length}. Их можно добавить во вкладке «Вложения» карточки.`,
						)
					}
				} finally {
					setUploadingFiles(false)
				}
			}
			setPendingFiles([])
			onClose()
		} catch {
			// Ошибку уже показал apiSlice.
		}
	})

	const handleDelete = async () => {
		if (!license) return
		try {
			await deleteLicense(license.id).unwrap()
			toast.success('Лицензия удалена')
			setDeleteOpen(false)
			onDeleted?.()
			onClose()
		} catch {
			setDeleteOpen(false)
		}
	}

	return (
		<Dialog
			open={open}
			onClose={onClose}
			fullWidth
			fullScreen={isMobile}
			maxWidth='md'
			slotProps={{
				paper: {
					sx: {
						borderRadius: { xs: 0, sm: '16px' },
						maxHeight: { xs: 'none', sm: '90vh' },
					},
				},
			}}
		>
			<FormProvider {...methods}>
				<Box component='form' onSubmit={onSubmit} noValidate>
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
								{isEdit ? 'Редактирование лицензии' : 'Новая лицензия'}
							</Typography>
							<Typography variant='caption' component='p' sx={{ color: 'text.secondary' }}>
								{isEdit ? 'Обновите реквизиты лицензии' : 'Лицензия будет добавлена в реестр'}
							</Typography>
						</Box>
						<IconButton onClick={onClose} sx={{ color: 'text.secondary' }}>
							<XIcon sx={{ fontSize: 18 }} />
						</IconButton>
					</DialogTitle>

					<DialogContent dividers sx={{ px: { xs: 1.5, sm: 3 }, py: { xs: 2, sm: 3, md: 1.5 } }}>
						<LicenseForm
							license={license}
							pendingFiles={pendingFiles}
							onPendingFilesChange={setPendingFiles}
						/>
					</DialogContent>

					<DialogActions
						sx={{
							justifyContent: 'space-between',
							bgcolor: 'grey.50',
							px: { xs: 1.5, sm: 2 },
							py: 2,
						}}
					>
						{isEdit && canDelete ? (
							<Button
								type='button'
								variant='outlined'
								color='error'
								onClick={() => setDeleteOpen(true)}
								disabled={deleting}
								startIcon={<Trash2Icon sx={{ fontSize: 18 }} />}
								sx={{ textTransform: 'none' }}
							>
								Удалить
							</Button>
						) : (
							<Typography variant='body2' sx={{ color: 'text.secondary' }}>
								{footerSummary}
							</Typography>
						)}

						<Box sx={{ display: 'flex', gap: 1 }}>
							<Button
								type='button'
								onClick={onClose}
								variant='outlined'
								sx={{ textTransform: 'none', color: 'text.primary', borderColor: 'grey.300' }}
							>
								Отмена
							</Button>
							<Button
								type='submit'
								variant='contained'
								disabled={isLoading || !formState.isValid}
								startIcon={isEdit ? undefined : <CheckIcon sx={{ fontSize: 16 }} />}
								sx={{ textTransform: 'none', px: 3 }}
							>
								{isEdit ? 'Сохранить' : 'Создать'}
							</Button>
						</Box>
					</DialogActions>
				</Box>
			</FormProvider>

			<ConfirmDialog
				open={deleteOpen}
				title='Удаление лицензии'
				message={`Вы уверены, что хотите удалить «${license?.name ?? ''}»? Выдачи будут удалены, история задач на продление — тоже. Действие необратимо.`}
				confirmLabel='Удалить'
				confirmColor='error'
				onConfirm={handleDelete}
				onCancel={() => setDeleteOpen(false)}
				loading={deleting}
			/>
		</Dialog>
	)
}
