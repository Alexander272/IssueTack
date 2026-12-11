import { type FC, useState } from 'react'
import {
	Autocomplete,
	Box,
	Button,
	Dialog,
	DialogActions,
	DialogContent,
	DialogTitle,
	IconButton,
	List,
	ListItem,
	ListItemText,
	TextField,
	Typography,
	useMediaQuery,
	useTheme,
} from '@mui/material'
import { PlusIcon, Trash2Icon, XIcon } from 'lucide-mui'
import { toast } from 'react-toastify'

import type { IEquipment } from '../../types/equipment'
import { canBePart } from '../../types/equipment'
import { EquipmentOptionRow } from '../EquipmentOptionRow'
import { equipmentOptionMeta, filterEquipmentUnits } from '../../utils/equipmentOption'
import {
	useAttachPhysicalComponentsMutation,
	useDetachPhysicalComponentsMutation,
	useGetAllEquipmentQuery,
	useGetEquipmentChildrenQuery,
} from '../../equipmentApiSlice'

type Props = {
	open: boolean
	onClose: () => void
	unit: IEquipment
}

// Физический состав единицы (parent_id): прикрепить можно только уже заведённую
// единицу — комплектующее или расходник (то же ограничение на бэкенде).
export const EquipmentPartsDialog: FC<Props> = ({ open, onClose, unit }) => {
	const theme = useTheme()
	// На телефоне диалог состава — во весь экран.
	const isMobile = useMediaQuery(theme.breakpoints.down('sm'))
	const { data } = useGetEquipmentChildrenQuery(unit.id, { skip: !open })
	const { data: unitsData } = useGetAllEquipmentQuery({ limit: 500 })
	const [attach, { isLoading: isAttaching }] = useAttachPhysicalComponentsMutation()
	const [detach, { isLoading: isDetaching }] = useDetachPhysicalComponentsMutation()

	const [selected, setSelected] = useState<IEquipment | null>(null)
	const [installedAt, setInstalledAt] = useState('')

	const members = data?.data ?? []
	const memberIds = new Set(members.map(m => m.id))
	const candidates = (unitsData?.data ?? []).filter(
		u => u.id !== unit.id && !u.isKit && canBePart(u.typeKind) && !memberIds.has(u.id),
	)

	const changeParent = async (child: IEquipment, parentId: string | null) => {
		try {
			if (parentId) {
				await attach({
					id: unit.id,
					body: {
						components: [{ componentId: child.id }],
						reason: 'Физический состав',
						...(installedAt ? { installedAt: new Date(installedAt).toISOString() } : {}),
					},
				}).unwrap()
				toast.success('Добавлено в состав')
			} else {
				await detach({
					id: unit.id,
					body: { components: [{ componentId: child.id }], reason: 'Состав изменён' },
				}).unwrap()
				toast.success('Исключено из состава')
			}
			return true
		} catch {
			// Ошибку показывает apiSlice; возвращаем false, чтобы не закрывать диалог.
			return false
		}
	}

	const handleAttach = async () => {
		if (!selected) return
		if (await changeParent(selected, unit.id)) {
			setSelected(null)
			setInstalledAt('')
		}
	}

	return (
		<Dialog
			open={open}
			onClose={onClose}
			fullWidth
			fullScreen={isMobile}
			maxWidth='sm'
			slotProps={{ paper: { sx: { borderRadius: { xs: 0, sm: '16px' }, p: { xs: 0, sm: 1 } } } }}
		>
			<DialogTitle
				component='div'
				sx={{
					m: 0,
					px: { xs: 1.5, sm: 2 },
					py: 2,
					display: 'flex',
					justifyContent: 'space-between',
					alignItems: 'center',
				}}
			>
				<Typography variant='h6' sx={{ fontWeight: 'bold' }}>
					Физический состав
				</Typography>
				<IconButton onClick={onClose} sx={{ color: 'text.secondary' }}>
					<XIcon sx={{ fontSize: 16 }} />
				</IconButton>
			</DialogTitle>

			<DialogContent
				dividers
				sx={{
					borderTop: '1px solid #f0f0f0',
					borderBottom: '1px solid #f0f0f0',
					px: { xs: 1.5, sm: 3 },
					py: { xs: 2, sm: 3 },
				}}
			>
				<Box sx={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
					<List dense sx={{ py: 0 }}>
						{members.length === 0 ? (
							<Typography variant='body2' sx={{ color: '#6b7280', py: 2 }}>
								Составных частей нет
							</Typography>
						) : (
							members.map(m => (
								<ListItem
									key={m.id}
									secondaryAction={
										<IconButton
											color='error'
											disabled={isAttaching || isDetaching}
											onClick={() => changeParent(m, null)}
										>
											<Trash2Icon sx={{ fontSize: 18 }} />
										</IconButton>
									}
								>
									<ListItemText
										primary={m.name}
										secondary={`${m.typeName} · Инв. №${m.inventoryNumber ?? '—'}`}
									/>
								</ListItem>
							))
						)}
					</List>

					<Box
						sx={{
							display: 'grid',
							gridTemplateColumns: { xs: '1fr', sm: '1fr auto' },
							gap: 2,
							alignItems: 'start',
						}}
					>
						<Autocomplete
							options={candidates}
							getOptionLabel={u => u.name}
							getOptionKey={u => u.id}
							filterOptions={filterEquipmentUnits}
							value={selected}
							onChange={(_e, value) => setSelected(value)}
							renderOption={(props, unit) => {
								const { key, ...optionProps } = props
								const { label, details } = equipmentOptionMeta(unit)
								return (
									<EquipmentOptionRow
										key={key}
										optionProps={optionProps}
										label={label}
										details={details}
									/>
								)
							}}
							renderInput={params => (
								<TextField {...params} size='small' placeholder='Прикрепить существующее' />
							)}
						/>
						<Button
							variant='outlined'
							startIcon={<PlusIcon sx={{ fontSize: 16 }} />}
							disabled={!selected || isAttaching || isDetaching}
							onClick={handleAttach}
							sx={{ textTransform: 'none', height: 40, whiteSpace: 'nowrap' }}
						>
							Добавить
						</Button>
					</Box>

					<TextField
						fullWidth
						size='small'
						type='datetime-local'
						label='Дата установки (необязательно)'
						value={installedAt}
						onChange={e => setInstalledAt(e.target.value)}
						slotProps={{ inputLabel: { shrink: true } }}
						helperText='Пусто — сейчас. От даты установки считается первый запуск периодических задач.'
					/>

					<Typography variant='caption' sx={{ color: '#6b7280' }}>
						В состав можно прикрепить только комплектующее или расходник
					</Typography>
				</Box>
			</DialogContent>

			<DialogActions sx={{ px: { xs: 1.5, sm: 2 }, py: 2 }}>
				<Button
					onClick={onClose}
					variant='outlined'
					sx={{ textTransform: 'none', color: 'text.primary', borderColor: '#ddd' }}
				>
					Закрыть
				</Button>
			</DialogActions>
		</Dialog>
	)
}
