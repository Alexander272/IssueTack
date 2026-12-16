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
	Tooltip,
	Typography,
	useMediaQuery,
	useTheme,
} from '@mui/material'
import { ChevronDownIcon, FileDownIcon, FileKeyIcon, FileUpIcon, PlusIcon, SettingsIcon } from 'lucide-mui'
import { useNavigate } from 'react-router'

import { useAppSelector } from '@/hooks/redux'
import { useCheckPermissions } from '@/features/access/hooks/checkPerms'
import { PermRules } from '@/features/access/constants/permissions'
import { getCurrentCapabilities } from '@/features/user/userSlice'
import { AppRoutes } from '@/pages/router/routes'

type Props = {
	onCreate: () => void
	onImport: () => void
	// Экспорт текущей выборки (по URL-фильтрам) в XLSX — иконкой рядом с настройками.
	onExport?: () => void
}

// Шапка страницы лицензий — как Header оборудования: заголовок с подзаголовком,
// шестерёнка настроек и контурная кнопка создания справа. Счётчики-фасеты
// живут в списке (LicensesList): они считаются по его поиску/площадке.
export const Header: FC<Props> = ({ onCreate, onImport, onExport }) => {
	const theme = useTheme()
	const { palette } = theme
	const navigate = useNavigate()
	const isMobile = useMediaQuery(theme.breakpoints.down('sm'))
	const canWrite = useCheckPermissions({ anyOf: [PermRules.Licenses.Write] })
	// Настройки меняет начальник области (проверяет бэкенд) — шестерёнку
	// показываем ему же, а не любому с license:write.
	const { isRealmAdmin } = useAppSelector(getCurrentCapabilities)

	const [anchor, setAnchor] = useState<HTMLButtonElement | null>(null)
	const menuOpen = Boolean(anchor)

	const settingsButton = (
		<Tooltip title='Настройки лицензий' placement='top'>
			<Button
				variant='text'
				onClick={() => navigate(AppRoutes.LicensesSettings)}
				aria-label='Настройки лицензий'
				sx={{ minWidth: 46 }}
			>
				<SettingsIcon sx={{ fontSize: 22, color: '#000', strokeWidth: 1.5 }} />
			</Button>
		</Tooltip>
	)

	// Экспорт — такой же текстовой иконкой, как шестерёнка настроек рядом:
	// живёт в шапке, тултип объясняет текущий фильтр.
	const exportButton = onExport ? (
		<Tooltip title='Экспорт в XLSX по текущему фильтру' placement='top'>
			<Button variant='text' onClick={onExport} aria-label='Экспорт реестра в XLSX' sx={{ minWidth: 46 }}>
				<FileDownIcon sx={{ fontSize: 22, color: '#000', strokeWidth: 1.5 }} />
			</Button>
		</Tooltip>
	) : null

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
					<Typography variant='body2' sx={{ color: '#6b7280', mt: 0.25 }}>
						Ключи, места и держатели программных лицензий — сроки, активации и выдачи
					</Typography>
				</Box>

				{/* На мобильном экспорт и шестерёнка стоят в углу рядом с заголовком. */}
				{isMobile && (
					<Stack direction='row' sx={{ alignItems: 'center', flexShrink: 0 }}>
						{exportButton}
						{isRealmAdmin && settingsButton}
					</Stack>
				)}
			</Box>

			{(((isRealmAdmin || onExport) && !isMobile) || canWrite) && (
				<Stack
					direction='row'
					sx={{
						flexWrap: 'nowrap',
						alignItems: 'center',
						width: { xs: '100%', sm: 'auto' },
						ml: { sm: 'auto' },
					}}
				>
					{!isMobile && exportButton}
					{isRealmAdmin && !isMobile && settingsButton}
					{canWrite && (
						/* Сплит-кнопка как у оборудования: основная кнопка создаёт,
						    шеврон открывает меню, импорт спрятан внутрь. */
						<ButtonGroup
							variant='outlined'
							sx={{
								borderRadius: '8px',
								width: { xs: '100%', sm: 'auto' },
								flex: { xs: 1, sm: 'none' },
								ml: 1,
							}}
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
