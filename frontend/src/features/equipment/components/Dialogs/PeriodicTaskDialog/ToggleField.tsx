import { Box, Typography } from '@mui/material'
import type { ReactNode } from 'react'
import { Controller, useFormContext } from 'react-hook-form'
import type { FieldValues, Path } from 'react-hook-form'

import { Switch } from '@/components/Switch/Switch'

type Props<T extends FieldValues> = {
	name: Path<T>
	title: string
	/** Подсказка под заголовком; функция получает текущее состояние тумблера. */
	description: ReactNode | ((checked: boolean) => ReactNode)
	/** Приглушать заголовок, когда тумблер выключен. */
	dimWhenOff?: boolean
}

// Универсальный тумблер для форм правил: сам берёт control из FormProvider,
// поэтому подходит любому DTO, у которого есть булево поле (enabled и т.п.).
export const ToggleField = <T extends FieldValues>({ name, title, description, dimWhenOff }: Props<T>) => {
	const { control } = useFormContext<T>()

	return (
		<Controller
			name={name}
			control={control}
			render={({ field }) => {
				const checked = Boolean(field.value)

				return (
					<Box
						component='label'
						sx={{
							display: 'flex',
							alignItems: 'center',
							justifyContent: 'space-between',
							gap: 2,
							py: 1,
							cursor: 'pointer',
							userSelect: 'none',
						}}
					>
						<Box sx={{ flex: 1 }}>
							<Typography
								sx={{
									fontWeight: 600,
									color: !dimWhenOff || checked ? '#111827' : '#6b7280',
									fontSize: '13px',
									lineHeight: 1.4,
									transition: 'color 0.15s',
								}}
							>
								{title}
							</Typography>
							<Typography
								sx={{
									color: '#6b7280',
									fontSize: '12px',
									lineHeight: 1.4,
									mt: 0.25,
								}}
							>
								{typeof description === 'function' ? description(checked) : description}
							</Typography>
						</Box>

						<Switch {...field} checked={checked} onChange={(_, value) => field.onChange(value)} />
					</Box>
				)
			}}
		/>
	)
}
