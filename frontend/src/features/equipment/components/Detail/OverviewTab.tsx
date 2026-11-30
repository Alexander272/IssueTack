import { useState, type FC } from 'react'
import { Box, Button, Stack, Typography } from '@mui/material'
import { PackageIcon, PlusIcon, PrinterIcon } from 'lucide-mui'

import type { IEquipment } from '../../types/equipment'
import { EQUIPMENT_UNIT_LABELS, canBePart } from '../../types/equipment'
import {
	useGetEquipmentChildrenQuery,
	useGetEquipmentCompositionQuery,
	useGetEquipmentQuery,
} from '../../equipmentApiSlice'
import { PermRules } from '@/features/access/constants/permissions'
import { useCheckPermissions } from '@/features/access/hooks/checkPerms'
import { EquipmentCompositionDialog, EquipmentPartsDialog } from '../Dialogs'
import { DetailCard } from './DetailCard'
import { InventoryLabel, InventoryLabelPrint } from './InventoryLabel'
import { softButtonSx } from './consts'
import { EmptyState } from './EmptyState'
import { EquipmentTasks } from './EquipmentTasks'
import { HolderCard } from './HolderCard'
import { MemberCard } from './MemberCard'

const fmtDate = (d: string | null) => (d ? new Date(`${d}T00:00:00`).toLocaleDateString('ru-RU') : '—')

// Характеристики — плоский список пар; артикулы показываем моноширинной плашкой.
// Дат покупки/гарантии у комплекта нет: их нет ни в форме создания, ни в форме
// правки, поэтому в карточке они не показываются (сами колонки в БД не трогаем).
// После штатных полей идут свободные характеристики из specs — их заводят в
// форме списком пар; ключ становится подписью, значение — строкой справа.
const specsOf = (unit: IEquipment) => [
	{ label: 'Производитель', value: unit.vendor || '—' },
	{ label: 'Модель', value: unit.model || '—' },
	// У количественной позиции нет ни серийного, ни инвентарного номера: она
	// не физическая единица и не выдаётся в пользование.
	...(unit.quantityTracked
		? []
		: [
				{ label: 'Серийный номер', value: unit.serialNumber ?? '—', mono: true },
				{ label: 'Инвентарный номер', value: unit.inventoryNumber ?? '—', mono: true },
			]),
	{
		label: 'Место',
		value: [unit.siteName, unit.locationName].filter(Boolean).join(' · ') || '—',
	},
	{ label: 'Магазин', value: unit.shop || '—' },
	{ label: 'Номер заказа', value: unit.orderNumber ?? '—', mono: true },
	...(unit.isKit || unit.quantityTracked
		? []
		: [
				{ label: 'Дата покупки', value: fmtDate(unit.purchaseDate) },
				{ label: 'Ввод в эксплуатацию', value: fmtDate(unit.commissionedAt) },
				{ label: 'Гарантия до', value: fmtDate(unit.warrantyUntil) },
				{ label: 'Срок эксплуатации до', value: fmtDate(unit.serviceLifeUntil) },
			]),
	...Object.entries(unit.specs ?? {}).map(([label, value]) => ({ label, value: String(value ?? '') || '—' })),
]

type Props = {
	unit: IEquipment
	onOpenUnit: (id: string) => void
}

