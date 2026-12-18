import { useState, type FC } from 'react'
import {
	Box,
	Button,
	Dialog,
	DialogActions,
	DialogContent,
	DialogTitle,
	IconButton,
	MenuItem,
	TextField,
	Typography,
} from '@mui/material'
import { Controller, useForm } from 'react-hook-form'
import { XIcon } from 'lucide-mui'
import { toast } from 'react-toastify'

import type { IDepartment, IDepartmentDTO } from '../types/department'
import { useCreateDepartmentMutation, useDeleteDepartmentMutation, useUpdateDepartmentMutation } from '../departmentsApiSlice'
import { useGetAllSitesQuery } from '@/features/sites/sitesApiSlice'
import { ConfirmDialog } from '@/components/Dialogs/ConfirmDialog'

type DepartmentRef = Pick<IDepartment, 'id' | 'name' | 'siteId' | 'siteName' | 'abbreviation'>

type Props = {
	department?: IDepartmentDTO | null
	open: boolean
	onClose: () => void
	// После создания отдела родитель открывает назначение сотрудников сразу же.
	onCreated?: (department: DepartmentRef) => void
}

const fieldLabelSx = { fontWeight: 600, mb: 0.5, display: 'block' }
const NO_SITE = '__none__'

export const DepartmentDialog: FC<Props> = ({ department, open, onClose, onCreated }) => {
	const isEdit = Boolean(department?.id)
	const [deleteOpen, setDeleteOpen] = useState(false)

	const { data: sitesData } = useGetAllSitesQuery({ includeHidden: true })
	const sites = sitesData?.data ?? []

	const [create, { isLoading: isCreating }] = useCreateDepartmentMutation()
	const [update, { isLoading: isUpdating }] = useUpdateDepartmentMutation()
	const [remove, { isLoading: isDeleting }] = useDeleteDepartmentMutation()

	const { control, handleSubmit, formState } = useForm<IDepartmentDTO>({
		values: department ?? { id: null, siteId: null, name: '', abbreviation: '' },
		mode: 'onTouched',
	})

	const isLoading = isCreating || isUpdating || isDeleting

	const saveHandler = handleSubmit(async form => {
		form.abbreviation = form.abbreviation?.trim() ?? ''
		try {
			if (form.id) {
				await update(form).unwrap()
				toast.success('Отдел обновлён')
			} else {
				const created = await create(form).unwrap()
				toast.success('Отдел создан')
				onCreated?.({
					id: created.data,
					name: form.name,
					abbreviation: form.abbreviation ?? '',
					siteId: form.siteId,
					siteName: sites.find(site => site.id === form.siteId)?.name ?? '',
				})
			}
			onClose()
		} catch {
			// Ошибку показывает apiSlice; диалог остаётся открытым.
		}
	})

	const handleDelete = async () => {
		if (!department?.id) return
		try {
			await remove(department.id).unwrap()
			toast.success('Отдел удалён')
			setDeleteOpen(false)
			onClose()
		} catch {
			// Ошибку показывает apiSlice; диалог подтверждения остаётся открытым.
		}
	}

	return (
		<>
			<Dialog
				open={open}
				onClose={onClose}
				fullWidth
				maxWidth='sm'
				slotProps={{ paper: { sx: { borderRadius: '16px', p: 1 } } }}
			>
				<DialogTitle sx={{ m: 0, p: 2, display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
					<Typography variant='h6' component='div' sx={{ fontWeight: 'bold' }}>
						{isEdit ? 'Редактирование отдела' : 'Создание отдела'}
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
									Название отдела{' '}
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
											autoFocus
											error={Boolean(fieldState.error)}
											helperText={fieldState.error?.message}
										/>
									)}
								/>
							</Box>

							<Box>
								<Typography variant='caption' sx={fieldLabelSx}>
									Сокращение
								</Typography>
								<Controller
									control={control}
									name='abbreviation'
									render={({ field }) => (
										<TextField {...field} fullWidth size='small' placeholder='ОП' />
									)}
								/>
							</Box>

							<Box>
								<Typography variant='caption' sx={fieldLabelSx}>
									Площадка
								</Typography>
								<Controller
									control={control}
									name='siteId'
									render={({ field }) => (
										<TextField
											{...field}
											select
											fullWidth
											size='small'
											value={field.value ?? NO_SITE}
											onChange={e => field.onChange(e.target.value === NO_SITE ? null : e.target.value)}
										>
											<MenuItem value={NO_SITE}>Без площадки (общий)</MenuItem>
											{sites.map(site => (
												<MenuItem key={site.id} value={site.id}>
													{site.name}
												</MenuItem>
											))}
										</TextField>
									)}
								/>
							</Box>
						</Box>
					</DialogContent>

					<DialogActions sx={{ p: 2, gap: 1, justifyContent: isEdit ? 'space-between' : 'flex-end' }}>
						{isEdit && (
							<Button
								type='button'
								variant='outlined'
								color='error'
								onClick={() => setDeleteOpen(true)}
								disabled={isLoading}
								sx={{ textTransform: 'none', borderColor: '#fecaca', '&:hover': { borderColor: '#fca5a5' } }}
							>
								Удалить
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
				open={deleteOpen}
				title='Удаление отдела'
				message='Отдел будет удалён, у пользователей он сбросится. Продолжить?'
				confirmLabel='Удалить'
				confirmColor='error'
				loading={isDeleting}
				onConfirm={handleDelete}
				onCancel={() => setDeleteOpen(false)}
			/>
		</>
	)
}
