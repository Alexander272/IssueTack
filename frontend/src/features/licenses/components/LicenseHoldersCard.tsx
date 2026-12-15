import type { FC } from 'react'
import { Box, Button, Stack, Typography } from '@mui/material'
import { PackageCheckIcon, UsersIcon } from 'lucide-mui'

import { pluralize } from '@/utils/plural'
import type { ILicense, ILicenseAssignment } from '../types/license'
import { licenseHolderLabel } from '../utils/licenseStatus'
import { LICENSE_ACCENT, sectionLabelSx, softButtonSx } from './detailConsts'
import { DetailCard } from './DetailCard'
import { SeatsProgress } from './LicenseStatusBadge'

type Props = {
	license: ILicense
	assignments: ILicenseAssignment[]
	canWrite: boolean
	onAssign: () => void
}

// Блок про держателей — зеркало HolderCard оборудования: плитка 40px, подпись
// секции, основная строка (все, кто пользуется), строка места/мест и справа
// бейдж доступности с кнопкой «Выдать». Сами выдачи со списком и возвратами —
// на соседней вкладке.
export const LicenseHoldersCard: FC<Props> = ({ license, assignments, canWrite, onAssign }) => {
	const openHolders = assignments.filter(a => !a.returnedAt)
	const hasHolders = openHolders.length > 0
	const freeSeats = license.totalSeats > 0 ? Math.max(0, license.totalSeats - license.usedSeats) : null

	const holdersLabel = openHolders
		.map(a => `${licenseHolderLabel(a)}${a.seats > 1 ? ` (${a.seats} мест)` : ''}`)
		.join(', ')

	const subline = [
		license.siteName || null,
		license.totalSeats > 0
			? `занято ${license.usedSeats} из ${license.totalSeats} мест`
			: `выдач: ${license.usedSeats}`,
	]
		.filter(Boolean)
		.join(' · ')

	const pillSx = (kind: 'available' | 'full') =>
		({
			display: 'inline-flex',
			alignItems: 'center',
			gap: 0.75,
			px: 1.25,
			py: 0.5,
			borderRadius: '8px',
			fontSize: 12,
			fontWeight: 500,
			whiteSpace: 'nowrap',
			border:
				kind === 'available' ? '1px solid #a7f3d0' : '1px solid #fde68a',
			bgcolor: kind === 'available' ? '#ecfdf5' : '#fef3c7',
			color: kind === 'available' ? '#047857' : '#b45309',
		}) as const

	return (
		<DetailCard>
			<Box
				sx={{
					display: 'flex',
					alignItems: 'center',
					justifyContent: 'space-between',
					gap: 2,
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
							...(hasHolders
								? { bgcolor: `${LICENSE_ACCENT}1a`, color: LICENSE_ACCENT }
								: { bgcolor: '#f1f5f9', color: '#64748b' }),
						}}
					>
						<UsersIcon sx={{ fontSize: 20 }} />
					</Box>
					<Box sx={{ minWidth: 0 }}>
						<Typography sx={sectionLabelSx}>{hasHolders ? 'Пользуются' : 'Свободна'}</Typography>
						<Typography sx={{ fontSize: 14, fontWeight: 600, color: '#0f172a' }} noWrap>
							{hasHolders ? holdersLabel : 'Никто не пользуется'}
						</Typography>
						<Typography sx={{ fontSize: 12, color: '#64748b' }} noWrap>
							{subline}
						</Typography>
					</Box>
				</Box>

				<Stack direction='row' spacing={1} sx={{ alignItems: 'center', flexShrink: 0, ml: 'auto', flexWrap: 'wrap' }}>
					{freeSeats !== null && freeSeats > 0 && (
						<Box component='span' sx={pillSx('available')}>
							<Box component='span' sx={{ width: 6, height: 6, borderRadius: '50%', bgcolor: '#10b981' }} />
							Доступно: {freeSeats} {pluralize(freeSeats, ['место', 'места', 'мест'])}
						</Box>
					)}
					{freeSeats === 0 && (
						<Box component='span' sx={pillSx('full')}>
							<Box component='span' sx={{ width: 6, height: 6, borderRadius: '50%', bgcolor: '#d97706' }} />
							Мест нет
						</Box>
					)}
					{canWrite && freeSeats !== 0 && (
						<Button
							size='small'
							startIcon={<PackageCheckIcon sx={{ fontSize: 14 }} />}
							sx={softButtonSx}
							onClick={onAssign}
						>
							Выдать
						</Button>
					)}
				</Stack>
			</Box>

			{license.totalSeats > 0 && (
				<Box sx={{ mt: 2, maxWidth: 360 }}>
					<SeatsProgress license={license} />
				</Box>
			)}
		</DetailCard>
	)
}
