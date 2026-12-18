import { type FC, useState } from 'react'
import {
	Autocomplete,
	Box,
	Button,
	Divider,
	IconButton,
	InputAdornment,
	ListItemIcon,
	ListItemText,
	Menu,
	MenuItem,
	Stack,
	TextField,
	Tooltip,
	Typography,
	useMediaQuery,
	useTheme,
} from '@mui/material'
import {
	ArrowRightLeftIcon,
	MonitorIcon,
	MoreVerticalIcon,
	ScissorsIcon,
	SearchIcon,
	Undo2Icon,
	UserIcon,
	UserPlusIcon,
	UsersIcon,
} from 'lucide-mui'
import { toast } from 'react-toastify'

import { ConfirmDialog } from '@/components/Dialogs/ConfirmDialog'
import { getDate } from '@/utils/date'
import type { ILicense, ILicenseAssignment } from '../types/license'
import { TransferLicenseDialog } from './TransferLicenseDialog'
import { LinkHolderDialog } from './LinkHolderDialog'
import { SplitAssignmentDialog } from './SplitAssignmentDialog'
import { useReturnLicenseAssignmentMutation } from '../licensesApiSlice'
import { hasFreeSeats, licenseHolderLabel } from '../utils/licenseStatus'
import { Loader } from '@/components/Fallback/Loader'
import { LICENSE_ACCENT, fullSeatsBadgeSx, sectionLabelSx, softButtonSx } from './detailConsts'

type Props = {
	license: ILicense
	assignments: ILicenseAssignment[] | undefined
	isLoading: boolean
	canWrite: boolean
	onAssign: () => void
}

const holderKindOf = (a: ILicenseAssignment) => (a.holderUserId ? 'employee' : a.holderName ? 'free' : 'device')

const KIND_META = {
	employee: { Icon: UserIcon, label: 'Сотрудник', bgcolor: `${LICENSE_ACCENT}1a`, color: LICENSE_ACCENT },
	free: { Icon: UsersIcon, label: 'Свободное ФИО', bgcolor: '#8b5cf61a', color: '#8b5cf6' },
	device: { Icon: MonitorIcon, label: 'Устройство', bgcolor: '#f1f5f9', color: '#64748b' },
} as const

