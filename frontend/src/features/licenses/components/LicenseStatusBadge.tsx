import type { FC } from 'react'
import { Box, LinearProgress, Typography } from '@mui/material'
import { UsersIcon } from 'lucide-mui'

import { pluralize } from '@/utils/plural'
import type { ILicense, LicenseStatus } from '../types/license'
import {
	LICENSE_STATUS_LABELS,
	expiringSoonColor,
	expiringSoonLabel,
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

export const LicenseStatusBadge: FC<{
	license: Pick<ILicense, 'expiresAt' | 'termMonths'>
	// Одна строка («Истекает через 4 дня») вместо двухстрочной: для широких
	// мест (карточка диалога выдачи), где вторая строка не нужна.
	singleLine?: boolean
}> = ({ license, singleLine }) => {
	const status = licenseStatusOf(license)
	const days = licenseDaysLeft(license)
	const color = STATUS_COLORS[status]
	let label = LICENSE_STATUS_LABELS[status]
	if (status === 'expiring' && days !== null && singleLine) label = expiringSoonLabel(days)
	if (status === 'expired' && days !== null) label += ` · ${-days} дн. назад`
	// Истечение — две строки («Истекает скоро» / «через N дней») с градиентом
	// срочности: <=7 дн. — красный, <=14 — оранжевый, дальше — янтарный.
	// Одной строкой длинный текст не влезал в ячейку, а уменьшать шрифт
	// важного статуса нельзя — поэтому дата уходит на вторую строку.
	const twoLineExpiring = status === 'expiring' && days !== null && !singleLine
	const badgeColor = twoLineExpiring ? expiringSoonColor(days) : color

	return (
		<Box
			sx={{
				display: 'inline-flex',
				alignItems: 'center',
				gap: 1,
				px: 1.25,
				py: 0.5,
				borderRadius: '999px',
				bgcolor: `${badgeColor}1a`,
				color: badgeColor,
				whiteSpace: 'nowrap',
			}}
		>
			<Box
				component='span'
				sx={{
					width: 6,
					height: 6,
					borderRadius: '50%',
					bgcolor: badgeColor,
					flexShrink: 0,
					// mt: twoLineExpiring ? '5px' : undefined,
				}}
			/>
			<Typography
				component='span'
				sx={{ fontSize: '0.75rem', fontWeight: 500, lineHeight: twoLineExpiring ? 1.3 : 1, fontVariantNumeric: 'tabular-nums' }}
			>
				{twoLineExpiring ? (
					<>
						<Box component='span' sx={{ display: 'block', whiteSpace: 'nowrap' }}>
							{LICENSE_STATUS_LABELS.expiring}
						</Box>
						<Box
							component='span'
							sx={{ display: 'block', whiteSpace: 'nowrap', textAlign: 'center', fontWeight: 'bold' }}
						>
							{days} {pluralize(days, ['день', 'дня', 'дней'])}
						</Box>
					</>
				) : (
					label
				)}
			</Typography>
		</Box>
	)
}

/**
 * Прогресс занятых мест — по дизайну TaskProgressBar подзадач: компактный
 * чип с дробью сверху и тонкой полосой снизу. Полностью занятая лицензия —
 * норма (зелёный «complete», как у подзадач), красная — только превышение.
 * Вариант wide — широкая шкала карточки «Обзора» с подписью свободных мест.
 */
export const SeatsProgress: FC<{
	license: Pick<ILicense, 'usedSeats' | 'totalSeats'>
	variant?: 'chip' | 'wide'
	/** Показывать «N свободно» рядом с дробью (широкая шкала карточки). */
	showFreeHint?: boolean
}> = ({ license, variant = 'chip', showFreeHint }) => {
	const { usedSeats, totalSeats } = license
	if (totalSeats <= 0) {
		return <Typography sx={{ fontSize: '0.875rem', color: '#6b7280' }}>{usedSeats} выдач</Typography>
	}
	const percent = Math.min(100, Math.round((usedSeats / totalSeats) * 100))
	const freeSeats = totalSeats - usedSeats
	const overLimit = freeSeats < 0
	const isComplete = freeSeats === 0

	if (variant === 'wide') {
		return (
			<Box sx={{ display: 'flex', alignItems: 'center', gap: 1, minWidth: 120 }}>
				<LinearProgress
					variant='determinate'
					value={percent}
					color={overLimit ? 'error' : 'primary'}
					sx={{ flexGrow: 1, height: 6, borderRadius: 3, bgcolor: '#eef2f7' }}
				/>
				<Typography
					sx={{
						fontSize: '0.75rem',
						fontVariantNumeric: 'tabular-nums',
						color: overLimit ? '#b91c1c' : freeSeats > 0 && freeSeats <= 3 ? '#16a34a' : '#4b5563',
						whiteSpace: 'nowrap',
					}}
				>
					{usedSeats}/{totalSeats}
					{showFreeHint && freeSeats > 0 && (
						<Box component='span' sx={{ color: '#16a34a', fontWeight: 600 }}>
							{` · ${freeSeats} ${pluralize(freeSeats, ['свободно', 'свободных места', 'свободных мест'])}`}
						</Box>
					)}
				</Typography>
			</Box>
		)
	}

	return (
		<Box
			sx={{
				display: 'inline-flex',
				flexDirection: 'column',
				alignItems: 'center',
				justifyContent: 'center',
				minWidth: 64,
				height: 28,
				px: 1,
				bgcolor: isComplete ? '#ecfdf5' : '#f8fafc',
				border: '1px solid',
				borderColor: overLimit ? '#fecaca' : isComplete ? '#a7f3d0' : '#e2e8f0',
				borderRadius: '6px',
			}}
		>
			<Typography
				sx={{
					fontSize: '0.7rem',
					fontWeight: 600,
					fontVariantNumeric: 'tabular-nums',
					color: overLimit ? '#b91c1c' : isComplete ? '#047857' : '#334155',
					lineHeight: 1,
					mb: '4px',
				}}
			>
				{usedSeats}/{totalSeats}
			</Typography>
			<Box sx={{ width: '100%', height: 3, bgcolor: '#cbd5e1', borderRadius: '999px', overflow: 'hidden' }}>
				<Box
					sx={{
						width: `${percent}%`,
						height: '100%',
						bgcolor: overLimit ? '#dc2626' : isComplete ? '#10b981' : '#3b82f6',
						transition: 'width 0.25s ease, background-color 0.2s',
					}}
				/>
			</Box>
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
