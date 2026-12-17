import type { FC } from 'react'
import { Box, Button, IconButton, TableCell, TableRow, Tooltip, Typography } from '@mui/material'
import { ChevronDownIcon, ChevronRightIcon, FileKeyIcon, RefreshCwIcon, UserPlusIcon, XIcon } from 'lucide-mui'

import { getShortDate } from '@/utils/date'
import { pluralize } from '@/utils/plural'
import type { ILicense, ILicenseHolderRef } from '../../types/license'
import { expiringSoonColor, hasFreeSeats, licenseDaysLeft, licenseStatusOf } from '../../utils/licenseStatus'
import { HOLDER_KIND_META, LICENSE_ACCENT, softButtonSx } from '../detailConsts'
import { LicenseStatusBadge, SeatsProgress } from '../LicenseStatusBadge'
import { HoldersCell } from './HoldersCell'
import { LICENSES_TABLE_COLUMNS } from './LicensesTable'

type Props = {
	license: ILicense
	onOpen: (id: string) => void
	// Раскрытие держателей — состоянием контейнера списка (как описания
	// в заявках: дефолт+исключения в localStorage, «развернуть все» в шапке).
	expanded: boolean
	onToggleHolders: () => void
	canWrite: boolean
	onAssignFreeSeat: () => void
	onDetachHolder: (holder: ILicenseHolderRef) => void
	// «Продлить» — открыть редактирование даты окончания, а не создать задачу.
	onExtend: () => void
}

