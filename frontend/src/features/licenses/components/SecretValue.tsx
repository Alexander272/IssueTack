import { useState, type FC } from 'react'
import { Box, Button, IconButton, Tooltip, useMediaQuery, useTheme } from '@mui/material'
import { CopyIcon, EyeIcon, EyeOffIcon } from 'lucide-mui'
import { toast } from 'react-toastify'

import { copyTextToClipboard } from '../utils/clipboard'

type Props = {
	value: string
	// masked — значение серверно замаскировано (нет права на запись): показывать
	// только маску, без собственной кнопки раскрытия и копирования.
	masked?: boolean
	// maskTail — в свёрнутом виде показывать хвост «••••-7F2A» вместо точек:
	// для ключей это помогает узнавать ключ в истории, не раскрывая его.
	// Работает только когда значение реально пришло с сервера (canReveal).
	maskTail?: boolean
	// withLabels — текстовые действия «Показать/Копировать» вместо иконок:
	// для широких мест (история ключей), где иконки без подписи неочевидны.
	withLabels?: boolean
	// Вызываются при раскрытии/копировании — аудит показа в журнал активности.
	onReveal?: () => void
	onCopy?: () => void
}

// Отображение секрета (ключ/пароль) в карточке и истории ключей: по умолчанию
// маска (для ключей с хвостом — если задан maskTail), глаз раскрывает, отдельная
// кнопка копирует (значение не обязано быть раскрыто для копирования — как в
// полях формы SecretField). Раскрытие/копирование уведомляют аудит через
// onReveal/onCopy; само значение уже в ответе API, показ — локальное состояние.
export const SecretValue: FC<Props> = ({ value, masked, maskTail, withLabels, onReveal, onCopy }) => {
	const theme = useTheme()
	const isMobile = useMediaQuery(theme.breakpoints.down('sm'))
	const [shown, setShown] = useState(false)
	const canReveal = Boolean(value) && !masked

	const display =
		!value ? '—' : canReveal && shown ? value : maskTail && canReveal && value.length >= 4 ? `••••-${value.slice(-4)}` : '••••••••'

	const copyValue = async () => {
		if (!value) return
		await copyTextToClipboard(value)
		toast.success('Скопировано в буфер')
		onCopy?.()
	}

	const toggleShown = () => {
		const next = !shown
		setShown(next)
		if (next) onReveal?.()
	}

	const textButtonSx = { textTransform: 'none', px: 0.5, minWidth: 0, fontSize: 12 } as const

	return (
		<Box sx={{ display: 'inline-flex', alignItems: 'center', gap: 0.5, maxWidth: '100%' }}>
			<Box
				component='span'
				sx={{
					fontFamily: 'monospace',
					fontSize: 12,
					color: '#334155',
					bgcolor: '#f1f5f9',
					px: 0.75,
					py: 0.25,
					borderRadius: '6px',
					wordBreak: 'break-all',
				}}
			>
				{display}
			</Box>
			{canReveal &&
				(withLabels && !isMobile ? (
					// Десктоп + текстовый режим: иконка рядом с текстом.
					// На мобильном withLabels деградирует в иконки с тултипом (ветка ниже).
					<>
						<Button
							size='small'
							variant='text'
							startIcon={shown ? <EyeOffIcon sx={{ fontSize: 14 }} /> : <EyeIcon sx={{ fontSize: 14 }} />}
							onClick={toggleShown}
							sx={textButtonSx}
						>
							{shown ? 'Скрыть' : 'Показать'}
						</Button>
						<Button
							size='small'
							variant='text'
							startIcon={<CopyIcon sx={{ fontSize: 14 }} />}
							onClick={copyValue}
							sx={textButtonSx}
						>
							Копировать
						</Button>
					</>
				) : (
					<>
						<Tooltip title={shown ? 'Скрыть' : 'Показать'} placement='top'>
							<IconButton
								size='small'
								sx={{ p: isMobile ? 1.25 : 0.25, color: '#6b7280', flexShrink: 0 }}
								onClick={toggleShown}
							>
								{shown ? <EyeOffIcon sx={{ fontSize: 16 }} /> : <EyeIcon sx={{ fontSize: 16 }} />}
							</IconButton>
						</Tooltip>
						<Tooltip title='Скопировать в буфер обмена' placement='top'>
							<IconButton
								size='small'
								sx={{ p: isMobile ? 1.25 : 0.25, color: '#6b7280', flexShrink: 0 }}
								onClick={copyValue}
							>
								<CopyIcon sx={{ fontSize: 16 }} />
							</IconButton>
						</Tooltip>
					</>
				))}
		</Box>
	)
}
