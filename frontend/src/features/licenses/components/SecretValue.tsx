import { useState, type FC } from 'react'
import { Box, IconButton } from '@mui/material'
import { CopyIcon, EyeIcon, EyeOffIcon } from 'lucide-mui'
import { toast } from 'react-toastify'

import { copyTextToClipboard } from '../utils/clipboard'

type Props = {
	value: string
	// masked — значение серверно замаскировано (нет права на запись): показывать
	// только маску, без собственной кнопки раскрытия и копирования.
	masked?: boolean
}

// Отображение секрета (ключ/пароль) в карточке и истории ключей: по умолчанию
// точки, глаз раскрывает, отдельная кнопка копирует (значение не обязано быть
// раскрыто для копирования — как в полях формы SecretField).
export const SecretValue: FC<Props> = ({ value, masked }) => {
	const [shown, setShown] = useState(false)
	const canReveal = Boolean(value) && !masked

	const copyValue = async () => {
		if (!value) return
		await copyTextToClipboard(value)
		toast.success('Скопировано в буфер')
	}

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
				{!value ? '—' : canReveal && shown ? value : '••••••••'}
			</Box>
			{canReveal && (
				<>
					<IconButton
						size='small'
						sx={{ p: 0.25, color: '#6b7280', flexShrink: 0 }}
						title={shown ? 'Скрыть' : 'Показать'}
						onClick={() => setShown(v => !v)}
					>
						{shown ? <EyeOffIcon sx={{ fontSize: 16 }} /> : <EyeIcon sx={{ fontSize: 16 }} />}
					</IconButton>
					<IconButton size='small' sx={{ p: 0.25, color: '#6b7280', flexShrink: 0 }} title='Скопировать' onClick={copyValue}>
						<CopyIcon sx={{ fontSize: 16 }} />
					</IconButton>
				</>
			)}
		</Box>
	)
}
