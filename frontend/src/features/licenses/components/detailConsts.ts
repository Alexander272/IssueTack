import type { Theme } from '@mui/material'
import { MonitorIcon, UserIcon, UsersIcon } from 'lucide-mui'

// Чип «+N» (остаток списка) — один-в-один бейдж из SelectWithFilter:
// primary-тинт, полупрозрачная рамка, прямоугольный (borderRadius 1).
export const plusCountChipSx = (t: Theme) =>
	({
		display: 'inline-flex',
		alignItems: 'center',
		justifyContent: 'center',
		height: 22,
		px: 0.75,
		borderRadius: 1,
		bgcolor: t.palette.primary.main + '14',
		color: 'primary.main',
		border: '1px solid',
		borderColor: t.palette.primary.main + '33',
		fontSize: 12,
		fontWeight: 600,
		lineHeight: 1,
		whiteSpace: 'nowrap',
		flexShrink: 0,
	}) as const

// Подпись секции и кнопки секций — те же значения, что в деталях оборудования
// (features/equipment/components/Detail/consts.ts): визуальный язык разделов
// один, поэтому и константы те же, только локальные для фичи лицензий.
export const sectionLabelSx = {
	fontSize: 12,
	fontWeight: 700,
	letterSpacing: '0.06em',
	textTransform: 'uppercase' as const,
	color: '#94a3b8',
}

export const softButtonSx = {
	borderRadius: '10px',
	textTransform: 'none' as const,
	fontSize: 12,
	fontWeight: 600,
	px: 1.5,
	py: 0.5,
	minWidth: 0,
	border: '1px solid #7b9fee',
	bgcolor: '#f8fafd',
	color: '#2563eb',
	'&:hover': { bgcolor: '#e5f0ff' },
}

export const solidButtonSx = {
	...softButtonSx,
	border: '1px solid #2563eb',
	bgcolor: '#2563eb',
	color: '#fff',
	'&:hover': { bgcolor: '#2564ebc7' },
}

// Акцент лицензий в иконных плитках строк/карточек (индиго — как у комплектов
// оборудования фиолетовый, но свой для раздела).
export const LICENSE_ACCENT = '#6366f1'

// Пилюля «мест нет» вместо disabled-кнопки с тултипом: на мобильных тултип
// не работает, а статус должен читаться без наведения.
export const fullSeatsBadgeSx = {
	display: 'inline-flex',
	alignItems: 'center',
	gap: 0.75,
	px: 1.25,
	py: 0.5,
	borderRadius: '999px',
	fontSize: 12,
	fontWeight: 500,
	whiteSpace: 'nowrap' as const,
	border: '1px solid #fde68a',
	bgcolor: '#fef3c7',
	color: '#b45309',
} as const

// Типы держателя: иконка и цвет плитки — в строках выдач и в реестре.
export const HOLDER_KIND_META = {
	employee: { Icon: UserIcon, color: LICENSE_ACCENT },
	free: { Icon: UsersIcon, color: '#8b5cf6' },
	device: { Icon: MonitorIcon, color: '#64748b' },
} as const
