import { forwardRef, useState } from 'react'
import { Box, IconButton, TextField, type TextFieldProps } from '@mui/material'
import { CopyIcon, EyeIcon, EyeOffIcon } from 'lucide-mui'
import { toast } from 'react-toastify'

// Поле секрета (ключ/пароль): по умолчанию парольное, глаз показывает,
// копирование кладёт значение в буфер. Копирование через execCommand-fallback:
// на LAN без TLS navigator.clipboard недоступен (как в FileDropZone).
export const SecretField = forwardRef<HTMLInputElement, Omit<TextFieldProps, 'type'>>(({ value, ...props }, ref) => {
	const [shown, setShown] = useState(false)
	const text = typeof value === 'string' ? value : ''

	const copyValue = async () => {
		if (!text) return
		try {
			await navigator.clipboard.writeText(text)
		} catch {
			const textarea = document.createElement('textarea')
			textarea.value = text
			document.body.appendChild(textarea)
			textarea.select()
			document.execCommand('copy')
			textarea.remove()
		}
		toast.success('Скопировано в буфер')
	}

	return (
		<TextField
			{...props}
			ref={ref}
			value={value}
			type={shown ? 'text' : 'password'}
			autoComplete='new-password'
			placeholder='••••••••••••'
			slotProps={{
				...props.slotProps,
				input: {
					...props.slotProps?.input,
					endAdornment: (
						<Box sx={{ display: 'flex', alignItems: 'center', gap: 0.25 }}>
							<IconButton
								size='small'
								disabled={!text}
								onClick={() => setShown(v => !v)}
								title={shown ? 'Скрыть' : 'Показать'}
							>
								{shown ? <EyeOffIcon sx={{ fontSize: 16 }} /> : <EyeIcon sx={{ fontSize: 16 }} />}
							</IconButton>
							<IconButton size='small' disabled={!text} onClick={copyValue} title='Скопировать'>
								<CopyIcon sx={{ fontSize: 16 }} />
							</IconButton>
						</Box>
					),
				},
			}}
		/>
	)
})

SecretField.displayName = 'SecretField'
