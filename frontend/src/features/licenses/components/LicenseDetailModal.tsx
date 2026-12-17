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
import { pluralize } from '@/utils/plural'
import type { ILicense } from '../types/license'
import {
	useGetLicenseAssignmentsQuery,
	useGetLicenseQuery,
	useGetLicenseRenewalTasksQuery,
	useLogLicenseKeyRevealMutation,
} from '../licensesApiSlice'
import { LICENSE_STATUS_LABELS, hasFreeSeats, licenseDaysLeft, licenseStatusOf } from '../utils/licenseStatus'
import { AssignLicenseDialog } from './AssignLicenseDialog'
import { LICENSE_ACCENT } from './detailConsts'
import { DetailCard } from './DetailCard'
import { LicenseAssignmentsTab } from './LicenseAssignmentsTab'
import { LicenseDialog } from './LicenseDialog'
import { LicenseHoldersCard } from './LicenseHoldersCard'
import { SecretValue } from './SecretValue'
import { LicenseKeyHistoryTab } from './LicenseKeyHistoryTab'
import { LicenseAttachments } from './LicenseAttachments'
import { LicenseHistoryTab } from './LicenseHistoryTab'
import { LicenseRenewalTab } from './LicenseRenewalTab'

// Статус-чип шапки — как StatusChip в DetailHeader оборудования: прямоугольный,
// тонированный, без точки (пилюля с точкой остаётся в таблицах).
const HEADER_STATUS_COLORS: Record<string, string> = {
	active: '#16a34a',
	expiring: '#d97706',
	expired: '#dc2626',
	perpetual: '#64748b',
	pending: '#64748b',
}

const HeaderStatusChip: FC<{ license: ILicense }> = ({ license }) => {
	const status = licenseStatusOf(license)
	// Только состояние: истекающая — «Активна». Срочность — один раз в спеках
	// под датой («осталось N дней» с градиентом), здесь дубля нет.
	const displayStatus = status === 'expiring' ? 'active' : status
	const color = HEADER_STATUS_COLORS[displayStatus]
	const label = LICENSE_STATUS_LABELS[displayStatus]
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
				fontVariantNumeric: 'tabular-nums',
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

type TabKey = 'overview' | 'assignments' | 'history' | 'renewal' | 'keys' | 'attachments'

const fmtDate = (d: string | null) => (d ? getDate(d) : '—')

type SpecRow = { label: string; value: string; mono?: boolean; secret?: boolean; masked?: boolean; badge?: boolean }

// Имя поля секрета для аудита раскрытия — как его ждёт бэкенд (LogKeyReveal).
const secretFieldOf = (label: string): string =>
	label === 'Пароль' ? 'password' : label === 'Ключ на карточке' ? 'cardKey' : 'licenseKey'

// Характеристики лицензии — плоский список пар для сетки, как specsOf у оборудования.
// Секретные строки (ключ/пароль) рендерятся SecretValue: маска по умолчанию,
// раскрытие и копирование — по кнопкам; замаскированные сервером — без кнопок.
const specsOf = (license: ILicense): SpecRow[] => [
	{ label: 'Категория', value: license.categoryName || '—' },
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
		label: 'Ключ на карточке',
		value: license.cardKey || 'не указан',
		secret: Boolean(license.cardKey),
		masked: license.cardKeyMasked,
	},
	{
		label: 'Действует до',
		value: license.expiresAt ? fmtDate(license.expiresAt) : license.termMonths ? 'после активации' : 'бессрочная',
	},
	{
		label: 'Автопродление',
		value: license.autoRenew ? 'Включено' : 'Выключено',
		badge: true,
	},
	{ label: 'Дата покупки', value: fmtDate(license.purchaseDate) },
	{ label: 'Площадка', value: license.siteName || '—' },
	{ label: 'Магазин', value: license.shop || '—' },
	{ label: 'Номер заказа', value: license.orderNumber || '—', mono: Boolean(license.orderNumber) },
	{ label: 'Дата активации', value: fmtDate(license.activationDate) },
	...(license.notes ? [{ label: 'Примечание', value: license.notes }] : []),
]

