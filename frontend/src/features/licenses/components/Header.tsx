import { useState, type FC } from 'react'
import {
	Box,
	Button,
	ButtonGroup,
	ListItemIcon,
	MenuItem,
	MenuList,
	Popover,
	Stack,
	Typography,
	useMediaQuery,
	useTheme,
} from '@mui/material'
import { ChevronDownIcon, FileKeyIcon, FileUpIcon, PlusIcon } from 'lucide-mui'
import { useNavigate } from 'react-router'

import { useAppSelector } from '@/hooks/redux'
import { useCheckPermissions } from '@/features/access/hooks/checkPerms'
import { PermRules } from '@/features/access/constants/permissions'
import { getCurrentCapabilities } from '@/features/user/userSlice'
import { AppRoutes } from '@/pages/router/routes'
import { pluralize } from '@/utils/plural'
import { SettingIcon } from '@/components/Icons/SettingIcon'
import { useGetLicenseStatsQuery } from '../licensesApiSlice'

type Props = {
	onCreate: () => void
	onImport: () => void
}

// Шапка страницы лицензий — как Header оборудования: заголовок со счётчиками,
// шестерёнка настроек и контурная кнопка создания справа.
export const Header: FC<Props> = ({ onCreate, onImport }) => {
	const theme = useTheme()
	const { palette } = theme
	const navigate = useNavigate()
	const isMobile = useMediaQuery(theme.breakpoints.down('sm'))
	const canWrite = useCheckPermissions({ anyOf: [PermRules.Licenses.Write] })
	// Настройки меняет начальник области (проверяет бэкенд) — шестерёнку
	// показываем ему же, а не любому с license:write.
	const { isRealmAdmin } = useAppSelector(getCurrentCapabilities)
	const { data } = useGetLicenseStatsQuery()
	const stats = data?.data

	const [anchor, setAnchor] = useState<HTMLButtonElement | null>(null)
	const menuOpen = Boolean(anchor)

	const settingsButton = (
		<Button variant='text' onClick={() => navigate(AppRoutes.LicensesSettings)} aria-label='Настройки лицензий'>
			<SettingIcon sx={{ fontSize: 22 }} />
		</Button>
	)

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
			<Box
				sx={{
					display: 'flex',
					justifyContent: 'space-between',
					alignItems: 'flex-start',
					gap: 1,
					width: { xs: '100%', sm: 'auto' },
					minWidth: 0,
					flexShrink: 0,
				}}
			>
				<Box sx={{ minWidth: 0 }}>
					<Typography variant='h5' sx={{ fontWeight: 700, color: '#1f2937' }}>
						Лицензии
					</Typography>
					{stats && (
						<Typography variant='body2' sx={{ color: '#6b7280' }}>
							{stats.total} {pluralize(stats.total, ['лицензия', 'лицензии', 'лицензий'])} ·{' '}
							{stats.expiringSoon} истекает скоро · {stats.expired} истекло · {stats.freeSeats} свободных
							мест
							{stats.pending > 0 && (
								<>
									{' '}
									· {stats.pending} {pluralize(stats.pending, ['не активирована', 'не активированы', 'не активированы'])}
								</>
							)}
						</Typography>
					)}
				</Box>

				{/* На мобильном шестерёнка стоит в углу рядом с заголовком. */}
				{isRealmAdmin && isMobile && settingsButton}
			</Box>

			{(isRealmAdmin || canWrite) && (
				<Stack
					direction='row'
					spacing={1}
					sx={{
						flexWrap: 'nowrap',
						alignItems: 'center',
						width: { xs: '100%', sm: 'auto' },
						ml: { sm: 'auto' },
					}}
				>
					{isRealmAdmin && !isMobile && settingsButton}
					{canWrite && (
						/* Сплит-кнопка как у оборудования: основная кнопка создаёт,
						    шеврон открывает меню, импорт спрятан внутрь. */
						<ButtonGroup
							variant='outlined'
							sx={{ borderRadius: '8px', width: { xs: '100%', sm: 'auto' }, flex: { xs: 1, sm: 'none' } }}
						>
							<Button
								variant='outlined'
								onClick={onCreate}
								sx={{
									textTransform: 'none',
									background: '#fff',
									flex: { xs: 1, sm: 'none' },
								}}
							>
								<PlusIcon sx={{ color: palette.primary.main, fontSize: 16, mr: 1 }} />
								Создать
							</Button>
							<Button
								variant='outlined'
								aria-controls={menuOpen ? 'split-button-menu' : undefined}
								aria-expanded={menuOpen ? 'true' : undefined}
								aria-label='Действия создания'
								aria-haspopup='menu'
								onClick={e => setAnchor(e.currentTarget)}
								sx={{ background: '#fff' }}
							>
								<ChevronDownIcon sx={{ color: palette.primary.main, fontSize: 16 }} />
							</Button>
						</ButtonGroup>
					)}
				</Stack>
			)}

			<Popover
				open={menuOpen}
				anchorEl={anchor}
				onClose={() => setAnchor(null)}
				anchorOrigin={{ vertical: 'bottom', horizontal: 'right' }}
			>
				<MenuList>
					<MenuItem
						onClick={() => {
							setAnchor(null)
							onCreate()
						}}
					>
						<ListItemIcon>
							<FileKeyIcon sx={{ fontSize: 16, color: '#0e0e0e' }} />
						</ListItemIcon>
						Лицензию
					</MenuItem>
					<MenuItem
						onClick={() => {
							setAnchor(null)
							onImport()
						}}
					>
						<ListItemIcon>
							<FileUpIcon sx={{ fontSize: 16, color: '#0e0e0e' }} />
						</ListItemIcon>
						Импортировать
					</MenuItem>
				</MenuList>
			</Popover>
		</Box>
	)
}
