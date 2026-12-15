import { type FC, useState } from 'react'
import { Box, Button, Stack, Typography } from '@mui/material'
import { ArrowRightLeftIcon, Undo2Icon, UserPlusIcon } from 'lucide-mui'
import { toast } from 'react-toastify'

import { ConfirmDialog } from '@/components/Dialogs/ConfirmDialog'
import { getDate } from '@/utils/date'
import type { ILicense, ILicenseAssignment } from '../types/license'
import { TransferLicenseDialog } from './TransferLicenseDialog'
import { useReturnLicenseAssignmentMutation } from '../licensesApiSlice'
import { hasFreeSeats, licenseHolderLabel } from '../utils/licenseStatus'
import { Loader } from '@/components/Fallback/Loader'
import { softButtonSx } from './detailConsts'
import { DetailCard } from './DetailCard'

// Пилюля статуса выдачи в стиле EquipmentStatusBadge: фон-точка.
const StatusPill: FC<{ active: boolean }> = ({ active }) => {
	const color = active ? '#16a34a' : '#64748b'
	return (
		<Box
			sx={{
				display: 'inline-flex',
				alignItems: 'center',
				gap: 0.75,
				px: 1.25,
				py: 0.5,
				borderRadius: '999px',
				bgcolor: `${color}1a`,
				color,
				whiteSpace: 'nowrap',
				flexShrink: 0,
			}}
		>
			<Box component='span' sx={{ width: 6, height: 6, borderRadius: '50%', bgcolor: color }} />
			<Typography component='span' sx={{ fontSize: '0.75rem', fontWeight: 500, lineHeight: 1 }}>
				{active ? 'Активна' : 'Возвращена'}
			</Typography>
		</Box>
	)
}

type Props = {
	license: ILicense
	assignments: ILicenseAssignment[] | undefined
	isLoading: boolean
	canWrite: boolean
	onAssign: () => void
}

export const LicenseAssignmentsTab: FC<Props> = ({ license, assignments, isLoading, canWrite, onAssign }) => {
	const licenseId = license.id
	const [returnAssignment] = useReturnLicenseAssignmentMutation()
	const [returnTarget, setReturnTarget] = useState<ILicenseAssignment | null>(null)
	const [transferTarget, setTransferTarget] = useState<ILicenseAssignment | null>(null)

	const handleReturn = async () => {
		if (!returnTarget) return
		try {
			await returnAssignment({ id: licenseId, assignmentId: returnTarget.id, body: { comment: '' } }).unwrap()
			toast.success('Выдача возвращена')
		} catch {
			// Ошибку уже показал apiSlice.
		}
		setReturnTarget(null)
	}

	if (isLoading)
		return (
			<Box sx={{ py: 6, display: 'flex', justifyContent: 'center' }}>
				<Loader />
			</Box>
		)

	const open = (assignments ?? []).filter(a => !a.returnedAt)
	const closed = (assignments ?? []).filter(a => a.returnedAt)

	const row = (a: ILicenseAssignment) => (
		<Box
			key={a.id}
			sx={{
				display: 'flex',
				alignItems: 'center',
				gap: 2,
				px: 2,
				py: 1.5,
				border: '1px solid #e9eef5',
				borderRadius: '12px',
				bgcolor: '#fff',
				flexWrap: 'wrap',
				opacity: a.returnedAt ? 0.75 : 1,
			}}
		>
			<Box sx={{ flexGrow: 1, minWidth: 180 }}>
				<Typography sx={{ fontSize: '0.875rem', fontWeight: 600, color: '#111827' }}>
					{licenseHolderLabel(a)}
					{a.seats > 1 && (
						<Typography component='span' sx={{ fontSize: '0.875rem', fontWeight: 500, color: '#6b7280' }}>
							{' · '}
							{a.seats} мест
						</Typography>
					)}
				</Typography>
				<Typography sx={{ fontSize: '0.75rem', color: '#6b7280' }}>
					{[
						a.equipmentName && `Оборудование: ${a.equipmentName}`,
						a.siteName && `Площадка: ${a.siteName}`,
						a.transferredFromHolderName && `Перенесена от: ${a.transferredFromHolderName}`,
						`Выдано: ${getDate(a.assignedAt)}`,
						a.returnedAt && `Возвращено: ${getDate(a.returnedAt)}`,
					]
						.filter(Boolean)
						.join(' · ')}
				</Typography>
				{a.comment && (
					<Typography variant='body2' sx={{ color: '#9ca3af' }}>
						{a.comment}
					</Typography>
				)}
			</Box>
			<StatusPill active={!a.returnedAt} />
			{canWrite && !a.returnedAt && (
				<>
					<Button
						size='small'
						startIcon={<ArrowRightLeftIcon sx={{ fontSize: 14 }} />}
						onClick={() => setTransferTarget(a)}
						sx={softButtonSx}
					>
						Передать
					</Button>
					<Button
						size='small'
						startIcon={<Undo2Icon sx={{ fontSize: 14 }} />}
						onClick={() => setReturnTarget(a)}
						sx={softButtonSx}
					>
						Вернуть
					</Button>
				</>
			)}
		</Box>
	)

	return (
		<Stack spacing={2}>
			<DetailCard
				title={`Кто пользуется (${open.length})`}
				action={
					canWrite && hasFreeSeats(license) ? (
						<Button
							size='small'
							startIcon={<UserPlusIcon sx={{ fontSize: 14 }} />}
							onClick={onAssign}
							sx={softButtonSx}
						>
							Выдать
						</Button>
					) : undefined
				}
			>
				{open.length === 0 && !isLoading ? (
					<Typography variant='body2' sx={{ color: '#6b7280' }}>
						Сейчас лицензия никому не выдана.
					</Typography>
				) : (
					<Stack spacing={1.25}>{open.map(row)}</Stack>
				)}
			</DetailCard>

			{closed.length > 0 && (
				<DetailCard title={`История возвратов (${closed.length})`}>
					<Stack spacing={1.25}>{closed.map(row)}</Stack>
				</DetailCard>
			)}

			<ConfirmDialog
				open={Boolean(returnTarget)}
				title='Возврат выдачи'
				message={`Вернуть места у «${returnTarget ? licenseHolderLabel(returnTarget) : ''}»? Лицензия освободит эти места для других держателей.`}
				confirmLabel='Вернуть'
				onConfirm={handleReturn}
				onCancel={() => setReturnTarget(null)}
			/>

			{transferTarget && (
				<TransferLicenseDialog
					open={Boolean(transferTarget)}
					onClose={() => setTransferTarget(null)}
					license={license}
					assignment={transferTarget}
				/>
			)}
		</Stack>
	)
}
