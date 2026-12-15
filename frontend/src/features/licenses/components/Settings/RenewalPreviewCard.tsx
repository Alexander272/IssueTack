import type { FC } from 'react'
import { Box, Typography } from '@mui/material'
import { EyeIcon } from 'lucide-mui'

type Props = {
	enabled: boolean
	daysBefore: number
	priority: string
	categoryName: string
	title: string
	description: string
	skipAutoRenew: boolean
}

// Образец заявки на продление на живых значениях формы настроек и фиктивной
// лицензии из мокапа — заголовок/текст с подстановкой тех же токенов, что
// подставляет бэкенд ({license} {vendor} {expiresAt} {site} {seats} {daysLeft} {holders}).
const SAMPLE = {
	license: 'Microsoft 365 Business',
	vendor: 'Microsoft',
	expiresAt: '15.01.2027',
	site: 'Центральный офис',
	seats: '23/25',
	holders: 'Иванов Иван Иванович, Петров Пётр Петрович, Сидорова Анна Сергеевна',
}

const PRIORITY_STYLES: Record<string, { label: string; bgcolor: string; color: string }> = {
	low: { label: 'Низкий приоритет', bgcolor: '#e0f2fe', color: '#0369a1' },
	medium: { label: 'Средний приоритет', bgcolor: '#fffbeb', color: '#b45309' },
	high: { label: 'Высокий приоритет', bgcolor: '#fee2e2', color: '#b91c1c' },
	urgent: { label: 'Критичный приоритет', bgcolor: '#ede9fe', color: '#6d28d9' },
}

const badgeSx = (bgcolor: string, color: string) =>
	({
		display: 'inline-flex',
		alignItems: 'center',
		px: 1,
		py: 0.25,
		borderRadius: '999px',
		bgcolor,
		color,
		fontSize: 11,
		fontWeight: 600,
		whiteSpace: 'nowrap',
	}) as const

export const RenewalPreviewCard: FC<Props> = ({
	enabled,
	daysBefore,
	priority,
	categoryName,
	title,
	description,
	skipAutoRenew,
}) => {
	const days = Number.isFinite(daysBefore) && daysBefore > 0 ? Math.round(daysBefore) : 30
	const fill = (text: string) =>
		text
			.replaceAll('{license}', SAMPLE.license)
			.replaceAll('{vendor}', SAMPLE.vendor)
			.replaceAll('{expiresAt}', SAMPLE.expiresAt)
			.replaceAll('{site}', SAMPLE.site)
			.replaceAll('{seats}', SAMPLE.seats)
			.replaceAll('{daysLeft}', String(days))
			.replaceAll('{holders}', SAMPLE.holders)

	const previewTitle = title.trim() ? fill(title) : `Обновить лицензию: ${SAMPLE.license} (${SAMPLE.vendor})`
	const previewBody = description.trim()
		? fill(description)
		: `Лицензия «${SAMPLE.license}» (${SAMPLE.vendor}) истекает ${SAMPLE.expiresAt}.\nПлощадка: ${SAMPLE.site}. Мест занято: ${SAMPLE.seats}.\nВыдана: ${SAMPLE.holders}.\nПосле продления обновите дату окончания в карточке лицензии.`

	const priorityStyle = PRIORITY_STYLES[priority]

	const ruleNote = !enabled
		? 'Автоматическое создание задач сейчас отключено.'
		: `Заявка будет создана за ${days} дн. до окончания срока` +
			(skipAutoRenew ? ' (лицензии с автопродлением пропускаются).' : '.')

	return (
		<Box
			sx={{
				bgcolor: '#fff',
				border: '1px solid #e5e7eb',
				borderRadius: '12px',
				boxShadow: '0 1px 2px 0 rgba(0,0,0,0.05)',
				overflow: 'hidden',
			}}
		>
			<Box
				sx={{
					px: 2,
					py: 1.5,
					bgcolor: '#f9fafb',
					borderBottom: '1px solid #e5e7eb',
					display: 'flex',
					alignItems: 'center',
					gap: 2,
				}}
			>
				<Box
					sx={{
						width: 40,
						height: 40,
						borderRadius: '8px',
						bgcolor: '#f3f4f6',
						display: 'flex',
						alignItems: 'center',
						justifyContent: 'center',
						flexShrink: 0,
					}}
				>
					<EyeIcon sx={{ fontSize: 18, color: '#6b7280' }} />
				</Box>
				<Box>
					<Typography variant='subtitle2' sx={{ fontWeight: 600, color: '#374151' }}>
						Предпросмотр заявки
					</Typography>
					<Typography variant='caption' sx={{ color: '#6b7280' }}>
						Пример на базе «Microsoft 365 Business»
					</Typography>
				</Box>
			</Box>

			<Box sx={{ p: 2, display: 'flex', flexDirection: 'column', gap: 1.25 }}>
				<Box
					sx={{
						border: '1px solid #e2e8f0',
						borderRadius: '10px',
						p: 1.75,
						bgcolor: '#f8fafc',
						display: 'flex',
						flexDirection: 'column',
						gap: 1.25,
					}}
				>
					<Box sx={{ display: 'flex', alignItems: 'center', flexWrap: 'wrap', gap: 0.75 }}>
						<Box component='span' sx={badgeSx('#f1f5f9', '#475569')}>
							{categoryName || 'Категория не выбрана'}
						</Box>
						<Box
							component='span'
							sx={
								priorityStyle
									? badgeSx(priorityStyle.bgcolor, priorityStyle.color)
									: badgeSx('#f1f5f9', '#475569')
							}
						>
							{priorityStyle?.label ?? 'Приоритет категории'}
						</Box>
						<Box component='span' sx={badgeSx('#f1f5f9', '#475569')}>
							За {days} дн. до окончания
						</Box>
					</Box>
					<Typography sx={{ fontSize: 14, fontWeight: 700, color: '#0f172a' }}>{previewTitle}</Typography>
					<Box
						sx={{
							fontSize: 13,
							color: '#374151',
							whiteSpace: 'pre-line',
							bgcolor: '#fff',
							border: '1px solid #e2e8f0',
							borderRadius: '6px',
							p: '10px 12px',
						}}
					>
						{previewBody}
					</Box>
				</Box>
				<Typography sx={{ fontSize: 12, color: '#94a3b8' }}>{ruleNote}</Typography>
			</Box>
		</Box>
	)
}
