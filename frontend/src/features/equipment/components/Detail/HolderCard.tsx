import { useState, type FC, type ReactNode } from 'react'
import { Box, Button, Stack, Typography } from '@mui/material'
import dayjs from 'dayjs'
import { MapPinIcon, PackageCheckIcon, PackageMinusIcon, UserRoundXIcon, WarehouseIcon } from 'lucide-mui'
import { toast } from 'react-toastify'

import { PermRules } from '@/features/access/constants/permissions'
import { useCheckPermissions } from '@/features/access/hooks/checkPerms'
import type { IEquipment } from '../../types/equipment'
import { equipmentAccent } from '../../utils/typeKind'
import { useUnassignEquipmentMutation } from '../../equipmentApiSlice'
import { EquipmentAssignDialog } from '../Dialogs'
import { DetailCard } from './DetailCard'
import { sectionLabelSx, softButtonSx } from './consts'

type Props = {
	unit: IEquipment
}

// Блок про держателя и место: сотрудник («Закреплено за»), место («Установлено в»)
// или склад («На складе»), а справа — выдача и возврат. Подпись зависит от того,
// есть ли держатель: «Закреплено за: На складе» читалось бы нелепо. Права и
// диалог выдачи нужны только здесь, поэтому карточка берёт их сама. Установленную
// единицу отдельно не выдают: она уже внутри устройства или комплекта.
export const HolderCard: FC<Props> = ({ unit }) => {
	const canWrite = useCheckPermissions({ anyOf: [PermRules.Equipment.Write] })
	const [assignOpen, setAssignOpen] = useState(false)
	const [unassign, { isLoading: isUnassigning }] = useUnassignEquipmentMutation()

	const accent = equipmentAccent(unit)
	const holder = unit.holderFullName || unit.holderName || ''
	const hasHolder = Boolean(unit.holderUserId || unit.holderName)
	const place = [unit.siteName, unit.locationName].filter(Boolean).join(' · ')
	// «На складе» и зелёное «Доступно» — это про статус in_stock, а не про
	// отсутствие держателя: в ремонте, дефектная и списанная единицы держателя
	// тоже не имеют, но на складе не лежат и выдаче не подлежат. Пустой держатель
	// вне склада — дыра в данных, если единица не размещена на месте.
	const inStock = unit.status === 'in_stock'
	const placed = !hasHolder && unit.status === 'in_use' && Boolean(place)
	const vacant = !hasHolder
	const mountedInside = Boolean(unit.parentId || unit.kitId)
	// Срок возврата — реквизит открытой выдачи, поэтому показываем его только при
	// держателе. Просроченным считаем день, который уже прошёл (сравнение по дню):
	// в день возврата напоминание только приходит, торопить рано.
	const returnDueAt = unit.returnDueAt ? dayjs(unit.returnDueAt) : null
	const returnOverdue = Boolean(hasHolder && returnDueAt && returnDueAt.isBefore(dayjs(), 'day'))
	const initials = holder
		.split(' ')
		.map(s => s[0])
		.join('')
		.slice(0, 2)

	// Заголовок, иконка и основная подпись — одна пара «иконка + подпись» на все
	// состояния. Есть держатель — «Закреплено за» и ФИО; нет, но единица стоит на
	// площадке — «Установлено в» и место; на складе — «На складе» и место. Без
	// держателя и места остаётся честное «Место / —», а не «Закреплено за: —».
	let holderIcon: ReactNode = <UserRoundXIcon sx={{ fontSize: 20 }} />
	let holderTitle = 'Место'
	let holderLabel = place || '—'
	let showPlaceLine = false
	if (hasHolder) {
		holderIcon = initials
		holderTitle = 'Закреплено за'
		holderLabel = holder + (unit.holderDepartmentName ? ` · ${unit.holderDepartmentName}` : '')
		showPlaceLine = true
	} else if (placed) {
		holderIcon = <MapPinIcon sx={{ fontSize: 20 }} />
		holderTitle = 'Установлено в'
	} else if (inStock) {
		holderIcon = <WarehouseIcon sx={{ fontSize: 20 }} />
		holderTitle = 'На складе'
	}

	const handleUnassign = async () => {
		try {
			// Комментарий не передаём: возврат описывает себя сам (кто, когда, где),
			// а любая заготовка вроде «Возврат со страницы оборудования» оседала бы в
			// примечании строки истории и в акте как мусор.
			await unassign({ id: unit.id, body: {} }).unwrap()
			toast.success('Оборудование возвращено')
		} catch {
			// Ошибку показывает apiSlice; состояние карточки не меняем.
		}
	}

	return (
		<>
			<DetailCard>
				<Box
					sx={{
						display: 'flex',
						alignItems: 'center',
						justifyContent: 'space-between',
						gap: 2,
						// На телефоне «Доступно» и «Выдать»/«Возврат» забирали ширину у имени
						// держателя и обрезали его. Разводим по строкам: сначала кто держит
						// (во всю ширину), затем бейдж и кнопка. На широком экране — как было.
						flexWrap: { xs: 'wrap', sm: 'nowrap' },
					}}
				>
					<Box
						sx={{
							display: 'flex',
							alignItems: 'center',
							gap: 1.75,
							minWidth: 0,
							flexBasis: { xs: '100%', sm: 'auto' },
						}}
					>
						<Box
							sx={{
								width: 40,
								height: 40,
								borderRadius: '12px',
								flexShrink: 0,
								display: 'flex',
								alignItems: 'center',
								justifyContent: 'center',
								fontSize: 14,
								fontWeight: 600,
								...(hasHolder
									? { bgcolor: `${accent}1a`, color: accent }
									: { bgcolor: '#f1f5f9', color: '#64748b' }),
							}}
						>
							{holderIcon}
					</Box>
					<Box sx={{ minWidth: 0 }}>
						<Typography sx={sectionLabelSx}>{holderTitle}</Typography>
						<Typography sx={{ fontSize: 14, fontWeight: 600, color: '#0f172a' }} noWrap>
							{holderLabel}
						</Typography>
						{/* Место дублировать не нужно: без держателя оно уже в основной подписи. */}
						{showPlaceLine && (
							<Typography sx={{ fontSize: 12, color: '#64748b' }} noWrap>
								{place || '—'}
							</Typography>
						)}
						{returnDueAt && (
							<Typography
								sx={{ fontSize: 12, color: returnOverdue ? 'error.main' : '#64748b' }}
								noWrap
							>
								{returnOverdue ? 'Возврат просрочен с ' : 'Вернуть до '}
								{returnDueAt.format('DD.MM.YYYY')}
							</Typography>
						)}
						</Box>
					</Box>
					<Stack
						direction='row'
						spacing={1}
						sx={{ alignItems: 'center', flexShrink: 0, ml: 'auto', flexWrap: 'wrap' }}
					>
						{returnOverdue && (
							<Box
								component='span'
								sx={{
									display: 'inline-flex',
									alignItems: 'center',
									gap: 0.75,
									px: 1.25,
									py: 0.5,
									borderRadius: '8px',
									border: '1px solid #fecaca',
									bgcolor: '#fef2f2',
									color: '#b91c1c',
									fontSize: 12,
									fontWeight: 500,
									whiteSpace: 'nowrap',
								}}
							>
								<Box
									component='span'
									sx={{ width: 6, height: 6, borderRadius: '50%', bgcolor: '#ef4444' }}
								/>
								Просрочен возврат
							</Box>
						)}
						{vacant && inStock && (
							<Box
								component='span'
								sx={{
									display: 'inline-flex',
									alignItems: 'center',
									gap: 0.75,
									px: 1.25,
									py: 0.5,
									borderRadius: '8px',
									border: '1px solid #a7f3d0',
									bgcolor: '#ecfdf5',
									color: '#047857',
									fontSize: 12,
									fontWeight: 500,
									whiteSpace: 'nowrap',
								}}
							>
								<Box
									component='span'
									sx={{ width: 6, height: 6, borderRadius: '50%', bgcolor: '#10b981' }}
								/>
								Доступно
							</Box>
						)}
						{canWrite && !mountedInside && (
							<Button
								size='small'
								disabled={isUnassigning}
								startIcon={
									hasHolder ? (
										<PackageMinusIcon sx={{ fontSize: 14 }} />
									) : (
										<PackageCheckIcon sx={{ fontSize: 14 }} />
									)
								}
								sx={softButtonSx}
								onClick={() => (hasHolder ? handleUnassign() : setAssignOpen(true))}
							>
								{hasHolder ? 'Возврат' : 'Выдать'}
							</Button>
						)}
					</Stack>
				</Box>
			</DetailCard>

			{/* Форма выдачи монтируется заново при каждом открытии, чтобы не
			    показывать значения предыдущей единицы. */}
			{assignOpen && <EquipmentAssignDialog open onClose={() => setAssignOpen(false)} unit={unit} />}
		</>
	)
}
