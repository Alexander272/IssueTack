import { type FC } from 'react'
import { Box, TextField, Typography } from '@mui/material'
import { EyeIcon } from 'lucide-mui'
import { useFormContext, useWatch, type FieldPath } from 'react-hook-form'

import type { PriorityRemindersFormValue } from './PriorityReminderCard'

// Поле заголовка DM с живым предпросмотром и счётчиком символов:
// серверный лимит — 200 рун (utf8), клиентская валидация ловит превышение
// до отправки, счётчик считается по кодпоинтам (как сервер).

interface ReminderTitleFieldProps {
	name: FieldPath<PriorityRemindersFormValue>
	label: string
	errorMessage?: string
}

export const ReminderTitleField: FC<ReminderTitleFieldProps> = ({ name, label, errorMessage }) => {
	const { control, register } = useFormContext<PriorityRemindersFormValue>()
	const watched = useWatch({ control, name })
	const title = typeof watched === 'string' ? watched : ''
	const length = [...title].length
	const overLimit = length > 200

	return (
		<>
			<TextField
				label={label}
				size='small'
				fullWidth
				error={Boolean(errorMessage)}
				helperText={errorMessage}
				{...register(name, {
					required: 'Укажите заголовок',
					maxLength: { value: 200, message: 'Не длиннее 200 символов' },
				})}
			/>
			<Box
				sx={{
					bgcolor: '#f8fafc',
					border: '1px solid #e2e8f0',
					borderRadius: '8px',
					px: 1.75,
					py: 1.25,
					display: 'flex',
					flexDirection: 'column',
					gap: 0.5,
				}}
			>
				<Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 1 }}>
					<Box sx={{ display: 'flex', alignItems: 'center', gap: 0.75 }}>
						<EyeIcon sx={{ fontSize: 14, color: '#64748b' }} />
						<Typography variant='caption' sx={{ fontWeight: 600, color: '#64748b' }}>
							Предпросмотр сообщения
						</Typography>
					</Box>
					<Typography
						variant='caption'
						sx={{ color: overLimit ? 'error.main' : '#94a3b8', fontVariantNumeric: 'tabular-nums' }}
					>
						{length}/200
					</Typography>
				</Box>
				{title.trim() ? (
					<Typography variant='body2' sx={{ fontWeight: 700, wordBreak: 'break-word' }}>
						{title}
					</Typography>
				) : (
					<Typography variant='body2' sx={{ color: '#94a3b8', fontStyle: 'italic' }}>
						Заголовок не задан
					</Typography>
				)}
				<Typography variant='body2'>№12: Тестовая заявка</Typography>
			</Box>
		</>
	)
}
