import { type FC, useState } from 'react'
import { Box, TextField, Typography } from '@mui/material'
import { EyeIcon } from 'lucide-mui'
import { useFormContext, useWatch } from 'react-hook-form'

import type { PriorityRemindersFormValue } from './PriorityReminderCard'

// Заголовок DM правится прямо в предпросмотре: клик по жирной строке открывает
// поле ввода, потеря фокуса возвращает превью. Счётчик — по кодпоинтам
// (серверный лимит 200 рун), валидация та же, что у обычного поля.

type TitleFieldPath = `reminders.${number}.title` | `reminders.${number}.overdueTitle`

interface ReminderTitleFieldProps {
	name: TitleFieldPath
	label: string
	errorMessage?: string
}

export const ReminderTitleField: FC<ReminderTitleFieldProps> = ({ name, label, errorMessage }) => {
	const { control, register } = useFormContext<PriorityRemindersFormValue>()
	const watched = useWatch({ control, name })
	const title = typeof watched === 'string' ? watched : ''
	const length = [...title].length
	const overLimit = length > 200
	const [editing, setEditing] = useState(false)
	const { onBlur: rhfOnBlur, ...titleProps } = register(name, {
		required: 'Укажите заголовок',
		maxLength: { value: 200, message: 'Не длиннее 200 символов' },
	})

	return (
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
			<Box
				sx={{
					display: 'flex',
					alignItems: 'baseline',
					justifyContent: 'space-between',
					gap: 1,
					flexWrap: 'wrap',
				}}
			>
				<Box sx={{ display: 'flex', alignItems: 'center', gap: 0.75, flexWrap: 'wrap' }}>
					<Box sx={{ display: 'flex', alignItems: 'center', gap: 0.75 }}>
						<EyeIcon sx={{ fontSize: 14, color: '#64748b' }} />
						<Typography variant='caption' sx={{ fontWeight: 600, color: '#64748b' }}>
							Шаблон сообщения
						</Typography>
					</Box>
					<Typography variant='caption' sx={{ color: '#536174' }}>
						(кликните по заголовку, чтобы изменить)
					</Typography>
				</Box>
				<Typography
					variant='caption'
					sx={{ color: overLimit ? 'error.main' : '#94a3b8', fontVariantNumeric: 'tabular-nums' }}
				>
					{length}/200
				</Typography>
			</Box>

			{editing ? (
				<TextField
					size='small'
					fullWidth
					autoFocus
					error={Boolean(errorMessage)}
					helperText={errorMessage}
					slotProps={{ input: { 'aria-label': label } }}
					onBlur={e => {
						rhfOnBlur(e)
						setEditing(false)
					}}
					{...titleProps}
				/>
			) : (
				<Box
					onClick={() => setEditing(true)}
					sx={{
						cursor: 'text',
						borderRadius: '6px',
						px: 0.75,
						mx: -0.75,
						py: 0.25,
						'&:hover': { bgcolor: '#eef2ff' },
					}}
				>
					{title.trim() ? (
						<Typography variant='body2' sx={{ fontWeight: 700, wordBreak: 'break-word' }}>
							{title}
						</Typography>
					) : (
						<Typography variant='body2' sx={{ color: '#94a3b8', fontStyle: 'italic' }}>
							Заголовок не задан
						</Typography>
					)}
				</Box>
			)}
			{!editing && errorMessage && (
				<Typography variant='caption' sx={{ color: 'error.main' }}>
					{errorMessage}
				</Typography>
			)}
			<Typography variant='body2'>№12: Тестовая заявка</Typography>
		</Box>
	)
}
