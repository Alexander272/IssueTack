import type { FC } from 'react'
import { Box, Typography } from '@mui/material'
import { RotateCwIcon, TriangleAlertIcon } from 'lucide-mui'
import { useFormContext, useWatch } from 'react-hook-form'

import type { IEquipmentTypePeriodicTaskDTO } from '../../../types/equipment'
import { pluralize } from '@/utils/plural'

const formatRuDate = (date: Date): string =>
	new Intl.DateTimeFormat('ru-RU', {
		day: 'numeric',
		month: 'long',
		year: 'numeric',
	}).format(date)

// Живая сводка периода: отражает текущее значение полей периода, базовую
// дату отсчёта, аванс и сценарий первого запуска.
export const PeriodSummary: FC = () => {
	const { control } = useFormContext<IEquipmentTypePeriodicTaskDTO>()
	const [years, months, days, baseMode, aheadDays, autoStart] = useWatch({
		control,
		name: ['periodYears', 'periodMonths', 'periodDays', 'baseMode', 'createAheadDays', 'autoStartOnFirstAssign'],
	})

	const y = Number(years) || 0
	const m = Number(months) || 0
	const d = Number(days) || 0
	const ahead = Number(aheadDays) || 0
	const mode = baseMode || 'plan'

	const parts = [
		y > 0 && `${y} ${pluralize(y, ['год', 'года', 'лет'])}`,
		m > 0 && `${m} ${pluralize(m, ['месяц', 'месяца', 'месяцев'])}`,
		d > 0 && `${d} ${pluralize(d, ['день', 'дня', 'дней'])}`,
	].filter(Boolean)

	const isEmpty = parts.length === 0

	const styles = isEmpty
		? {
				bgcolor: '#fffbeb',
				borderColor: '#fde68a',
				color: '#92400e',
				dividerColor: 'rgba(217, 119, 6, 0.2)',
			}
		: {
				bgcolor: '#f0f7ff',
				borderColor: '#bfdbfe',
				color: 'text.primary',
				dividerColor: 'rgba(59, 130, 246, 0.2)',
			}

	const Icon = isEmpty ? TriangleAlertIcon : RotateCwIcon

	// Расчёт примера дат при включённом автостарте
	let autoStartExample = 'Автозапуск выключен: первую заявку нужно создать вручную.'

	if (!isEmpty && autoStart) {
		const issueDate = new Date()
		const appearDate = new Date(
			issueDate.getFullYear() + y,
			issueDate.getMonth() + m,
			issueDate.getDate() + d - ahead,
		)

		autoStartExample = `Если выдать ${formatRuDate(issueDate)}, первая заявка появится ${formatRuDate(appearDate)}`
	}

	return (
		<Box
			sx={{
				mt: 1,
				display: 'flex',
				alignItems: 'flex-start',
				gap: 1.5,
				borderRadius: '8px',
				px: 2,
				py: 1.5,
				border: '1px solid',
				bgcolor: styles.bgcolor,
				borderColor: styles.borderColor,
				color: styles.color,
				transition: 'background-color 0.2s, border-color 0.2s',
			}}
		>
			<Icon sx={{ fontSize: 17, flexShrink: 0, mt: '2px' }} />

			<Box sx={{ minWidth: 0, flex: 1 }}>
				<Typography sx={{ color: 'inherit', fontSize: '13px', lineHeight: 1.4 }}>
					{isEmpty ? (
						'Период не задан — укажите хотя бы одно значение'
					) : mode === 'completion' ? (
						<>
							Следующая заявка появится через{' '}
							<Box component='span' sx={{ fontWeight: 600 }}>
								{parts.join(' ')}
							</Box>{' '}
							после выполнения текущей
						</>
					) : (
						<>
							Заявка будет создаваться{' '}
							<Box component='span' sx={{ fontWeight: 600 }}>
								каждые {parts.join(' ')}
							</Box>{' '}
							после предыдущего запуска
						</>
					)}
				</Typography>

				{!isEmpty && (
					<Box
						sx={{
							mt: 1,
							pt: 1,
							borderTop: '1px solid',
							borderColor: styles.dividerColor,
							display: 'flex',
							flexDirection: 'column',
							gap: 0.35,
						}}
					>
						<Typography sx={{ color: styles.color, opacity: 0.8, fontSize: '12px', lineHeight: 1.4 }}>
							•{' '}
							{ahead > 0
								? `Заявка создаётся за ${ahead} ${pluralize(ahead, ['день', 'дня', 'дней'])} до планового срока`
								: 'Заявка создаётся в день планового срока'}
						</Typography>
						<Typography sx={{ color: styles.color, opacity: 0.8, fontSize: '12px', lineHeight: 1.4 }}>
							• {autoStartExample}
						</Typography>
					</Box>
				)}
			</Box>
		</Box>
	)
}
