import type { FC, ReactNode } from 'react'
import { Box, Stack, Typography } from '@mui/material'

// Подпись поля: мелкий полужирный заголовок над контролом, со звёздочкой
// обязательности при needed.
export const FieldLabel: FC<{ children: ReactNode; required?: boolean }> = ({ children, required }) => (
	<Typography variant='caption' sx={{ fontWeight: 600, mb: 0.5, display: 'block' }}>
		{children}
		{required && (
			<Typography component='span' color='error' sx={{ lineHeight: '1' }}>
				{' '}
				*
			</Typography>
		)}
	</Typography>
)

// Обёртка «подпись + контрол» — чтобы поля формы не дублировали разметку заголовка.
export const Field: FC<{ label: string; headerEnd?: ReactNode; required?: boolean; children: ReactNode }> = ({
	label,
	required,
	headerEnd,
	children,
}) => (
	<Box sx={{ width: '100%' }}>
		<Stack direction='row' spacing={1} sx={{ alignItems: 'baseline', justifyContent: 'space-between' }}>
			<FieldLabel required={required}>{label}</FieldLabel>
			{headerEnd}
		</Stack>
		{children}
	</Box>
)