export const LicenseDetailModal: FC<Props> = ({ open, licenseId, onClose }) => {
	const theme = useTheme()
	const isMobile = useMediaQuery(theme.breakpoints.down('sm'))
	const [tab, setTab] = useState<TabKey>('overview')
	// По умолчанию в характеристиках только заполненные строки; пустые (—)
	// прячутся под «Все характеристики», чтобы не тонуть в прочерках.
	const [showAllSpecs, setShowAllSpecs] = useState(false)
	const [editOpen, setEditOpen] = useState(false)
	const [assignOpen, setAssignOpen] = useState(false)
	const [menuAnchor, setMenuAnchor] = useState<null | HTMLElement>(null)
	const closeMenu = () => setMenuAnchor(null)
	const canWrite = useCheckPermissions({ anyOf: [PermRules.Licenses.Write] })
	const canDelete = useCheckPermissions({ anyOf: [PermRules.Licenses.Delete] })
	// История изменений — тот же гейт, что у эндпоинта журнала активности.
	const canReadActivityLog = useCheckPermissions({ anyOf: [PermRules.ActivityLog.Read] })
	// Раскрытие секретов в характеристиках пишется в журнал (best-effort:
	// показ не должен зависеть от успеха аудита).
	const [logKeyReveal] = useLogLicenseKeyRevealMutation()

	const { data, isLoading } = useGetLicenseQuery(licenseId ?? '', { skip: !licenseId })
	const license: ILicense | undefined = data?.data
	const { data: assignmentsData } = useGetLicenseAssignmentsQuery(licenseId ?? '', { skip: !licenseId })
	const assignments = assignmentsData?.data ?? []
	const openHolders = assignments.filter(a => !a.returnedAt)
	// Счётчик на табе продления — как число задач в заголовке самой вкладки.
	const { data: renewalTasksData } = useGetLicenseRenewalTasksQuery(licenseId ?? '', { skip: !licenseId })
	const renewalTasksCount = renewalTasksData?.data?.length ?? 0
	const daysLeft = license ? licenseDaysLeft(license) : null
	const specs = license ? specsOf(license) : []
	const visibleSpecs = showAllSpecs ? specs : specs.filter(s => s.value !== '—' && s.value !== 'не указан')
	// Дата — обычным текстом как в остальных строках; градацию по срочности
	// несёт только «осталось N дней»: чем меньше дней, тем краснее.
	const dueText = !license?.expiresAt
		? license?.termMonths
			? `после активации · ${license.termMonths} ${pluralize(license.termMonths, ['месяц', 'месяца', 'месяцев'])}`
			: 'Бессрочно'
		: fmtDate(license.expiresAt)
	const dueRemaining =
		daysLeft !== null && daysLeft > 0
			? `осталось ${daysLeft} ${pluralize(daysLeft, ['день', 'дня', 'дней'])}`
			: null
	// Градация от нейтрального: большой запас серый, ближе к сроку — теплее.
	const dueRemainingColor =
		daysLeft === null
			? undefined
			: daysLeft <= 7
				? '#dc2626'
				: daysLeft <= 14
					? '#ea580c'
					: daysLeft <= 30
						? '#d97706'
						: '#64748b'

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
									{/* На мобильном пилюля уезжает в ряд действий ниже: у названия
									    с крестиком своя строка, пилюля под ним выглядела оторванно. */}
									<Box sx={{ display: { xs: 'none', sm: 'block' } }}>
										<HeaderStatusChip license={license} />
									</Box>
								</Stack>
								{/* Подпись на телефоне скрыта (как в DetailHeader): строку
								    отжимает название, а реквизиты есть в характеристиках. */}
								<Typography
									variant='body2'
									sx={{ color: '#6b7280', mt: 0.25, display: { xs: 'none', sm: 'block' } }}
								>
									{[license.version, license.edition, license.siteName]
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
									<Box sx={{ display: { xs: 'block', sm: 'none' } }}>
										<HeaderStatusChip license={license} />
									</Box>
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
							sx={{
								mt: { xs: 0.5, sm: 1 },
								borderBottom: '1px solid #eef2f6',
								// Узкие табы на мобильном: четыре подписи должны влезать без скролла.
								'& .MuiTab-root': { minWidth: 'auto', px: { xs: 1, sm: 2 } },
							}}
						>
							<Tab value='overview' label='Обзор' />
							<Tab value='attachments' label='Вложения' />
							<Tab value='assignments' label={`Выдачи (${openHolders.length})`} />
							{canReadActivityLog && <Tab value='history' label='История' />}
							<Tab value='renewal' label={`Задачи (${renewalTasksCount})`} />
							<Tab value='keys' label='Ключи' />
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
									onOpenAssignments={() => setTab('assignments')}
								/>

								<DetailCard title='Характеристики' divided>
									<Box
										sx={{
											display: 'grid',
											gridTemplateColumns: { xs: '1fr', sm: '1fr 1fr' },
											columnGap: 4,
										}}
									>
										{visibleSpecs.map(spec => (
											<Box
												key={spec.label}
												sx={{
													display: 'flex',
													alignItems: 'center',
													justifyContent: 'space-between',
													gap: 2,
													py: 0.75,
												}}
											>
												<Typography
													sx={{
														fontSize: 14,
														color: '#64748b',
														whiteSpace: 'nowrap',
														flexShrink: 0,
													}}
												>
													{spec.label}
												</Typography>
												{spec.label === 'Действует до' ? (
													<Typography
														sx={{
															fontSize: 14,
															fontWeight: 500,
															color: '#0f172a',
															textAlign: 'right',
															minWidth: 0,
															fontVariantNumeric: 'tabular-nums',
														}}
													>
														{dueText}
														{dueRemaining && (
															<>
																{' · '}
																{/* На мобильном остаток — отдельной строкой под датой, а не обрубком «…5 / дней». */}
																<Box
																	component='span'
																	sx={{
																		color: dueRemainingColor,
																		fontWeight: 600,
																		fontSize: '0.8rem',
																		display: { xs: 'block', sm: 'inline' },
																	}}
																>
																	{dueRemaining}
																</Box>
															</>
														)}
													</Typography>
												) : spec.secret ? (
													<SecretValue
														value={spec.value}
														masked={spec.masked}
														maskTail={spec.label.includes('Ключ')}
														onReveal={() =>
															logKeyReveal({
																id: license.id,
																field:
																	secretFieldOf(spec.label),
																action: 'revealed',
															})
														}
														onCopy={() =>
															logKeyReveal({
																id: license.id,
																field:
																	secretFieldOf(spec.label),
																action: 'copied',
															})
														}
													/>
												) : spec.badge ? (
													<Box
														component='span'
														sx={{
															px: 1,
															py: 0.25,
															borderRadius: '999px',
															fontSize: 12,
															fontWeight: 600,
															whiteSpace: 'nowrap',
															bgcolor: spec.value.startsWith('Включ')
																? '#ecfdf5'
																: '#f1f5f9',
															color: spec.value.startsWith('Включ')
																? '#047857'
																: '#64748b',
														}}
													>
														{spec.value}
													</Box>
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
														sx={{
															fontSize: 14,
															fontWeight: 500,
															color: '#0f172a',
															textAlign: 'right',
														}}
													>
														{spec.value}
													</Typography>
												)}
											</Box>
										))}
									</Box>
									{visibleSpecs.length < specs.length && !showAllSpecs && (
										<Button
											size='small'
											variant='text'
											onClick={() => setShowAllSpecs(true)}
											sx={{ textTransform: 'none', px: 0, mt: 0.5 }}
										>
											Все характеристики
										</Button>
									)}
									{showAllSpecs && (
										<Button
											size='small'
											variant='text'
											onClick={() => setShowAllSpecs(false)}
											sx={{ textTransform: 'none', px: 0, mt: 0.5 }}
										>
											Скрыть пустые поля
										</Button>
									)}
									{daysLeft !== null && daysLeft <= 0 && (
										<Typography
											variant='caption'
											sx={{ color: '#b91c1c', display: 'block', mt: 1 }}
										>
											Срок действия истёк {-daysLeft} дн. назад. Продлите лицензию и обновите дату
											в карточке.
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

						{tab === 'history' && canReadActivityLog && (
							<LicenseHistoryTab licenseId={license.id} assignments={assignments} />
						)}

						{tab === 'renewal' && <LicenseRenewalTab license={license} canWrite={canWrite} />}

						{tab === 'attachments' && <LicenseAttachments licenseId={license.id} canWrite={canWrite} />}

						{tab === 'keys' && (
							<LicenseKeyHistoryTab
								licenseId={license.id}
								currentKey={license.licenseKey}
								currentKeyMasked={license.keyMasked}
								currentKeySince={license.createdAt}
								currentKeyUntil={license.expiresAt}
								canWrite={canWrite}
								onReplaceKey={() => setEditOpen(true)}
							/>
						)}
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