// Строка таблицы лицензий (десктоп): иконная плитка, название с подписью и
// колонки мест/даты/площадки/статуса. Истёкшие подсвечены красным фоном.
export const LicenseRow: FC<Props> = ({
	license,
	onOpen,
	expanded,
	onToggleHolders,
	canWrite,
	onAssignFreeSeat,
	onDetachHolder,
	onExtend,
}) => {
	const status = licenseStatusOf(license)
	const expired = status === 'expired'
	const showRenew = canWrite && Boolean(license.expiresAt) && (status === 'expiring' || status === 'expired')
	// Отсчёт срочности живёт под датой (бейдж статуса — только состояние одной
	// строкой): истекающим — градиент по дням, истёкшим — красный «N дней назад».
	const daysLeft = licenseDaysLeft(license)
	const expirySubline =
		status === 'expiring' && daysLeft !== null
			? { text: `через ${daysLeft} ${pluralize(daysLeft, ['день', 'дня', 'дней'])}`, color: expiringSoonColor(daysLeft) }
			: status === 'expired' && daysLeft !== null
				? { text: `${-daysLeft} ${pluralize(-daysLeft, ['день', 'дня', 'дней'])} назад`, color: '#dc2626' }
				: null
	const people = license.holders.filter(h => h.kind !== 'device')
	const devices = license.holders.filter(h => h.kind === 'device')

	// Действия («Продлить» в шапке, «Добавить» в строке) показываем только в
	// первой непустой группе — иначе они дублируются в «Сотрудники» и «Устройства».
	const renderHoldersGroup = (title: string, items: ILicenseHolderRef[], withActions = false) => (
		<Box>
			<Box sx={{ display: 'flex', alignItems: 'center', mb: 0.5 }}>
				<Typography
					sx={{
						fontSize: 11,
						fontWeight: 700,
						color: '#64748b',
						textTransform: 'uppercase',
						letterSpacing: '0.04em',
						lineHeight: 1,
					}}
				>
					{title} · {items.length}
				</Typography>

				{withActions && showRenew && (
					<Button
						size='small'
						variant='text'
						onClick={e => {
							e.stopPropagation()
							onExtend()
						}}
						sx={{
							textTransform: 'none',
							color: '#64748b',
							fontSize: 12,
							ml: 'auto',
							'&:hover': { color: 'primary.main', bgcolor: 'transparent' },
						}}
					>
						<RefreshCwIcon sx={{ fontSize: 14, mr: 1 }} />
						Продлить
					</Button>
				)}
			</Box>

			<Box sx={{ display: 'flex', flexWrap: 'wrap', columnGap: 1.5, rowGap: 0.5 }}>
				{items.map(h => {
					const Icon = HOLDER_KIND_META[h.kind].Icon
					return (
						<Box key={h.id} sx={{ display: 'inline-flex', alignItems: 'center', gap: 0.75 }}>
							<Icon sx={{ fontSize: 16, color: HOLDER_KIND_META[h.kind].color, flexShrink: 0 }} />
							<Typography sx={{ fontSize: '0.825rem', whiteSpace: 'pre-wrap' }}>{h.label}</Typography>
							{canWrite && (
								<Tooltip title='Открепить' placement='top'>
									<IconButton
										size='small'
										aria-label={`Открепить ${h.label}`}
										onClick={e => {
											e.stopPropagation()
											onDetachHolder(h)
										}}
										sx={{ p: 0.25, color: '#9ca3af', '&:hover': { color: '#dc2626' } }}
									>
										<XIcon sx={{ fontSize: 14 }} />
									</IconButton>
								</Tooltip>
							)}
						</Box>
					)
				})}

				{withActions && canWrite && hasFreeSeats(license) ? (
					<Button
						aria-label='Добавить сотрудника или устройство'
						onClick={e => {
							e.stopPropagation()
							onAssignFreeSeat()
						}}
						sx={{
							...softButtonSx,
							bgcolor: 'transparent',
							border: '1px dashed #7b9fee',
							py: 0.25,
							px: 1,
						}}
					>
						<UserPlusIcon sx={{ fontSize: 14, mr: 1 }} /> Добавить
					</Button>
				) : null}
			</Box>
		</Box>
	)
	// Подпись различает одноимённые лицензии: категория/версия/редакция/идентификатор.
	const subtitle = [license.categoryName, license.version, license.edition, license.externalId, license.shop]
		.filter(Boolean)
		.join(' · ')

	return (
		<>
			<TableRow
				hover
				onClick={() => onOpen(license.id)}
				sx={{
					cursor: 'pointer',
					bgcolor: expired ? '#ef444408' : undefined,
					borderBottom: '1px solid #f3f4f6',
					'&:hover': { bgcolor: expired ? '#fef2f2' : '#f5f5f5' },
					'&:last-child td': { border: 0 },
				}}
			>
				{/* Шевронная колонка кликабельна целиком, как в таблице заявок:
				    клик по ячейке (не только по кнопке) разворачивает строку и
				    не открывает карточку (stopPropagation). */}
				<TableCell
					sx={{ width: 44, px: 0.5, cursor: license.holders.length > 0 ? 'pointer' : 'default' }}
					onClick={e => {
						if (license.holders.length === 0) return
						e.stopPropagation()
						onToggleHolders()
					}}
				>
					{license.holders.length > 0 ? (
						<Tooltip title={expanded ? 'Скрыть, за кем закреплена' : 'Показать, за кем закреплена'} placement='top'>
							<IconButton
								size='small'
								aria-label={expanded ? 'Скрыть, за кем закреплена' : 'Показать, за кем закреплена'}
								sx={{ color: '#9ca3af' }}
							>
								{expanded ? (
									<ChevronDownIcon sx={{ fontSize: 18 }} />
								) : (
									<ChevronRightIcon sx={{ fontSize: 18 }} />
								)}
							</IconButton>
						</Tooltip>
					) : (
						<ChevronRightIcon sx={{ fontSize: 18, color: '#cbd5e1', ml: 1 }} />
					)}
				</TableCell>
				<TableCell>
					<Box sx={{ display: 'flex', alignItems: 'center', gap: 1, minWidth: 0 }}>
						<Box
							sx={{
								width: 34,
								height: 34,
								borderRadius: '10px',
								bgcolor: `${LICENSE_ACCENT}1a`,
								color: LICENSE_ACCENT,
								display: 'flex',
								alignItems: 'center',
								justifyContent: 'center',
								flexShrink: 0,
							}}
						>
							<FileKeyIcon sx={{ fontSize: 18 }} />
						</Box>
						<Box sx={{ minWidth: 0, flexGrow: 1 }}>
							<Tooltip title={license.name} placement='top'>
								<Typography
									sx={{
										fontWeight: 600,
										color: '#111827',
										fontSize: '0.875rem',
										overflow: 'hidden',
										textOverflow: 'ellipsis',
										whiteSpace: 'nowrap',
									}}
								>
									{license.name}
								</Typography>
							</Tooltip>
							{subtitle && (
								<Typography
									sx={{
										fontSize: '0.75rem',
										color: '#6b7280',
										overflow: 'hidden',
										textOverflow: 'ellipsis',
										whiteSpace: 'nowrap',
									}}
								>
									{subtitle}
								</Typography>
							)}
						</Box>
					</Box>
				</TableCell>
				{/* Кликабельна вся ячейка целиком (не только строка текста внутри):
				    промах по паддингам не должен открывать карточку вместо раскрытия. */}
				<TableCell
					sx={{ cursor: license.holders.length > 0 ? 'pointer' : 'default' }}
					onClick={e => {
						if (license.holders.length === 0) return
						e.stopPropagation()
						onToggleHolders()
					}}
				>
					<HoldersCell
						holders={license.holders ?? []}
						onToggle={license.holders.length > 0 ? onToggleHolders : undefined}
					/>
				</TableCell>
				<TableCell>
					<SeatsProgress license={license} />
				</TableCell>
				<TableCell>
					<Typography
						sx={{
							fontSize: '0.875rem',
							color: expired ? '#b91c1c' : '#374151',
							fontWeight: expired ? 600 : 400,
							fontVariantNumeric: 'tabular-nums',
						}}
						noWrap
					>
						{/* Неактивированная со сроком — прочерк, а не «бессрочная»: даты ещё нет. */}
						{license.expiresAt ? getShortDate(license.expiresAt) : license.termMonths ? '—' : 'бессрочная'}
					</Typography>
					{expirySubline && (
						<Typography
							sx={{
								fontSize: '0.72rem',
								fontWeight: 600,
								color: expirySubline.color,
								fontVariantNumeric: 'tabular-nums',
								mt: 0.25,
								lineHeight: 1.2,
							}}
							noWrap
						>
							{expirySubline.text}
						</Typography>
					)}
				</TableCell>
				<TableCell>
					<Typography sx={{ fontSize: '0.875rem', color: '#6b7280' }} noWrap>
						{license.siteName || '—'}
					</Typography>
				</TableCell>
				<TableCell>
					<LicenseStatusBadge license={license} />
				</TableCell>
			</TableRow>

			{/* Раскрытие — отдельной строкой-подложкой на всю таблицу, как описание
			    в заявках (TaskRow): серая плашка с левым акцентом, внутри — все
			    держатели с иконками типов. */}
			{expanded && license.holders.length > 0 && (
				<TableRow sx={{ borderBottom: '1px solid #f3f4f6' }}>
					<TableCell colSpan={LICENSES_TABLE_COLUMNS} sx={{ px: 2.5, py: 2 }}>
						<Box
							sx={{
								px: 1.5,
								py: 0.5,
								borderLeft: `3px solid ${LICENSE_ACCENT}`,
								background: '#f5f6f8',
								borderRadius: '0 8px 8px 0',
							}}
						>
							{/* Держатели сгруппированы людьми/устройствами одной переносимой
							    строкой в каждой группе, как текст описания в заявках. */}
							<Box sx={{ display: 'flex', flexDirection: 'column', gap: 1 }}>
								{people.length > 0 && renderHoldersGroup('Сотрудники', people, true)}
								{devices.length > 0 && renderHoldersGroup('Устройства', devices, people.length === 0)}
							</Box>
						</Box>
					</TableCell>
				</TableRow>
			)}
		</>
	)
}
