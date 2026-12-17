import type { FC } from 'react'
import {
	Box,
	Button,
	Dialog,
	DialogActions,
	DialogContent,
	DialogTitle,
	IconButton,
	Stack,
	Typography,
	useMediaQuery,
	useTheme,
} from '@mui/material'
import { CheckIcon, Trash2Icon, WarehouseIcon, XIcon } from 'lucide-mui'
import { FormProvider, useWatch } from 'react-hook-form'

import { ConfirmDialog } from '@/components/Dialogs/ConfirmDialog'
import type { IEquipment } from '../../types/equipment'
import { EquipmentForm } from './EquipmentDialog/EquipmentForm'
import { useEquipmentDialog } from './EquipmentDialog/useEquipmentDialog'

type Props = {
	open: boolean
	onClose: () => void
	unit?: IEquipment | null
	onDeleted?: () => void
}

export const EquipmentDialog: FC<Props> = ({ open, onClose, unit, onDeleted }) => {
	const theme = useTheme()
	const isMobile = useMediaQuery(theme.breakpoints.down('sm'))
	const {
		isEdit,
		canDelete,
		types,
		shops,
		form,
		specsPairs,
		setSpecsPairs,
		deleteOpen,
		setDeleteOpen,
		isLoading,
		isDeleting,
		saveHandler,
		handleDelete,
		batch,
		pendingFiles,
		setPendingFiles,
	} = useEquipmentDialog({ unit, onClose, onDeleted })
	const [commissionedAt, siteId, locationId] = useWatch({
		control: form.control,
		name: ['commissionedAt', 'siteId', 'locationId'],
	})
	const willBeCommissioned = Boolean(commissionedAt && (siteId || locationId))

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
				<Stack>
					<Typography variant='h6' sx={{ fontWeight: 'bold' }}>
						{isEdit ? 'Редактирование оборудования' : 'Новое оборудование'}
					</Typography>
					<Typography variant='caption' component='p' sx={{ color: 'text.secondary' }}>
						{isEdit
							? 'Обновите данные единицы'
							: willBeCommissioned
								? 'Оборудование будет введено в эксплуатацию'
								: 'Оборудование будет добавлено на склад'}
					</Typography>
				</Stack>
				<IconButton onClick={onClose} sx={{ color: 'text.secondary' }}>
					<XIcon sx={{ fontSize: 18 }} />
				</IconButton>
			</DialogTitle>

			<FormProvider {...form}>
				<form onSubmit={saveHandler}>
					<DialogContent dividers sx={{ px: { xs: 1.5, sm: 3 }, py: { xs: 2, sm: 3 } }}>
						<EquipmentForm
							types={types}
							shops={shops}
							isEdit={isEdit}
							specsPairs={specsPairs}
							onSpecsChange={setSpecsPairs}
							batch={batch}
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
						{isEdit ? (
							canDelete ? (
								<Button
									type='button'
									variant='outlined'
									color='error'
									onClick={() => setDeleteOpen(true)}
									disabled={isDeleting}
									startIcon={<Trash2Icon sx={{ fontSize: 18 }} />}
									sx={{ textTransform: 'none' }}
								>
									Удалить
								</Button>
							) : (
								<Box />
							)
						) : batch.enabled ? (
							<Typography variant='body2' sx={{ color: 'text.secondary' }}>
								Будет создано: {batch.total}
							</Typography>
						) : (
							<Box sx={{ display: 'flex', alignItems: 'center', gap: 1, color: 'text.secondary' }}>
								{willBeCommissioned ? (
									<CheckIcon sx={{ fontSize: 16, color: 'success.main' }} />
								) : (
									<WarehouseIcon sx={{ fontSize: 16, color: 'primary.main' }} />
								)}
								<Typography variant='body2'>
									{willBeCommissioned ? 'Будет введено в эксплуатацию' : 'Будет добавлено на склад'}
								</Typography>
							</Box>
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
								disabled={isLoading || !form.formState.isValid}
								startIcon={isEdit ? undefined : <CheckIcon sx={{ fontSize: 16 }} />}
								sx={{ textTransform: 'none', px: 3 }}
							>
								{isEdit ? 'Сохранить' : 'Создать'}
							</Button>
						</Box>
					</DialogActions>
				</form>
			</FormProvider>

			<ConfirmDialog
				open={deleteOpen}
				title='Удаление оборудования'
				message={`Вы уверены, что хотите удалить «${unit?.name ?? ''}»? Действие необратимо.`}
				confirmLabel='Удалить'
				confirmColor='error'
				onConfirm={handleDelete}
				onCancel={() => setDeleteOpen(false)}
				loading={isDeleting}
			/>
		</Dialog>
	)
}
