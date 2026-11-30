import { type FC } from 'react'
import { Box, Chip, Stack, Typography } from '@mui/material'
import dayjs from 'dayjs'
import { PackageMinusIcon, PlusIcon, RefreshCwIcon } from 'lucide-mui'

import { Loader } from '@/components/Fallback/Loader'
import { EQUIPMENT_UNIT_LABELS, type IEquipment } from '../../types/equipment'
import { useGetEquipmentStockQuery } from '../../equipmentApiSlice'
import { DetailCard } from './DetailCard'
import { EmptyState } from './EmptyState'

type Props = {
	unit: IEquipment
}

// Вкладка движений остатка. Журнал читается отдельным эндпоинтом: он хранит
// количество операции и остаток сразу после неё, а не только снимок события.
export const StockTab: FC<Props> = ({ unit }) => {
	const { data, isLoading } = useGetEquipmentStockQuery(unit.id)
	const stock = data?.data
	const movements = stock?.movements ?? []
	const unitLabel = EQUIPMENT_UNIT_LABELS[unit.unit]

	return (
		<Stack spacing={2}>
			<DetailCard title='Текущий остаток' divided>
				<Box sx={{ display: 'flex', alignItems: 'baseline', gap: 1 }}>
					<Typography sx={{ fontSize: 28, fontWeight: 700, color: '#0f172a' }}>
						{stock?.quantity ?? unit.quantity}
					</Typography>
					<Typography sx={{ fontSize: 14, color: '#64748b' }}>{unitLabel}</Typography>
				</Box>
			</DetailCard>

			<DetailCard title='Движения' divided>
				{isLoading && !stock ? (
					<Loader />
				) : movements.length === 0 ? (
					<EmptyState icon={PlusIcon} title='Движений ещё нет' hint='Приход и списание появятся здесь' />
				) : (
					<Stack spacing={1}>
						{movements.map(movement => {
							const income = movement.movementType === 'income'
							const adjustment = movement.movementType === 'adjustment'
							const Icon = adjustment ? RefreshCwIcon : income ? PlusIcon : PackageMinusIcon
							const color = adjustment ? '#ca8a04' : income ? '#16a34a' : '#dc2626'
							const bg = adjustment ? '#fef3c7' : income ? '#dcfce7' : '#fee2e2'
							const sign = adjustment ? '±' : income ? '+' : '−'
							return (
								<Box
									key={movement.id}
									sx={{
										display: 'flex',
										gap: 1.5,
										alignItems: 'flex-start',
										p: 1.5,
										border: '1px solid #eef2f6',
										borderRadius: '10px',
									}}
								>
									<Box
										sx={{
											width: 32,
											height: 32,
											borderRadius: '8px',
											flexShrink: 0,
											display: 'flex',
											alignItems: 'center',
											justifyContent: 'center',
											bgcolor: bg,
											color,
										}}
									>
										<Icon sx={{ fontSize: 18 }} />
									</Box>
									<Box sx={{ minWidth: 0, flex: 1 }}>
										<Stack direction='row' spacing={1} sx={{ alignItems: 'center', flexWrap: 'wrap', gap: 0.75 }}>
											<Typography sx={{ fontSize: 14, fontWeight: 600, color: '#0f172a' }}>
												{adjustment ? 'Корректировка' : income ? 'Приход' : 'Списание'}
											</Typography>
											<Chip
												size='small'
												variant='outlined'
												label={`${sign}${movement.quantity} ${unitLabel}`}
												sx={{ height: 22, fontSize: 12 }}
											/>
											<Typography variant='caption' sx={{ color: '#94a3b8' }}>
												{dayjs(movement.createdAt).format('DD.MM.YYYY HH:mm')}
											</Typography>
										</Stack>
										{movement.userName && (
											<Typography variant='caption' sx={{ color: '#64748b' }}>
												{movement.userName}
											</Typography>
										)}
										{movement.reason && (
											<Typography sx={{ fontSize: 13, color: '#475569', mt: 0.5 }}>
												{movement.reason}
											</Typography>
										)}
									</Box>
									<Typography variant='caption' sx={{ color: '#94a3b8', flexShrink: 0 }}>
										остаток {movement.quantityAfter} {unitLabel}
									</Typography>
								</Box>
							)
						})}
					</Stack>
				)}
			</DetailCard>
		</Stack>
	)
}
