import { type FC, useState } from 'react'
import {
	Box,
	Button,
	Dialog,
	DialogContent,
	IconButton,
	ListItemIcon,
	ListItemText,
	Menu,
	MenuItem,
	Stack,
	Tab,
	Tabs,
	Typography,
	useMediaQuery,
	useTheme,
} from '@mui/material'
import { FileKeyIcon, MoreVerticalIcon, PencilIcon, UserPlusIcon, XIcon } from 'lucide-mui'

import { Loader } from '@/components/Fallback/Loader'
import { useCheckPermissions } from '@/features/access/hooks/checkPerms'
import { PermRules } from '@/features/access/constants/permissions'
import { getDate } from '@/utils/date'
import type { ILicense } from '../types/license'
import { useGetLicenseAssignmentsQuery, useGetLicenseQuery } from '../licensesApiSlice'
import { LICENSE_STATUS_LABELS, hasFreeSeats, licenseDaysLeft, licenseStatusOf } from '../utils/licenseStatus'
import { AssignLicenseDialog } from './AssignLicenseDialog'
import { LICENSE_ACCENT } from './detailConsts'
import { DetailCard } from './DetailCard'
import { LicenseAssignmentsTab } from './LicenseAssignmentsTab'
import { LicenseDialog } from './LicenseDialog'
import { LicenseHoldersCard } from './LicenseHoldersCard'
import { SecretValue } from './SecretValue'
import { LicenseKeyHistoryTab } from './LicenseKeyHistoryTab'
import { LicenseRenewalTab } from './LicenseRenewalTab'

// Статус-чип шапки — как StatusChip в DetailHeader оборудования: прямоугольный,
// тонированный, без точки (пилюля с точкой остаётся в таблицах).
const HEADER_STATUS_COLORS: Record<string, string> = {
	active: '#16a34a',
	expiring: '#d97706',
	expired: '#dc2626',
	perpetual: '#64748b',
}

const HeaderStatusChip: FC<{ license: ILicense }> = ({ license }) => {
	const status = licenseStatusOf(license)
	const color = HEADER_STATUS_COLORS[status]
	const days = licenseDaysLeft(license)
	let label = LICENSE_STATUS_LABELS[status]
	if (status === 'expiring' && days !== null) label += ` · через ${days} дн.`
	if (status === 'expired' && days !== null) label += ` · ${-days} дн. назад`
	return (
		<Box
			component='span'
			sx={{
				px: 1,
				py: 0.25,
				borderRadius: '6px',
				fontSize: 12,
				fontWeight: 600,
				bgcolor: `${color}1a`,
				color,
				whiteSpace: 'nowrap',
			}}
		>
			{label}
		</Box>
	)
}

type Props = {
	open: boolean
	licenseId: string | null
	onClose: () => void
}

type TabKey = 'overview' | 'assignments' | 'renewal' | 'keys'

const fmtDate = (d: string | null) => (d ? getDate(d) : '—')

type SpecRow = { label: string; value: string; mono?: boolean; secret?: boolean; masked?: boolean }

// Характеристики лицензии — плоский список пар для сетки, как specsOf у оборудования.
// Секретные строки (ключ/пароль) рендерятся SecretValue: маска по умолчанию,
// раскрытие и копирование — по кнопкам; замаскированные сервером — без кнопок.
const specsOf = (license: ILicense): SpecRow[] => [
	{ label: 'Производитель', value: license.vendor || '—' },
	{ label: 'Идентификатор', value: license.externalId || '—', mono: Boolean(license.externalId) },
	{ label: 'Версия', value: license.version || '—' },
	{ label: 'Редакция / вид', value: license.edition || '—' },
	{ label: 'Логин', value: license.login || '—' },
	{
		label: 'Пароль',
		value: license.password || 'не указан',
		secret: Boolean(license.password),
		masked: license.passwordMasked,
	},
	{
		label: 'Ключ лицензии',
		value: license.licenseKey || 'не указан',
		secret: Boolean(license.licenseKey),
		masked: license.keyMasked,
	},
	{
		label: 'Действует до',
		value: license.expiresAt
			? `${fmtDate(license.expiresAt)} · автопродление: ${license.autoRenew ? 'да' : 'нет'}`
			: 'бессрочная',
	},
	{ label: 'Дата покупки', value: fmtDate(license.purchaseDate) },
	{ label: 'Площадка', value: license.siteName || '—' },
	{ label: 'Магазин', value: license.shop || '—' },
	{ label: 'Номер заказа', value: license.orderNumber || '—', mono: Boolean(license.orderNumber) },
	{ label: 'Дата активации', value: fmtDate(license.activationDate) },
	{ label: 'Задача на продление', value: license.renewalTaskEnabled ? 'включена' : 'отключена в карточке' },
	...(license.notes ? [{ label: 'Примечание', value: license.notes }] : []),
]

