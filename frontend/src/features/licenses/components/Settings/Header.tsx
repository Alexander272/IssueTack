import type { FC } from 'react'
import { Box, Divider, IconButton, Tooltip, Typography } from '@mui/material'
import { ArrowLeftIcon } from 'lucide-mui'
import { useNavigate } from 'react-router'

// Шапка страницы настроек лицензий — зеркало Header настроек оборудования:
// кнопка «назад» (история), вертикальный разделитель, заголовок с подписью.
export const Header: FC = () => {
	const navigate = useNavigate()

	return (
		<Box
			sx={{
				display: 'flex',
				alignItems: 'center',
				justifyContent: 'space-between',
				pb: 1,
				pt: { xs: 1.5, sm: 2 },
				borderBottom: '1px solid #e5e7eb',
				gap: { xs: 1, sm: 2 },
			}}
		>
			<Tooltip title='К списку лицензий'>
				<IconButton
					onClick={() => navigate(-1)}
					sx={{ color: '#6b7280', '&:hover': { svg: { color: 'primary.main' } } }}
				>
					<ArrowLeftIcon sx={{ fontSize: 20 }} />
				</IconButton>
			</Tooltip>

			<Divider flexItem orientation='vertical' />

			<Box sx={{ flexGrow: 1, minWidth: 0, flexBasis: { xs: 0, sm: 'auto' } }}>
				<Typography
					variant='h5'
					sx={{
						fontWeight: 700,
						color: '#1f2937',
						fontSize: { xs: '1.05rem', sm: '1.5rem' },
						lineHeight: 1.3,
					}}
				>
					Настройки лицензий
				</Typography>
				<Typography variant='body2' sx={{ color: '#6b7280', display: { xs: 'none', sm: 'block' } }}>
					Автоматические задачи и параметры реестра
				</Typography>
			</Box>
		</Box>
	)
}