// Вкладка «Обзор»: карточки держателя/места, характеристик, состава и заявок. Состав и
// его диалоги вкладка держит сама — это её собственный контекст, контейнеру
// модалки он не нужен.
export const OverviewTab: FC<Props> = ({ unit, onOpenUnit }) => {
	const canWrite = useCheckPermissions({ anyOf: [PermRules.Equipment.Write] })
	const [compositionOpen, setCompositionOpen] = useState(false)
	const [partsOpen, setPartsOpen] = useState(false)
	// Не булев флаг, а счётчик: печать перезапускается с ремаунта слоя, поэтому
	// повторное нажатие «Печать» сработает, даже если браузер не прислал afterprint.
	const [printNonce, setPrintNonce] = useState<number | null>(null)
	const isKit = unit.isKit
	const isUnit = !isKit && !canBePart(unit.typeKind)
	// Установленность — это физический родитель (parent_id) или членство в
	// комплекте (kit_id), а не категория типа: членом комплекта может быть
	// единица любого типа (мышь, сумка), и она тоже показывает, где находится.
	const installed = !isKit && Boolean(unit.parentId || unit.kitId)

	// Для логического члена комплекта физического родителя нет — хозяина ищем по kit_id.
	const { data: parentData } = useGetEquipmentQuery(unit.parentId ?? '', { skip: !unit.parentId })
	const { data: kitHostData } = useGetEquipmentQuery(unit.kitId ?? '', { skip: !unit.kitId })
	const host = parentData?.data ?? kitHostData?.data ?? null

	// У комплектующего/расходника состава быть не может — детей не запрашиваем.
	const { data: childrenData } = useGetEquipmentChildrenQuery(unit.id, { skip: !isUnit })
	const { data: compositionData } = useGetEquipmentCompositionQuery(unit.id, { skip: !isKit })
	const members = isKit ? (compositionData?.data ?? []) : (childrenData?.data ?? [])

	const holderTitle = unit.parentId ? 'Установлен в' : 'В составе комплекта'

	return (
		<>
			<Stack spacing={2}>
				{unit.quantityTracked ? (
					<DetailCard title='Остаток' divided>
						<Box sx={{ display: 'flex', alignItems: 'baseline', gap: 1 }}>
							<Typography sx={{ fontSize: 28, fontWeight: 700, color: '#0f172a' }}>
								{unit.quantity}
							</Typography>
							<Typography sx={{ fontSize: 14, color: '#64748b' }}>
								{EQUIPMENT_UNIT_LABELS[unit.unit]}
							</Typography>
						</Box>
						<Typography variant='caption' sx={{ color: 'text.secondary' }}>
							Позиция учитывается количеством: приход и списание — в меню «Действия», журнал — на
							вкладке «Движения».
						</Typography>
					</DetailCard>
				) : installed && host ? (
					<DetailCard title={holderTitle}>
						<MemberCard unit={host} onOpen={onOpenUnit} />
					</DetailCard>
				) : (
					<HolderCard unit={unit} />
				)}

				<DetailCard title='Технические характеристики' divided>
					<Box sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr', sm: '1fr 1fr' }, columnGap: 4 }}>
						{specsOf(unit).map(spec => (
							<Box
								key={spec.label}
								sx={{
									display: 'flex',
									alignItems: 'center',
									justifyContent: 'space-between',
									gap: 2,
									py: 0.75,
								}}
							>
								<Typography sx={{ fontSize: 14, color: '#64748b' }}>{spec.label}</Typography>
								{spec.mono ? (
									<Box
										component='span'
										sx={{
											fontFamily: 'monospace',
											fontSize: 12,
											color: '#334155',
											bgcolor: '#f1f5f9',
											px: 0.75,
											py: 0.25,
											borderRadius: '6px',
										}}
									>
										{spec.value}
									</Box>
								) : (
									<Typography
										sx={{ fontSize: 14, fontWeight: 500, color: '#0f172a', textAlign: 'right' }}
									>
										{spec.value}
									</Typography>
								)}
							</Box>
						))}
					</Box>
				</DetailCard>

				{unit.inventoryNumber && (
					<DetailCard
						title='Инвентарная этикетка'
						divided
						action={
							<Button
								size='small'
								startIcon={<PrinterIcon sx={{ fontSize: 14 }} />}
								sx={softButtonSx}
								onClick={() => setPrintNonce(n => (n ?? 0) + 1)}
							>
								Печать
							</Button>
						}
					>
						<InventoryLabel name={unit.name} inventoryNumber={unit.inventoryNumber} />
					</DetailCard>
				)}

				{unit.notes && (
					<DetailCard title='Примечание'>
						<Typography sx={{ fontSize: 14, color: '#334155', whiteSpace: 'pre-wrap' }}>
							{unit.notes}
						</Typography>
					</DetailCard>
				)}

				{(isKit || isUnit) && (
					<DetailCard
						title={isKit ? 'Состав комплекта' : 'Комплектующие'}
						action={
							canWrite && (
								<Button
									size='small'
									startIcon={<PlusIcon sx={{ fontSize: 14 }} />}
									sx={softButtonSx}
									onClick={() => (isKit ? setCompositionOpen(true) : setPartsOpen(true))}
								>
									Изменить состав
								</Button>
							)
						}
					>
						{members.length === 0 ? (
							<EmptyState
								icon={PackageIcon}
								title={isKit ? 'Комплект пуст' : 'Составных частей нет'}
								hint={
									isKit
										? 'Добавьте комплектующие в состав комплекта'
										: 'Прикрепите комплектующие к устройству'
								}
							/>
						) : (
							<Stack spacing={1}>
								{members.map(m => (
									<MemberCard key={m.id} unit={m} onOpen={onOpenUnit} />
								))}
							</Stack>
						)}
					</DetailCard>
				)}

				{!unit.isKit && <EquipmentTasks unit={unit} />}
			</Stack>

			{/* Диалоги состава открываются из вкладки — её собственный контекст. */}
			{isKit && compositionOpen && (
				<EquipmentCompositionDialog open onClose={() => setCompositionOpen(false)} unit={unit} />
			)}
			{!isKit && partsOpen && <EquipmentPartsDialog open onClose={() => setPartsOpen(false)} unit={unit} />}
			{printNonce !== null && unit.inventoryNumber && (
				<InventoryLabelPrint key={printNonce} unit={unit} onClose={() => setPrintNonce(null)} />
			)}
		</>
	)
}
