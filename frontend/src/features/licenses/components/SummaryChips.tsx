import type { FC } from 'react'
import { Box, Button, Tooltip } from '@mui/material'

import type { LicenseFocus, ILicenseStats } from '../types/license'
import { EXPIRING_SOON_DAYS } from '../utils/licenseStatus'

type Props = {
	stats: ILicenseStats
	focus: LicenseFocus
	onFocusChange: (focus: LicenseFocus) => void
}

type ChipDef = {
	value: LicenseFocus
	label: string
	count: number
	// Тон счётчика в неактивном чипе — те же цвета, что у бейджей в строках.
	counterColor: string
	tooltip: string
}

// Строка сводки реестра — фасет-фильтр «на что смотреть»: активен ровно один
// чип, клик по «Всего» или повторный по активному сбрасывает фасет. Счётчики
// фасетные (приходят из статистики по текущему поиску/площадке, без фасета),
// поэтому чип показывает, что увидишь после клика прямо сейчас. Нулевые чипы
// видны (это хорошая новость), но не кликабельны — пустой список ни к чему.
export const SummaryChips: FC<Props> = ({ stats, focus, onFocusChange }) => {
	const chips: ChipDef[] = [
		{
			value: 'all',
			label: 'Всего',
			count: stats.total,
			counterColor: '#0f172a',
			tooltip: 'Все лицензии с учётом текущего поиска и площадки',
		},
		{
			value: 'soon',
			label: 'Истекают скоро',
			count: stats.expiringSoon,
			counterColor: '#d97706',
			tooltip: `Срок истекает в окне «сегодня … +${EXPIRING_SOON_DAYS} дн.» (то же окно, что у напоминаний); бессрочные не считаются`,
		},
		{
			value: 'expired',
			label: 'Истекло',
			count: stats.expired,
			counterColor: '#dc2626',
			tooltip: 'Срок уже прошёл — дата окончания раньше сегодняшнего дня',
		},
		{
			value: 'nofree',
			label: 'Без свободных мест',
			count: stats.noFreeSeats,
			counterColor: stats.overLimit > 0 ? '#dc2626' : '#d97706',
			tooltip:
				stats.overLimit > 0
					? `Задан лимит мест и все места заняты; из них с перерасходом: ${stats.overLimit}`
					: 'Задан лимит мест и все места заняты — очередь на докупку/чистку',
		},
		{
			value: 'notactivated',
			label: 'Не активированы',
			count: stats.pending,
			counterColor: '#64748b',
			tooltip: 'Куплены, но срок не запущен: задан срок от активации, даты окончания ещё нет',
		},
	]

	const handleClick = (value: LicenseFocus) => onFocusChange(focus === value || value === 'all' ? 'all' : value)

	return (
		<Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 0.75 }}>
			{chips.map(chip => {
				const active = focus === chip.value
				const disabled = chip.count === 0 && !active
				return (
					<Tooltip key={chip.value} title={chip.tooltip} placement='top'>
						{/* span вокруг кнопки: тултип должен работать и у disabled-нулей. */}
						<span>
							<Button
								size='small'
								disabled={disabled}
								onClick={() => handleClick(chip.value)}
								sx={{
									display: 'inline-flex',
									alignItems: 'center',
									gap: 0.75,
									px: 1.5,
									py: 0.5,
									borderRadius: '999px',
									border: '1px solid',
									borderColor: active ? '#2563eb' : '#e2e8f0',
									bgcolor: active ? '#2563eb' : '#fff',
									color: active ? '#fff' : '#334155',
									fontSize: '0.8125rem',
									fontWeight: 500,
									lineHeight: 1,
									textTransform: 'none',
									boxShadow: 'none',
									'&:hover': {
										bgcolor: active ? '#1d4ed8' : '#f8fafc',
										borderColor: active ? '#1d4ed8' : '#cbd5e1',
										boxShadow: 'none',
									},
									'&.Mui-disabled': {
										bgcolor: '#f8fafc',
										borderColor: '#e5e7eb',
										color: '#94a3b8',
										cursor: 'default',
									},
								}}
							>
								{chip.label}
								<Box
									component='span'
									sx={{
										fontFamily: 'monospace',
										fontWeight: 700,
										fontVariantNumeric: 'tabular-nums',
										lineHeight: 1,
										fontSize: '0.8125rem',
										color: active ? '#fff' : disabled ? '#94a3b8' : chip.counterColor,
									}}
								>
									{chip.count}
								</Box>
							</Button>
						</span>
					</Tooltip>
				)
			})}
		</Box>
	)
}
