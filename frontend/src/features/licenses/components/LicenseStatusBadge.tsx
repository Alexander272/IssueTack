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
	license: Pick<ILicense, 'expiresAt' | 'termMonths' | 'isDefective'>
	// Полная фраза с отсчётом («Истекает через 4 дня») — исключение только для
	// мест без даты рядом (карточка диалога выдачи): там фраза — единственный
	// носитель отсчёта, срочность не дублируется.
	singleLine?: boolean
}> = ({ license, singleLine }) => {
	if (license.isDefective) {
		return (
			<Box
				sx={{
					display: 'inline-flex',
					alignItems: 'center',
					gap: 1,
					px: 1.25,
					py: 0.5,
					borderRadius: '999px',
					bgcolor: '#dc26261a',
					color: '#dc2626',
					whiteSpace: 'nowrap',
				}}
			>
				<Box component='span' sx={{ width: 6, height: 6, borderRadius: '50%', bgcolor: '#dc2626', flexShrink: 0 }} />
				<Typography component='span' sx={{ fontSize: '0.75rem', fontWeight: 500, lineHeight: 1 }}>
					Брак
				</Typography>
			</Box>
		)
	}
	const status = licenseStatusOf(license)
	const days = licenseDaysLeft(license)
	// Бейдж отвечает только «каково состояние»: истекающая лицензия — всё ещё
	// «Активна» (зелёный). Срочность живёт один раз под датой с собственным
	// градиентом — два тона про один факт рядом не спорят.
	const displayStatus = status === 'expiring' && !singleLine ? 'active' : status
	let label = LICENSE_STATUS_LABELS[displayStatus]
	if (status === 'expiring' && days !== null && singleLine) label = expiringSoonLabel(days)
	const badgeColor =
		status === 'expiring' && days !== null && singleLine ? expiringSoonColor(days) : STATUS_COLORS[displayStatus]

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
			<Box component='span' sx={{ width: 6, height: 6, borderRadius: '50%', bgcolor: badgeColor, flexShrink: 0 }} />
			<Typography
				component='span'
				sx={{ fontSize: '0.75rem', fontWeight: 500, lineHeight: 1, fontVariantNumeric: 'tabular-nums' }}
			>
				{label}
			</Typography>
		</Box>
	)
}

/**
 * Занятость мест — одна таблица истинности на весь интерфейс (та же, что у
 * фасет-чипа «Без свободных мест» в сводке):
 *   есть свободные места  9/10  — зелёный (можно назначить);
 *   свободных нет         10/10 — янтарный (очередь на закупку/чистку);
 *   перерасход            11/10 — красный (комплаенс).
 * Контейнер без рамки: состояние несут только цвет дроби и бара, иначе колонка
 * мест кричит громче колонки статуса. Variant wide — широкая шкала карточки
 * «Обзора» с подписью свободных мест.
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
	const isFull = freeSeats === 0
	const stateColor = overLimit ? '#dc2626' : isFull ? '#d97706' : '#16a34a'
	const barColor = overLimit ? '#dc2626' : isFull ? '#f59e0b' : '#22c55e'

	if (variant === 'wide') {
		return (
			<Box sx={{ display: 'flex', alignItems: 'center', gap: 1, minWidth: 120 }}>
				<LinearProgress
					variant='determinate'
					value={percent}
					color={overLimit ? 'error' : isFull ? 'warning' : 'success'}
					sx={{ flexGrow: 1, height: 6, borderRadius: 3, bgcolor: '#eef2f7' }}
				/>
				<Typography
					sx={{
						fontSize: '0.75rem',
						fontVariantNumeric: 'tabular-nums',
						color: stateColor,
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
				alignItems: 'stretch',
				justifyContent: 'center',
				minWidth: 64,
				gap: '4px',
			}}
		>
			<Typography
				sx={{
					fontSize: '0.75rem',
					fontWeight: 600,
					fontVariantNumeric: 'tabular-nums',
					color: stateColor,
					lineHeight: 1,
					textAlign: 'center',
				}}
			>
				{usedSeats}/{totalSeats}
			</Typography>
			<Box sx={{ width: '100%', height: 4, bgcolor: '#e2e8f0', borderRadius: '999px', overflow: 'hidden' }}>
				<Box
					sx={{
						width: `${percent}%`,
						height: '100%',
						bgcolor: barColor,
						transition: 'width 0.25s ease, background-color 0.2s',
					}}
				/>
			</Box>
		</Box>
	)
}

/** Чип мест для мобильной карточки — та же таблица истинности, что у SeatsProgress. */
export const SeatsChip: FC<{ license: Pick<ILicense, 'usedSeats' | 'totalSeats'> }> = ({ license }) => {
	const { usedSeats, totalSeats } = license
	const overLimit = totalSeats > 0 && usedSeats > totalSeats
	const full = totalSeats > 0 && usedSeats === totalSeats
	const chipSx = overLimit
		? { bgcolor: '#fee2e2', color: '#b91c1c' }
		: full
			? { bgcolor: '#fef3c7', color: '#b45309' }
			: totalSeats > 0
				? { bgcolor: '#dcfce7', color: '#15803d' }
				: { bgcolor: '#f1f5f9', color: '#475569' }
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
				...chipSx,
				fontVariantNumeric: 'tabular-nums',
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
