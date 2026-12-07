import { Box, IconButton, Tooltip } from '@mui/material'
import { MinusIcon, PlusIcon } from 'lucide-mui'

import { COLUMN_WIDTH_STEPS, columnWidthPercent, type ColumnWidthStep } from '../taskView'

interface Props {
	value: ColumnWidthStep
	disabled: boolean
	onChange: (value: ColumnWidthStep) => void
}

/** Степпер ширины: проценты от дефолта колонки, без пикселей. */
export const WidthStepper = ({ value, disabled, onChange }: Props) => {
	const min = COLUMN_WIDTH_STEPS[0]
	const max = COLUMN_WIDTH_STEPS[COLUMN_WIDTH_STEPS.length - 1]
	const percent = columnWidthPercent(value)

	const setStep = (next: ColumnWidthStep) => {
		if (disabled) return
		onChange(next)
	}

	return (
		<Box
			role='group'
			aria-label='Ширина колонки'
			onKeyDown={e => {
				if (disabled) return
				if (e.key === 'ArrowLeft' || e.key === 'ArrowDown') {
					e.preventDefault()
					if (value > min) setStep((value - 1) as ColumnWidthStep)
				}
				if (e.key === 'ArrowRight' || e.key === 'ArrowUp') {
					e.preventDefault()
					if (value < max) setStep((value + 1) as ColumnWidthStep)
				}
			}}
			sx={{
				display: 'flex',
				alignItems: 'center',
				border: '1px solid #d1d5db',
				borderRadius: '8px',
				overflow: 'hidden',
				flexShrink: 0,
				opacity: disabled ? 0.45 : 1,
			}}
		>
			<IconButton
				size='small'
				disabled={disabled || value <= min}
				onClick={() => setStep((value - 1) as ColumnWidthStep)}
				aria-label='Уже'
				title='Уже'
				sx={{ borderRadius: 0, width: 30, height: 30 }}
			>
				<MinusIcon sx={{ fontSize: 14 }} />
			</IconButton>
			<Tooltip title={value === 0 ? 'Стандартная ширина' : 'Сбросить к стандартной'}>
				<span>
					<Box
						component='button'
						type='button'
						disabled={disabled}
						onClick={() => setStep(0)}
						aria-label={`Ширина ${percent}% от стандартной`}
						sx={{
							width: 52,
							height: 30,
							border: 0,
							borderLeft: '1px solid #e5e7eb',
							borderRight: '1px solid #e5e7eb',
							background: 'none',
							cursor: disabled ? 'default' : 'pointer',
							font: 'inherit',
							fontSize: 12.5,
							color: value === 0 ? '#4b5563' : 'primary.main',
							fontWeight: value === 0 ? 400 : 600,
							p: 0,
						}}
					>
						{percent}%
					</Box>
				</span>
			</Tooltip>
			<IconButton
				size='small'
				disabled={disabled || value >= max}
				onClick={() => setStep((value + 1) as ColumnWidthStep)}
				aria-label='Шире'
				title='Шире'
				sx={{ borderRadius: 0, width: 30, height: 30 }}
			>
				<PlusIcon sx={{ fontSize: 14 }} />
			</IconButton>
		</Box>
	)
}
