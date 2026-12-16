import { type FC } from 'react'
import {
	Box,
	Button,
	Dialog,
	DialogActions,
	DialogContent,
	DialogTitle,
	IconButton,
	Stack,
	TextField,
	Typography,
	useMediaQuery,
	useTheme,
} from '@mui/material'
import { XIcon } from 'lucide-mui'
import { Controller, useForm } from 'react-hook-form'
import { toast } from 'react-toastify'

import { EQUIPMENT_UNIT_LABELS, type IEquipment } from '../../types/equipment'
import {
	useAddEquipmentQuantityMutation,
	useWriteOffEquipmentQuantityMutation,
} from '../../equipmentApiSlice'
import { Field } from './UnitForm/Field'
import { inputProps } from './UnitForm/consts'

type Props = {
	open: boolean
	onClose: () => void
	unit: IEquipment
	mode: 'add' | 'writeOff'
}

type StockForm = {
	quantity: string
	reason: string
}

// Приход и списание количества — разные эндпоинты, но одна форма: у обеих операций
// обязательно количество, а причина обязательна при списании (она заменяет
// проверку начальника области, которая есть у физического списания единицы).
export const EquipmentStockDialog: FC<Props> = ({ open, onClose, unit, mode }) => {
	const theme = useTheme()
	const isMobile = useMediaQuery(theme.breakpoints.down('sm'))
	const [add, { isLoading: isAdding }] = useAddEquipmentQuantityMutation()
	const [writeOff, { isLoading: isWritingOff }] = useWriteOffEquipmentQuantityMutation()

	const isWriteOff = mode === 'writeOff'
	const unitLabel = EQUIPMENT_UNIT_LABELS[unit.unit]
	const { control, handleSubmit } = useForm<StockForm>({
		defaultValues: { quantity: '', reason: '' },
		mode: 'onTouched',
	})

	const saveHandler = handleSubmit(async form => {
		const body = {
			quantity: form.quantity.replace(',', '.'),
			reason: form.reason.trim(),
		}
		try {
			const result = isWriteOff
				? await writeOff({ id: unit.id, body }).unwrap()
				: await add({ id: unit.id, body }).unwrap()
			toast.success(`${isWriteOff ? 'Списано' : 'Добавлено'}: ${body.quantity} ${unitLabel}. Остаток: ${result.data.quantity} ${unitLabel}`)
			onClose()
		} catch {
			// Ошибку показывает apiSlice; диалог остаётся открытым.
		}
	})

	return (
		<Dialog
			open={open}
			onClose={onClose}
			fullWidth
			fullScreen={isMobile}
			maxWidth='sm'
			slotProps={{ paper: { sx: { borderRadius: { xs: 0, sm: '16px' } } } }}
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
						{isWriteOff ? 'Списать количество' : 'Добавить количество'}
					</Typography>
					<Typography variant='caption' component='p' sx={{ color: 'text.secondary' }}>
						{unit.name} · остаток {unit.quantity} {unitLabel}
					</Typography>
				</Stack>
				<IconButton onClick={onClose} sx={{ color: 'text.secondary' }}>
					<XIcon sx={{ fontSize: 18 }} />
				</IconButton>
			</DialogTitle>

			<form onSubmit={saveHandler}>
				<DialogContent dividers sx={{ px: { xs: 1.5, sm: 3 }, py: 2 }}>
					<Box sx={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
						<Field label={`Количество, ${unitLabel}`} required>
							<Controller
								control={control}
								name='quantity'
								rules={{
									required: 'Укажите количество',
									validate: value => {
										const raw = value.replace(',', '.')
										return /^\d+(\.\d{1,3})?$/.test(raw) && Number(raw) > 0
											? true
											: 'Положительное число, не более 3 знаков после точки'
									},
								}}
								render={({ field, fieldState }) => (
									<TextField
										{...field}
										{...inputProps}
										placeholder='1.000'
										error={Boolean(fieldState.error)}
										helperText={fieldState.error?.message}
									/>
								)}
							/>
						</Field>

						<Field label='Причина' required={isWriteOff}>
							<Controller
								control={control}
								name='reason'
								rules={isWriteOff ? { required: 'Укажите причину списания' } : undefined}
								render={({ field, fieldState }) => (
									<TextField
										{...field}
										{...inputProps}
										multiline
										minRows={2}
										placeholder={isWriteOff ? 'Например: израсходовано на ремонт' : 'Накладная, поставщик (необязательно)'}
										error={Boolean(fieldState.error)}
										helperText={fieldState.error?.message}
									/>
								)}
							/>
						</Field>
					</Box>
				</DialogContent>

				<DialogActions
					sx={{ justifyContent: 'flex-end', bgcolor: 'grey.50', px: { xs: 1.5, sm: 2 }, py: 2 }}
				>
					<Button type='button' onClick={onClose} sx={{ textTransform: 'none' }}>
						Отмена
					</Button>
					<Button
						type='submit'
						variant='contained'
						disabled={isAdding || isWritingOff}
						sx={{ textTransform: 'none', px: 3 }}
					>
						{isAdding || isWritingOff ? 'Сохраняем…' : isWriteOff ? 'Списать' : 'Добавить'}
					</Button>
				</DialogActions>
			</form>
		</Dialog>
	)
}