export const LicenseAssignmentsTab: FC<Props> = ({ license, assignments, isLoading, canWrite, onAssign }) => {
	const theme = useTheme()
	const isMobile = useMediaQuery(theme.breakpoints.down('sm'))
	const licenseId = license.id
	const [returnAssignment] = useReturnLicenseAssignmentMutation()
	const [returnTarget, setReturnTarget] = useState<ILicenseAssignment | null>(null)
	const [transferTarget, setTransferTarget] = useState<ILicenseAssignment | null>(null)
	const [query, setQuery] = useState('')
	const [siteIdFilter, setSiteIdFilter] = useState('all')
	// Меню «⋯» строки: якорь + выдача, над которой оно открыто.
	const [menuState, setMenuState] = useState<{ assignment: ILicenseAssignment; anchorEl: HTMLElement } | null>(null)
	const [linkTarget, setLinkTarget] = useState<{ assignment: ILicenseAssignment; mode: 'user' | 'equipment' } | null>(
		null,
	)
	const [splitTarget, setSplitTarget] = useState<ILicenseAssignment | null>(null)

	const handleReturn = async () => {
		if (!returnTarget) return
		try {
			await returnAssignment({ id: licenseId, assignmentId: returnTarget.id, body: { comment: '' } }).unwrap()
			toast.success('Выдача возвращена')
		} catch {
			// Ошибку уже показал apiSlice.
		}
		setReturnTarget(null)
	}

	if (isLoading)
		return (
			<Box sx={{ py: 6, display: 'flex', justifyContent: 'center' }}>
				<Loader />
			</Box>
		)

	const allAssignments = assignments ?? []
	const open = allAssignments.filter(a => !a.returnedAt)
	const closed = allAssignments.filter(a => a.returnedAt)
	const showSiteFilter = allAssignments.length > 10
	const hasSiteColumn = allAssignments.some(a => a.siteName)

	const sitesById = new Map<string, string>()
	allAssignments.forEach(a => {
		if (a.siteId && a.siteName) sitesById.set(a.siteId, a.siteName)
	})
	const siteOptions = [
		{ id: 'all', name: 'Все площадки' },
		...Array.from(sitesById.entries())
			.map(([id, name]) => ({ id, name }))
			.sort((x, y) => x.name.localeCompare(y.name, 'ru')),
	]

	const matchesFilter = (a: ILicenseAssignment) => {
		if (siteIdFilter !== 'all' && a.siteId !== siteIdFilter) return false
		const q = query.trim().toLowerCase()
		if (!q) return true
		return `${a.holderFullName} ${a.holderName} ${a.equipmentName} ${a.departmentName}`.toLowerCase().includes(q)
	}
	const visibleOpen = open.filter(matchesFilter)
	const visibleClosed = closed.filter(matchesFilter)

	const columnsSx = {
		display: 'grid',
		alignItems: 'center',
		gap: 2,
		px: { xs: 1.5, sm: 2 },
		gridTemplateColumns: {
			xs: 'minmax(0, 1fr) auto',
			sm: hasSiteColumn ? 'minmax(200px, 2fr) 130px 150px 110px 48px' : 'minmax(200px, 2fr) 130px 110px 48px',
		},
	} as const

	const headerCellSx = { fontSize: 12, fontWeight: 600, color: '#64748b' } as const

	const renderHeader = () => (
		<Box sx={{ ...columnsSx, py: 1.25, bgcolor: '#f8fafc', borderBottom: '1px solid #e5e7eb' }}>
			<Typography sx={headerCellSx}>Закреплена за</Typography>
			<Typography sx={{ ...headerCellSx, display: { xs: 'none', sm: 'block' } }}>Тип</Typography>
			{hasSiteColumn && (
				<Typography sx={{ ...headerCellSx, display: { xs: 'none', sm: 'block' } }}>Площадка</Typography>
			)}
			<Typography sx={{ ...headerCellSx, display: { xs: 'none', sm: 'block' } }}>Выдано</Typography>
			<Box />
		</Box>
	)

	const renderRow = (a: ILicenseAssignment) => {
		const kind = holderKindOf(a)
		const meta = KIND_META[kind]
		const KindIcon = meta.Icon
		const secondary = [
			isMobile && meta.label,
			isMobile && getDate(a.assignedAt),
			a.departmentName && `Отдел: ${a.departmentName}`,
			kind !== 'device' && a.equipmentName && `Оборудование: ${a.equipmentName}`,
			a.transferredFromHolderName && `Перенесена от: ${a.transferredFromHolderName}`,
			a.returnedAt && `Возвращено: ${getDate(a.returnedAt)}`,
			a.comment,
		]
			.filter(Boolean)
			.join(' · ')
		return (
			<Box
				key={a.id}
				sx={{
					...columnsSx,
					py: 1.25,
					bgcolor: '#fff',
					opacity: a.returnedAt ? 0.75 : 1,
					'&:not(:last-child)': { borderBottom: '1px solid #eef2f6' },
				}}
			>
				<Box sx={{ display: 'flex', alignItems: 'center', gap: 1.5, minWidth: 0 }}>
					<Box
						title={meta.label}
						sx={{
							width: 32,
							height: 32,
							// На мобильном плитка круглая (как аватар в макете), на десктопе — скруглённый квадрат.
							borderRadius: { xs: '50%', sm: '10px' },
							flexShrink: 0,
							display: 'flex',
							alignItems: 'center',
							justifyContent: 'center',
							bgcolor: meta.bgcolor,
							color: meta.color,
						}}
					>
						<KindIcon sx={{ fontSize: 16 }} />
					</Box>
					<Box sx={{ minWidth: 0 }}>
						{/* На мобильном имя переносится (как в макете), на десктопе
						    режется многоточием в пределах колонки таблицы. */}
						<Typography
							sx={{
								fontSize: 14,
								fontWeight: 600,
								color: '#111827',
								overflow: 'hidden',
								textOverflow: 'ellipsis',
								whiteSpace: { xs: 'normal', sm: 'nowrap' },
							}}
							title={licenseHolderLabel(a)}
						>
							{licenseHolderLabel(a)}
							{a.seats > 1 && (
								<Typography component='span' sx={{ fontSize: 14, fontWeight: 500, color: '#6b7280' }}>
									{` · ${a.seats} мест`}
								</Typography>
							)}
						</Typography>
						{secondary && (
							<Typography
								sx={{
									fontSize: '0.75rem',
									color: '#6b7280',
									overflow: 'hidden',
									textOverflow: 'ellipsis',
									whiteSpace: { xs: 'normal', sm: 'nowrap' },
								}}
								title={secondary}
							>
								{secondary}
							</Typography>
						)}
					</Box>
				</Box>
				<Typography sx={{ fontSize: 14, color: '#374151', display: { xs: 'none', sm: 'block' } }}>
					{meta.label}
				</Typography>
				{hasSiteColumn && (
					<Typography sx={{ fontSize: 14, color: '#374151', display: { xs: 'none', sm: 'block' } }} noWrap>
						{a.siteName || '—'}
					</Typography>
				)}
				<Typography sx={{ fontSize: 14, color: '#374151', display: { xs: 'none', sm: 'block' }, fontVariantNumeric: 'tabular-nums' }}>
					{getDate(a.assignedAt)}
				</Typography>
				{canWrite && !a.returnedAt ? (
					<Box sx={{ display: 'flex', justifyContent: 'flex-end' }}>
						<Tooltip title='Действия' placement='top'>
							<IconButton
								size='small'
								aria-label='Действия с выдачей'
								aria-haspopup='menu'
								onClick={e => setMenuState({ assignment: a, anchorEl: e.currentTarget })}
								sx={{
									color: '#64748b',
									p: isMobile ? 1.25 : 0.75,
									'&:hover': { color: 'primary.main', bgcolor: '#f8fafc' },
								}}
							>
								<MoreVerticalIcon sx={{ fontSize: 18 }} />
							</IconButton>
						</Tooltip>
					</Box>
				) : (
					<Box />
				)}
			</Box>
		)
	}

	const renderTable = (list: ILicenseAssignment[]) => (
		<Box sx={{ border: '1px solid #e5e7eb', borderRadius: '12px', overflow: 'hidden', bgcolor: '#fff' }}>
			{renderHeader()}
			{list.map(renderRow)}
		</Box>
	)

	const assignAction = canWrite ? (
		// Счётчик мест — под кнопкой: не ужимает строку поиска и привязан именно
		// к действию выдачи (объясняет disabled-состояние кнопки при лимите).
		// На мобильном кнопка — во всю ширину строки тулбара, счётчик под ней по центру.
		// На маленьких экранах кнопка выдачи — над поиском (порядок тулбара ниже),
		// поиск примыкает вплотную к таблице.
		<Box
			sx={{
				display: 'flex',
				flexDirection: 'column',
				alignItems: { xs: 'stretch', sm: 'flex-end' },
				gap: 0.25,
				flexShrink: 0,
				width: { xs: '100%', sm: 'auto' },
				order: { xs: -1, sm: 0 },
			}}
		>
			{hasFreeSeats(license) ? (
				<>
					<Button
						size='small'
						startIcon={<UserPlusIcon sx={{ fontSize: 14 }} />}
						onClick={onAssign}
						sx={{ ...softButtonSx, width: { xs: '100%', sm: 'auto' } }}
					>
						Выдать
					</Button>
					{license.totalSeats > 0 && (
						<Typography
							variant='caption'
							sx={{
								color: 'text.secondary',
								whiteSpace: 'nowrap',
								textAlign: { xs: 'center', sm: 'right' },
							}}
						>
							{`Занято ${license.usedSeats} из ${license.totalSeats} мест`}
						</Typography>
					)}
				</>
			) : (
				// Мест нет — статус-пилюля вместо disabled-кнопки (тултип на мобильных не виден).
				<Box
					component='span'
					sx={{ ...fullSeatsBadgeSx, width: { xs: '100%', sm: 'auto' }, justifyContent: 'center' }}
				>
					<Box component='span' sx={{ width: 6, height: 6, borderRadius: '50%', bgcolor: '#d97706' }} />
					Все места заняты ({license.usedSeats}/{license.totalSeats})
				</Box>
			)}
		</Box>
	) : undefined

	return (
		<Stack spacing={2}>
			{/* Тулбар и первая таблица — одной группой с малым интервалом:
			    поиск вплотную к таблице, общий spacing=2 только между секциями. */}
			<Stack spacing={1.25}>
				{/* Поиск, фильтр площадки и кнопка выдачи — одна строка без переноса
			    на десктопе; счётчик мест — под кнопкой (колонкой assignAction). */}
				<Box
					sx={{
						display: 'flex',
						gap: 2,
						flexWrap: { xs: 'wrap', sm: 'nowrap' },
						alignItems: hasFreeSeats(license) ? 'flex-start' : 'center',
					}}
				>
					<TextField
						fullWidth
						value={query}
						onChange={e => setQuery(e.target.value)}
						placeholder='Поиск по сотрудникам и устройствам'
						sx={{ flexGrow: 1, minWidth: { xs: 220, sm: 160 } }}
						slotProps={{
							input: {
								startAdornment: (
									<InputAdornment position='start'>
										<SearchIcon sx={{ fontSize: 18, color: 'text.secondary' }} />
									</InputAdornment>
								),
							},
						}}
					/>
					{showSiteFilter && siteOptions.length > 1 && (
						<Autocomplete
							options={siteOptions}
							getOptionLabel={option => option.name}
							getOptionKey={option => option.id}
							isOptionEqualToValue={(o, v) => o.id === v.id}
							value={siteOptions.find(o => o.id === siteIdFilter) ?? siteOptions[0]}
							onChange={(_e, value) => setSiteIdFilter(value?.id ?? 'all')}
							sx={{ width: 200 }}
							renderInput={params => <TextField {...params} placeholder='Площадка' />}
						/>
					)}
					{assignAction}
				</Box>

				{open.length === 0 && !isLoading ? (
					<Typography variant='body2' sx={{ color: '#6b7280' }}>
						Сейчас лицензия никому не выдана.
					</Typography>
				) : visibleOpen.length === 0 ? (
					<Typography variant='body2' sx={{ color: '#6b7280' }}>
						Ничего не нашлось по текущему поиску.
					</Typography>
				) : (
					renderTable(visibleOpen)
				)}
			</Stack>

			{closed.length > 0 && (
				<Box>
					<Typography sx={{ ...sectionLabelSx, display: 'block', mb: 1.25 }}>
						{`История возвратов (${closed.length})`}
					</Typography>
					{visibleClosed.length === 0 ? (
						<Typography variant='body2' sx={{ color: '#6b7280' }}>
							Ничего не нашлось по текущему поиску.
						</Typography>
					) : (
						renderTable(visibleClosed)
					)}
				</Box>
			)}

			<ConfirmDialog
				open={Boolean(returnTarget)}
				title='Возврат выдачи'
				message={`Вернуть места у «${returnTarget ? licenseHolderLabel(returnTarget) : ''}»? Лицензия освободит эти места для других сотрудников и устройств.`}
				confirmLabel='Вернуть'
				onConfirm={handleReturn}
				onCancel={() => setReturnTarget(null)}
			/>

			{transferTarget && (
				<TransferLicenseDialog
					open={Boolean(transferTarget)}
					onClose={() => setTransferTarget(null)}
					license={license}
					assignment={transferTarget}
				/>
			)}

			{/* Меню строки «⋯»: базовые действия всегда; привязка и разбиение —
			    только у свободных ФИО (импорт не разрешил держателя). */}
			<Menu
				anchorEl={menuState?.anchorEl ?? null}
				open={Boolean(menuState)}
				onClose={() => setMenuState(null)}
				slotProps={{ paper: { sx: { minWidth: 220 } } }}
			>
				{menuState && (
					<>
						<MenuItem
							onClick={() => {
								setTransferTarget(menuState.assignment)
								setMenuState(null)
							}}
						>
							<ListItemIcon>
								<ArrowRightLeftIcon fontSize='small' />
							</ListItemIcon>
							<ListItemText>Передать</ListItemText>
						</MenuItem>
						<MenuItem
							onClick={() => {
								setReturnTarget(menuState.assignment)
								setMenuState(null)
							}}
						>
							<ListItemIcon>
								<Undo2Icon fontSize='small' />
							</ListItemIcon>
							<ListItemText>Вернуть</ListItemText>
						</MenuItem>
						{!menuState.assignment.holderUserId && menuState.assignment.holderName.trim() !== '' && (
							<>
								<Divider />
								<MenuItem
									onClick={() => {
										setLinkTarget({ assignment: menuState.assignment, mode: 'user' })
										setMenuState(null)
									}}
								>
									<ListItemIcon>
										<UserPlusIcon fontSize='small' />
									</ListItemIcon>
									<ListItemText>Привязать к сотруднику…</ListItemText>
								</MenuItem>
								<MenuItem
									onClick={() => {
										setLinkTarget({ assignment: menuState.assignment, mode: 'equipment' })
										setMenuState(null)
									}}
								>
									<ListItemIcon>
										<MonitorIcon fontSize='small' />
									</ListItemIcon>
									<ListItemText>Привязать к оборудованию…</ListItemText>
								</MenuItem>
								<MenuItem
									onClick={() => {
										setSplitTarget(menuState.assignment)
										setMenuState(null)
									}}
								>
									<ListItemIcon>
										<ScissorsIcon fontSize='small' />
									</ListItemIcon>
									<ListItemText>Разбить на людей…</ListItemText>
								</MenuItem>
							</>
						)}
					</>
				)}
			</Menu>

			{linkTarget && (
				<LinkHolderDialog
					licenseId={license.id}
					assignment={linkTarget.assignment}
					mode={linkTarget.mode}
					onClose={() => setLinkTarget(null)}
				/>
			)}

			{splitTarget && (
				<SplitAssignmentDialog
					license={license}
					assignment={splitTarget}
					onClose={() => setSplitTarget(null)}
				/>
			)}
		</Stack>
	)
}
