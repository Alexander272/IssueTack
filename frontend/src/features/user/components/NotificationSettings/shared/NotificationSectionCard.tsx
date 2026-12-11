import { type FC, type ReactNode } from 'react'
import { Box, Typography } from '@mui/material'
import type { SvgIconProps, SxProps, Theme } from '@mui/material'
import type { ComponentType } from 'react'

interface NotificationSectionCardProps {
	title: string
	subtitle?: string
	icon: ComponentType<SvgIconProps>
	iconColor?: string
	actions?: ReactNode
	children: ReactNode
	// Дополнительные стили корня поверх дефолтных (например, height/mb для сетки).
	sx?: SxProps<Theme>
}

export const NotificationSectionCard: FC<NotificationSectionCardProps> = ({
	title,
	subtitle,
	icon: Icon,
	iconColor = '#3b82f6',
	actions,
	children,
	sx,
}) => {
	return (
		<Box
			sx={[
				{ bgcolor: 'white', borderRadius: '12px', border: '1px solid #e5e7eb', overflow: 'hidden', mb: 3 },
				...(Array.isArray(sx) ? sx : [sx]),
			]}
		>
			<Box sx={{ px: 3, py: 2, borderBottom: '1px solid #e5e7eb', bgcolor: '#f9fafb' }}>
				<Box
					sx={{
						display: 'flex',
						alignItems: 'center',
						justifyContent: 'space-between',
						flexWrap: 'wrap',
						gap: 1,
					}}
				>
					<Box>
						<Typography
							variant='subtitle1'
							sx={{ fontWeight: 700, display: 'flex', alignItems: 'center', gap: 1 }}
						>
							<Icon sx={{ fontSize: 20, color: iconColor }} />
							{title}
						</Typography>
						{subtitle && (
							<Typography variant='body2' sx={{ color: '#6b7280' }}>
								{subtitle}
							</Typography>
						)}
					</Box>
					{actions}
				</Box>
			</Box>
			{children}
		</Box>
	)
}
