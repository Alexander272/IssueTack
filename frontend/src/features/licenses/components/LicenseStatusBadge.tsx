import type { FC } from 'react'
import { Box, LinearProgress, Typography } from '@mui/material'
import { UsersIcon } from 'lucide-mui'

import type { ILicense, LicenseStatus } from '../types/license'
import {
	LICENSE_STATUS_LABELS,
	licenseDaysLeft,
	licenseStatusOf,
} from '../utils/licenseStatus'

// Цвета статусов — как у EquipmentStatusBadge: тонированный фон + точка.
const STATUS_COLORS: Record<LicenseStatus, string> = {
	active: '#16a34a',
	expiring: '#d97706',
	expired: '#dc2626',
	perpetual: '#64748b',
	pending: '#64748b',
}

export const LicenseStatusBadge: FC<{ license: Pick<ILicense, 'expiresAt' | 'termMonths'> }> = ({ license }) => {
	const status = licenseStatusOf(license)
	const days = licenseDaysLeft(license)
	const color = STATUS_COLORS[status]
	let label = LICENSE_STATUS_LABELS[status]
	if (status === 'expired' && days !== null) label += ` · ${-days} дн. назад`
	// «Истекает скоро · через N дн.» в одну строку не влезает в ячейку таблицы —
	// показываем двумя строками внутри пилюли.
	const twoLineExpiring = status === 'expiring' && days !== null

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
			}}
		>
			<Box component='span' sx={{ width: 6, height: 6, borderRadius: '50%', bgcolor: color, flexShrink: 0 }} />
			<Typography component='span' sx={{ fontSize: '0.75rem', fontWeight: 500, lineHeight: twoLineExpiring ? 1.3 : 1 }}>
				{twoLineExpiring ? (
					<>
						<Box component='span' sx={{ display: 'block', whiteSpace: 'nowrap' }}>
							{LICENSE_STATUS_LABELS.expiring}
						</Box>
						<Box component='span' sx={{ display: 'block', whiteSpace: 'nowrap' }}>
							через {days} дн.
						</Box>
					</>
				) : (
					label
				)}
			</Typography>
		</Box>
	)
}

/** Прогресс занятых мест для ячейки таблицы: тонкая полоса + «used/total». */
export const SeatsProgress: FC<{ license: Pick<ILicense, 'usedSeats' | 'totalSeats'> }> = ({ license }) => {
	const { usedSeats, totalSeats } = license
	if (totalSeats <= 0) {
		return (
			<Typography sx={{ fontSize: '0.875rem', color: '#6b7280' }}>
				{usedSeats} выдач
			</Typography>
		)
	}
	const percent = Math.min(100, Math.round((usedSeats / totalSeats) * 100))
	return (
		<Box sx={{ display: 'flex', alignItems: 'center', gap: 1, minWidth: 120 }}>
			<LinearProgress
				variant='determinate'
				value={percent}
				color={usedSeats >= totalSeats ? 'error' : percent >= 80 ? 'warning' : 'primary'}
				sx={{ flexGrow: 1, height: 6, borderRadius: 3, bgcolor: '#eef2f7' }}
			/>
			<Typography
				sx={{ fontFamily: 'monospace', fontSize: '0.75rem', color: '#4b5563', whiteSpace: 'nowrap' }}
			>
				{usedSeats}/{totalSeats}
			</Typography>
		</Box>
	)
}

/** Чип мест для мобильной карточки — в духе QuantityChip оборудования. */
export const SeatsChip: FC<{ license: Pick<ILicense, 'usedSeats' | 'totalSeats'> }> = ({ license }) => {
	const { usedSeats, totalSeats } = license
	const full = totalSeats > 0 && usedSeats >= totalSeats
	return (
		<Box
			component='span'
			sx={{
				display: 'inline-flex',
				alignItems: 'center',
				gap: 0.5,
				px: 1,
				py: 0.25,
				borderRadius: '999px',
				fontSize: '0.7rem',
				fontWeight: 600,
				bgcolor: full ? '#fef3c7' : '#eff6ff',
				color: full ? '#b45309' : '#2563eb',
				maxWidth: '100%',
				overflow: 'hidden',
				textOverflow: 'ellipsis',
				whiteSpace: 'nowrap',
			}}
		>
			<UsersIcon sx={{ fontSize: 12 }} />
			{totalSeats > 0 ? `${usedSeats}/${totalSeats} мест` : `${usedSeats} выдач`}
		</Box>
	)
}
