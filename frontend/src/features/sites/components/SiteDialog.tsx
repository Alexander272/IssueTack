import { useState, type FC } from 'react'
import {
	Box,
	Button,
	Dialog,
	DialogActions,
	DialogContent,
	DialogTitle,
	FormControlLabel,
	IconButton,
	Switch,
	TextField,
	Typography,
} from '@mui/material'
import { Controller, useForm } from 'react-hook-form'
import { XIcon } from 'lucide-mui'
import { toast } from 'react-toastify'

import type { IFetchError } from '@/app/types/error'
import type { ISiteDTO } from '../types/site'
import { useArchiveSiteMutation, useCreateSiteMutation, useUpdateSiteMutation } from '../sitesApiSlice'
import { ConfirmDialog } from '@/components/Dialogs/ConfirmDialog'
import { SiteLocationsSection } from './SiteLocationsSection'

type Props = {
	site?: ISiteDTO | null
	open: boolean
	onClose: () => void
}

const fieldLabelSx = { fontWeight: 600, mb: 0.5, display: 'block' }

export const SiteDialog: FC<Props> = ({ site, open, onClose }) => {
	const isEdit = Boolean(site?.id)
	const [archiveOpen, setArchiveOpen] = useState(false)

	const [create, { isLoading: isCreating }] = useCreateSiteMutation()
	const [update, { isLoading: isUpdating }] = useUpdateSiteMutation()
	const [archiveSite, { isLoading: isArchiving }] = useArchiveSiteMutation()

	const { control, handleSubmit, formState } = useForm<ISiteDTO>({
		values: site ?? { id: null, name: '', address: '', isHidden: false },
		mode: 'onTouched',
	})

	const isLoading = isCreating || isUpdating || isArchiving

	const saveHandler = handleSubmit(async form => {
		try {
			if (form.id) {
				await update(form).unwrap()
				toast.success('Площадка обновлена')
			} else {
				await create(form).unwrap()
				toast.success('Площадка создана')
			}
			onClose()
		} catch (error) {
			const fetchError = error as IFetchError
			toast.error(fetchError.data?.message || 'Ошибка при сохранении', { autoClose: false })
		}
	})

	const handleArchive = async () => {
		if (!site?.id) return
		const nextArchived = !site.isArchived
		try {
			await archiveSite({ id: site.id, isArchived: nextArchived }).unwrap()
			toast.success(nextArchived ? 'Площадка архивирована' : 'Площадка восстановлена')
			setArchiveOpen(false)
			onClose()
		} catch (error) {
			const fetchError = error as IFetchError
			toast.error(fetchError.data?.message || 'Ошибка при архивации', { autoClose: false })
		}
	}

	return (
		<>
			<Dialog
				open={open}
				onClose={onClose}
				fullWidth
				maxWidth='sm'
				slotProps={{
					paper: { sx: { borderRadius: '16px', p: 1 } },
				}}
			>
				<DialogTitle
					sx={{ m: 0, p: 2, display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}
				>
					<Typography variant='h6' component='div' sx={{ fontWeight: 'bold' }}>
						{isEdit ? 'Редактирование площадки' : 'Создание площадки'}
					</Typography>
					<IconButton onClick={onClose} sx={{ color: 'text.secondary' }}>
						<XIcon sx={{ fontSize: 16 }} />
					</IconButton>
				</DialogTitle>

				<form onSubmit={saveHandler}>
					<DialogContent
						dividers
						sx={{ borderTop: '1px solid #f0f0f0', borderBottom: '1px solid #f0f0f0', py: 3 }}
					>
						<Box sx={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
							<Box>
								<Typography variant='caption' sx={fieldLabelSx}>
									Название площадки{' '}
									<Typography component='span' color='error'>
										*
									</Typography>
								</Typography>
								<Controller
									control={control}
									name='name'
									rules={{ required: 'Обязательное поле' }}
									render={({ field, fieldState }) => (
										<TextField
											{...field}
											fullWidth
											size='small'
											error={Boolean(fieldState.error)}
											helperText={fieldState.error?.message}
										/>
									)}
								/>
							</Box>

							<Box>
								<Typography variant='caption' sx={fieldLabelSx}>
									Адрес{' '}
									<Typography component='span' color='error'>
										*
									</Typography>
								</Typography>
								<Controller
									control={control}
									name='address'
									rules={{ required: 'Обязательное поле' }}
									render={({ field, fieldState }) => (
										<TextField
											{...field}
											fullWidth
											size='small'
											multiline
											rows={3}
											error={Boolean(fieldState.error)}
											helperText={fieldState.error?.message}
										/>
									)}
								/>
							</Box>

							<Controller
								control={control}
								name='isHidden'
								render={({ field }) => (
									<FormControlLabel
										control={<Switch checked={Boolean(field.value)} onChange={field.onChange} />}
										label={
											<Box>
												<Typography sx={{ fontSize: '0.875rem', fontWeight: 500 }}>
													Скрытая площадка
												</Typography>
												<Typography sx={{ fontSize: '0.75rem', color: 'text.secondary' }}>
													Видна только в оборудовании, не предлагается в заявках
												</Typography>
											</Box>
										}
										sx={{ alignItems: 'flex-start', ml: 0, gap: 1 }}
									/>
								)}
							/>

							{isEdit && site?.id && (
								<SiteLocationsSection siteId={site.id} disabled={isLoading} />
							)}
						</Box>
					</DialogContent>

					<DialogActions sx={{ p: 2, gap: 1, justifyContent: isEdit ? 'space-between' : 'flex-end' }}>
						{isEdit && (
							<Button
								type='button'
								variant='outlined'
								color={site?.isArchived ? 'primary' : 'error'}
								onClick={() => setArchiveOpen(true)}
								disabled={isArchiving}
								sx={{
									textTransform: 'none',
									...(site?.isArchived ? {} : { borderColor: '#fecaca', '&:hover': { borderColor: '#fca5a5' } }),
								}}
							>
								{site?.isArchived ? 'Восстановить' : 'В архив'}
							</Button>
						)}
						<Box sx={{ display: 'flex', gap: 1 }}>
							<Button
								type='button'
								onClick={onClose}
								variant='outlined'
								sx={{ textTransform: 'none', color: 'text.primary', borderColor: '#ddd' }}
							>
								Отмена
							</Button>
							<Button
								type='submit'
								variant='contained'
								disabled={isLoading || !formState.isValid || (isEdit && !formState.isDirty)}
								sx={{ textTransform: 'none', px: 3 }}
							>
								{isEdit ? 'Сохранить' : 'Создать'}
							</Button>
						</Box>
					</DialogActions>
				</form>
			</Dialog>

			<ConfirmDialog
				open={archiveOpen}
				title={site?.isArchived ? 'Восстановление площадки' : 'Архивация площадки'}
				message={
					site?.isArchived
						? `Восстановить площадку «${site?.name}»?`
						: `Переместить площадку «${site?.name}» в архив? Если к ней привязаны активные заявки, оборудование или оборудование в её расположениях, архивация будет запрещена.`
				}
				confirmLabel={site?.isArchived ? 'Восстановить' : 'В архив'}
				confirmColor={site?.isArchived ? 'primary' : 'error'}
				onConfirm={handleArchive}
				onCancel={() => setArchiveOpen(false)}
				loading={isArchiving}
				loadingLabel={site?.isArchived ? 'Восстановление...' : 'Архивация...'}
			/>
		</>
	)
}
