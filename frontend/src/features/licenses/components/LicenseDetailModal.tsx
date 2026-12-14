import { type FC, useState } from 'react'
import {
	Box,
	Button,
	Chip,
	Dialog,
	DialogContent,
	IconButton,
	Stack,
	Tab,
	Tabs,
	Typography,
	useMediaQuery,
	useTheme,
} from '@mui/material'
import { FileKeyIcon, PencilIcon, UserPlusIcon, XIcon } from 'lucide-mui'

import { Loader } from '@/components/Fallback/Loader'
import { useCheckPermissions } from '@/features/access/hooks/checkPerms'
import { PermRules } from '@/features/access/constants/permissions'
import { getDate } from '@/utils/date'
import type { ILicense } from '../types/license'
import { useGetLicenseAssignmentsQuery, useGetLicenseQuery } from '../licensesApiSlice'
import { licenseDaysLeft, licenseHolderLabel } from '../utils/licenseStatus'
import { AssignLicenseDialog } from './AssignLicenseDialog'
import { LICENSE_ACCENT, softButtonSx, solidButtonSx } from './detailConsts'
import { DetailCard } from './DetailCard'
import { LicenseAssignmentsTab } from './LicenseAssignmentsTab'
import { LicenseDialog } from './LicenseDialog'
import { LicenseRenewalTab } from './LicenseRenewalTab'
import { LicenseStatusBadge, SeatsProgress } from './LicenseStatusBadge'

type Props = {
	open: boolean
	licenseId: string | null
	onClose: () => void
}

type TabKey = 'overview' | 'assignments' | 'renewal'

const fmtDate = (d: string | null) => (d ? getDate(d) : '—')

// Характеристики лицензии — плоский список пар для сетки, как specsOf у оборудования.
const specsOf = (license: ILicense) => [
	{ label: 'Производитель', value: license.vendor || '—' },
	{
		label: 'Ключ лицензии',
		value: license.keyMasked ? 'скрыт (нет права на запись)' : license.licenseKey || 'не указан',
		mono: !license.keyMasked && Boolean(license.licenseKey),
	},
	{
		label: 'Действует до',
		value: license.expiresAt
			? `${fmtDate(license.expiresAt)} · автопродление: ${license.autoRenew ? 'да' : 'нет'}`
			: 'бессрочная',
	},
	{ label: 'Дата покупки', value: fmtDate(license.purchaseDate) },
	{ label: 'Площадка', value: license.siteName || '—' },
	{ label: 'Поставщик', value: license.supplier || '—' },
	{ label: 'Цена покупки', value: license.purchasePrice ?? '—' },
	{ label: 'Задача на продление', value: license.renewalTaskEnabled ? 'включена' : 'отключена в карточке' },
	...(license.notes ? [{ label: 'Примечание', value: license.notes }] : []),
]

export const LicenseDetailModal: FC<Props> = ({ open, licenseId, onClose }) => {
	const theme = useTheme()
	const isMobile = useMediaQuery(theme.breakpoints.down('sm'))
	const [tab, setTab] = useState<TabKey>('overview')
	const [editOpen, setEditOpen] = useState(false)
	const [assignOpen, setAssignOpen] = useState(false)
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
									<LicenseStatusBadge license={license} />
								</Stack>
								<Typography variant='body2' sx={{ color: '#6b7280' }}>
									{[license.vendor, license.siteName].filter(Boolean).join(' · ')}
								</Typography>
							</Box>

							{canWrite && (
								<Stack direction='row' spacing={1} sx={{ flexShrink: 0 }}>
									<Button
										size='small'
										startIcon={<UserPlusIcon sx={{ fontSize: 14 }} />}
										sx={solidButtonSx}
										onClick={() => setAssignOpen(true)}
									>
										Выдать
									</Button>
									<Button
										size='small'
										startIcon={<PencilIcon sx={{ fontSize: 14 }} />}
										sx={softButtonSx}
										onClick={() => setEditOpen(true)}
									>
										Изменить
									</Button>
								</Stack>
							)}
							<IconButton size='small' onClick={onClose} aria-label='Закрыть' sx={{ flexShrink: 0 }}>
								<XIcon sx={{ fontSize: 20 }} />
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
							<Tab label='Обзор' sx={{ textTransform: 'none' }} />
							<Tab label={`Выдачи (${openHolders.length})`} sx={{ textTransform: 'none' }} />
							<Tab label='Задачи на продление' sx={{ textTransform: 'none' }} />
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
								<DetailCard
									title='Места и держатели'
									action={
										canWrite ? (
											<Button
												size='small'
												startIcon={<UserPlusIcon sx={{ fontSize: 14 }} />}
												sx={softButtonSx}
												onClick={() => setAssignOpen(true)}
											>
												Выдать
											</Button>
										) : undefined
									}
								>
									<Box sx={{ display: 'flex', alignItems: 'baseline', gap: 1 }}>
										<Typography sx={{ fontSize: 28, fontWeight: 700, color: '#0f172a' }}>
											{license.usedSeats}
										</Typography>
										<Typography sx={{ fontSize: 14, color: '#64748b' }}>
											{license.totalSeats > 0
												? `из ${license.totalSeats} мест занято`
												: 'выдач (лимит не задан)'}
										</Typography>
									</Box>
									<Box sx={{ maxWidth: 360, mt: 1.5 }}>
										<SeatsProgress license={license} />
									</Box>
									<Box sx={{ mt: 2 }}>
										<Typography variant='caption' sx={{ color: '#94a3b8', fontWeight: 600, display: 'block', mb: 0.75 }}>
											ПОЛЬЗУЮТСЯ СЕЙЧАС
										</Typography>
										{openHolders.length === 0 ? (
											<Typography variant='body2' sx={{ color: '#6b7280' }}>
												никто не пользуется
											</Typography>
										) : (
											<Box sx={{ display: 'flex', gap: 0.75, flexWrap: 'wrap' }}>
												{openHolders.map(a => (
													<Chip
														key={a.id}
														size='small'
														label={`${licenseHolderLabel(a)}${a.seats > 1 ? ` · ${a.seats} мест` : ''}`}
														sx={{ bgcolor: '#eff6ff', color: '#2563eb', fontWeight: 500 }}
													/>
												))}
											</Box>
										)}
									</Box>
								</DetailCard>

								<DetailCard title='Характеристики' divided>
									<Box sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr', sm: '1fr 1fr' }, columnGap: 4 }}>
										{specsOf(license).map(spec => (
											<Box
												key={spec.label}
												sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 2, py: 0.75 }}
											>
												<Typography sx={{ fontSize: 14, color: '#64748b' }}>{spec.label}</Typography>
												{spec.mono ? (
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
								licenseId={license.id}
								assignments={assignments}
								isLoading={false}
								canWrite={canWrite}
								onAssign={() => setAssignOpen(true)}
							/>
						)}

						{tab === 'renewal' && <LicenseRenewalTab license={license} canWrite={canWrite} />}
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
