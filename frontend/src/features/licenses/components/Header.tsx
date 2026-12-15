import type { FC } from 'react'
import { Box, Button, Typography, useTheme } from '@mui/material'
import { PlusIcon } from 'lucide-mui'

import { useCheckPermissions } from '@/features/access/hooks/checkPerms'
import { PermRules } from '@/features/access/constants/permissions'
import { pluralize } from '@/utils/plural'
import { useGetLicenseStatsQuery } from '../licensesApiSlice'

type Props = {
	onCreate: () => void
}

// Шапка страницы лицензий — как Header оборудования: заголовок со счётчиками
// и контурная кнопка создания справа.
export const Header: FC<Props> = ({ onCreate }) => {
	const { palette } = useTheme()
	const canWrite = useCheckPermissions({ anyOf: [PermRules.Licenses.Write] })
	const { data } = useGetLicenseStatsQuery()
	const stats = data?.data

	return (
		<Box
			sx={{
				display: 'flex',
				flexDirection: { xs: 'column', sm: 'row' },
				flexWrap: 'wrap',
				justifyContent: 'space-between',
				alignItems: { xs: 'flex-start', sm: 'center' },
				columnGap: { sm: 2 },
				rowGap: { xs: 2, sm: 1 },
				mb: 2,
			}}
		>
			<Box sx={{ minWidth: 0, flexShrink: 0 }}>
				<Typography variant='h5' sx={{ fontWeight: 700, color: '#1f2937' }}>
					Лицензии
				</Typography>
				{stats && (
					<Typography variant='body2' sx={{ color: '#6b7280' }}>
						{stats.total} {pluralize(stats.total, ['лицензия', 'лицензии', 'лицензий'])} · {stats.expiringSoon}{' '}
						истекает скоро · {stats.expired} истекло · {stats.freeSeats} свободных мест
					</Typography>
				)}
			</Box>

			{canWrite && (
				<Button
					variant='outlined'
					onClick={onCreate}
					sx={{
						textTransform: 'none',
						background: '#fff',
						borderRadius: '8px',
						width: { xs: '100%', sm: 'auto' },
						ml: { sm: 'auto' },
					}}
				>
					<PlusIcon sx={{ color: palette.primary.main, fontSize: 16, mr: 1 }} />
					Создать
				</Button>
			)}
		</Box>
	)
}
