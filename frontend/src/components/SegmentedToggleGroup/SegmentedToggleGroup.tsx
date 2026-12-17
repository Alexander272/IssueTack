import type { ReactNode } from 'react'
import { ToggleButton, ToggleButtonGroup, type SxProps } from '@mui/material'

export interface SegmentedOption<T extends string> {
	value: T
	label: ReactNode
}

interface Props<T extends string> {
	value: T
	onChange: (value: T) => void
	options: SegmentedOption<T>[]
	ariaLabel?: string
	size?: 'small' | 'medium' | 'large'
	sx?: SxProps
}

/**
 * Сегментированный переключатель (ToggleButtonGroup) в едином стиле проекта:
 * мягкий контейнер, белая активная кнопка, обычный регистр.
 */
export function SegmentedToggleGroup<T extends string>({
	value,
	onChange,
	options,
	ariaLabel,
	size = 'small',
	sx,
}: Props<T>) {
	return (
		<ToggleButtonGroup
			exclusive
			size={size}
			value={value}
			onChange={(_e, v: T | null) => {
				if (v) onChange(v)
			}}
			aria-label={ariaLabel}
			sx={{
				bgcolor: '#f8fafc',
				border: '1px solid #e2e8f0',
				borderRadius: '8px',
				p: 0.25,
				gap: 0.25,
				'& .MuiToggleButton-root': {
					border: 'none',
					borderRadius: '6px',
					textTransform: 'none',
					px: 1.375,
					py: 0.5,
					color: 'text.secondary',
					'&:hover': { bgcolor: 'transparent' },
					'&.Mui-selected': {
						bgcolor: '#fff',
						color: 'text.primary',
						fontWeight: 600,
						boxShadow: '0 1px 2px rgba(15, 23, 42, 0.08)',
						'&:hover': { bgcolor: '#fff' },
					},
				},
				...sx,
			}}
		>
			{options.map(o => (
				<ToggleButton key={o.value} value={o.value}>
					{o.label}
				</ToggleButton>
			))}
		</ToggleButtonGroup>
	)
}
