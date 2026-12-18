import type { ComponentType, FC } from 'react'
import { alpha, type SvgIconProps } from '@mui/material'
import { Box, Paper, Skeleton, Typography } from '@mui/material'

interface Props {
	label: string
	value?: number
	color: string
	icon: ComponentType<SvgIconProps>
	subtitle?: string
	isLoading?: boolean
	onClick?: () => void
}

// StatKpiCard — KPI-карточка в том же визуальном языке, что KpiCards тикетов
// (цветная цифра, иконка в тонированном квадрате, hover-подъём), но без
// тикетной специфики (подзадачи, сравнение с прошлым периодом).
export const StatKpiCard: FC<Props> = ({ label, value, color, icon: Icon, subtitle, isLoading, onClick }) => {
	const clickable = !!onClick && (value ?? 0) > 0

	return (
		<Paper
			sx={{
				py: 2,
				px: 3,
				height: '100%',
				border: '1px solid #e5e7eb',
				borderRadius: '12px',
				cursor: clickable ? 'pointer' : 'default',
				transition: 'box-shadow 0.2s, transform 0.2s',
				...(clickable && {
					'&:hover': {
						boxShadow: '0 4px 12px rgba(0,0,0,0.1)',
						transform: 'translateY(-2px)',
					},
				}),
			}}
			elevation={0}
			onClick={() => clickable && onClick?.()}
		>
			<Box sx={{ display: 'flex', alignItems: 'flex-start', justifyContent: 'space-between', gap: 2 }}>
				<Box sx={{ minWidth: 0 }}>
					<Typography sx={{ display: 'block', mb: 0.5, color: '#4b5563' }}>{label}</Typography>
					{isLoading ? (
						<Skeleton variant='text' width={64} height={40} />
					) : (
						<Typography variant='h4' sx={{ color, fontWeight: 'bold' }}>
							{value ?? '—'}
						</Typography>
					)}
					{subtitle && !isLoading && (
						<Box sx={{ fontSize: 13, lineHeight: 1.4, color: '#6b7280', mt: 0.5 }}>{subtitle}</Box>
					)}
				</Box>
				<Box
					sx={{
						flexShrink: 0,
						width: 48,
						height: 48,
						borderRadius: 2,
						display: 'flex',
						alignItems: 'center',
						justifyContent: 'center',
						bgcolor: alpha(color, 0.12),
					}}
				>
					<Icon sx={{ color, fontSize: 26 }} />
				</Box>
			</Box>
		</Paper>
	)
}