export const LicenseDetailModal: FC<Props> = ({ open, licenseId, onClose }) => {
	const theme = useTheme()
	const isMobile = useMediaQuery(theme.breakpoints.down('sm'))
	const [tab, setTab] = useState<TabKey>('overview')
	const [editOpen, setEditOpen] = useState(false)
	const [assignOpen, setAssignOpen] = useState(false)
	const [menuAnchor, setMenuAnchor] = useState<null | HTMLElement>(null)
	const closeMenu = () => setMenuAnchor(null)
	const canWrite = useCheckPermissions({ anyOf: [PermRules.Licenses.Write] })
	const canDelete = useCheckPermissions({ anyOf: [PermRules.Licenses.Delete] })

	const { data, isLoading } = useGetLicenseQuery(licenseId ?? '', { skip: !licenseId })
	const license: ILicense | undefined = data?.data
	const { data: assignmentsData } = useGetLicenseAssignmentsQuery(licenseId ?? '', { skip: !licenseId })
	const assignments = assignmentsData?.data ?? []
	const openHolders = assignments.filter(a => !a.returnedAt)
	const daysLeft = license ? licenseDaysLeft(license) : null

	return (
		<Dialog
			open={open}
			onClose={onClose}
			fullWidth
			fullScreen={isMobile}
			maxWidth='lg'
			slotProps={{
				paper: {
					sx: {
						borderRadius: { xs: 0, sm: '16px' },
						backgroundImage: 'none',
					},
				},
			}}
		>
			{!license ? (
				<Box sx={{ minHeight: 320, display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
					{isLoading ? <Loader /> : null}
				</Box>
			) : (
				<>
					<Box sx={{ px: { xs: 2, sm: 3 }, pt: { xs: 1.5, sm: 2.5 } }}>
						{/* Шапка — как DetailHeader оборудования: плитка иконки, название
						    со статус-пилюлей, подпись вендора/мест и действия справа. */}
						<Box
							sx={{
								display: 'flex',
								alignItems: 'center',
								gap: { xs: 1.5, sm: 2 },
								flexWrap: { xs: 'wrap', sm: 'nowrap' },
							}}
						>
							<Box
								sx={{
									display: { xs: 'none', sm: 'flex' },
									width: 48,
									height: 48,
									borderRadius: '12px',
									bgcolor: `${LICENSE_ACCENT}1a`,
									color: LICENSE_ACCENT,
									alignItems: 'center',
									justifyContent: 'center',
									flexShrink: 0,
								}}
							>
								<FileKeyIcon sx={{ fontSize: 24 }} />
							</Box>

							<Box sx={{ flexGrow: 1, minWidth: 0, flexBasis: { xs: 0, sm: 'auto' } }}>
								<Stack direction='row' spacing={1} sx={{ alignItems: 'center', flexWrap: 'wrap' }}>
									<Typography variant='h6' sx={{ fontWeight: 'bold', color: '#1f2937' }}>
										{license.name}
									</Typography>
									<HeaderStatusChip license={license} />
								</Stack>
								{/* Подпись на телефоне скрыта (как в DetailHeader): строку
								    отжимает название, а реквизиты есть в характеристиках. */}
								<Typography
									variant='body2'
									sx={{ color: '#6b7280', mt: 0.25, display: { xs: 'none', sm: 'block' } }}
								>
									{[license.vendor, license.version, license.edition, license.siteName]
										.filter(Boolean)
										.join(' · ')}
								</Typography>
							</Box>

							{canWrite && (
								<Stack
									direction='row'
									spacing={1}
									sx={{
										flexWrap: 'wrap',
										gap: 1,
										alignItems: 'center',
										order: { xs: 3, sm: 0 },
										flexBasis: { xs: '100%', sm: 'auto' },
									}}
								>
									{/* Действия — как в DetailHeader оборудования: одно меню
									    под тремя точками, а не ряд кнопок в шапке. */}
									<Button
										variant='outlined'
										size='small'
										onClick={e => setMenuAnchor(e.currentTarget)}
										sx={{ borderRadius: '8px', textTransform: 'none', gap: 0.5 }}
									>
										<MoreVerticalIcon sx={{ fontSize: 16 }} />
										Действия
									</Button>
									<Menu
										anchorEl={menuAnchor}
										open={Boolean(menuAnchor)}
										onClose={closeMenu}
										slotProps={{ paper: { sx: { minWidth: 200 } } }}
									>
										{/* Мест нет — выдавать нечего, пункт меню не показываем. */}
										{hasFreeSeats(license) && (
											<MenuItem
												onClick={() => {
													closeMenu()
													setAssignOpen(true)
												}}
											>
												<ListItemIcon>
													<UserPlusIcon sx={{ fontSize: 18 }} />
												</ListItemIcon>
												<ListItemText>Выдать лицензию</ListItemText>
											</MenuItem>
										)}
										<MenuItem
											onClick={() => {
												closeMenu()
												setEditOpen(true)
											}}
										>
											<ListItemIcon>
												<PencilIcon sx={{ fontSize: 18 }} />
											</ListItemIcon>
											<ListItemText>Редактировать</ListItemText>
										</MenuItem>
									</Menu>
								</Stack>
							)}
							<IconButton
								size='large'
								onClick={onClose}
								sx={{ color: '#9ca3af', order: { xs: 2, sm: 0 }, flexShrink: 0 }}
							>
								<XIcon sx={{ fontSize: 18 }} />
							</IconButton>
						</Box>

						<Tabs
							value={tab}
							onChange={(_e, value: TabKey) => setTab(value)}
							textColor='primary'
							indicatorColor='primary'
							variant={isMobile ? 'scrollable' : 'standard'}
							scrollButtons='auto'
							allowScrollButtonsMobile
							sx={{ mt: { xs: 1.5, sm: 2 }, borderBottom: '1px solid #eef2f6' }}
						>
							<Tab value='overview' label='Обзор' />
							<Tab value='assignments' label={`Выдачи (${openHolders.length})`} />
							<Tab value='renewal' label='Задачи на продление' />
							<Tab value='keys' label='История ключей' />
						</Tabs>
					</Box>

					<DialogContent
						dividers
						sx={{
							minHeight: { xs: 240, sm: 360 },
							bgcolor: '#fff',
							px: { xs: 2, sm: 3 },
							py: { xs: 2, sm: 2.5 },
						}}
					>
						{tab === 'overview' && (
							<Stack spacing={2}>
								{/* Держатели — карточка в духе HolderCard оборудования:
								    плитка, подпись, все пользователи строкой, бейдж
								    доступности и мягкая кнопка «Выдать» справа. */}
								<LicenseHoldersCard
									license={license}
									assignments={assignments}
									canWrite={canWrite}
									onAssign={() => setAssignOpen(true)}
								/>

								<DetailCard title='Характеристики' divided>
									<Box sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr', sm: '1fr 1fr' }, columnGap: 4 }}>
										{specsOf(license).map(spec => (
											<Box
												key={spec.label}
												sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 2, py: 0.75 }}
											>
												<Typography sx={{ fontSize: 14, color: '#64748b' }}>{spec.label}</Typography>
												{spec.secret ? (
													<SecretValue value={spec.value} masked={spec.masked} />
												) : spec.mono ? (
													<Box
														component='span'
														sx={{
															fontFamily: 'monospace',
															fontSize: 12,
															color: '#334155',
															bgcolor: '#f1f5f9',
															px: 0.75,
															py: 0.25,
															borderRadius: '6px',
														}}
													>
														{spec.value}
													</Box>
												) : (
													<Typography
														sx={{ fontSize: 14, fontWeight: 500, color: '#0f172a', textAlign: 'right' }}
													>
														{spec.value}
													</Typography>
												)}
											</Box>
										))}
									</Box>
									{daysLeft !== null && daysLeft <= 0 && (
										<Typography variant='caption' sx={{ color: '#b91c1c', display: 'block', mt: 1 }}>
											Срок действия истёк {-daysLeft} дн. назад. Продлите лицензию и обновите дату в карточке.
										</Typography>
									)}
								</DetailCard>
							</Stack>
						)}

						{tab === 'assignments' && (
							<LicenseAssignmentsTab
								license={license}
								assignments={assignments}
								isLoading={false}
								canWrite={canWrite}
								onAssign={() => setAssignOpen(true)}
							/>
						)}

						{tab === 'renewal' && <LicenseRenewalTab license={license} canWrite={canWrite} />}

						{tab === 'keys' && <LicenseKeyHistoryTab licenseId={license.id} />}
					</DialogContent>
				</>
			)}

			{license && assignOpen && (
				<AssignLicenseDialog open={assignOpen} onClose={() => setAssignOpen(false)} license={license} />
			)}
			{license && editOpen && (
				<LicenseDialog
					key={license.id}
					open={editOpen}
					onClose={() => setEditOpen(false)}
					license={license}
					canDelete={canDelete}
					onDeleted={onClose}
				/>
			)}
		</Dialog>
	)
}
