import type { FC } from 'react'
import { Box, Stack, Tooltip, Typography } from '@mui/material'
import { CalendarDaysIcon, FileKeyIcon, UsersIcon } from 'lucide-mui'

import { getShortDate } from '@/utils/date'
import { pluralize } from '@/utils/plural'
import type { ILicense } from '../types/license'
import { expiringSoonColor, licenseDaysLeft, licenseStatusOf } from '../utils/licenseStatus'
import { shortenPersonName } from '../utils/holderName'
import { LICENSE_ACCENT } from './detailConsts'
import { LicenseStatusBadge, SeatsChip } from './LicenseStatusBadge'

type Props = {
	license: ILicense
	onOpen: (id: string) => void
}

// Мобильная карточка лицензии — аналог EquipmentCard: иконная плитка, название
// на всю ширину (до двух строк), подпись и ряд чипов снизу.
export const LicenseCard: FC<Props> = ({ license, onOpen }) => {
	const status = licenseStatusOf(license)
	const expired = status === 'expired'
	// Бейдж — только состояние; срочность несёт строка даты под ним (как в
	// таблице под колонкой «Действует до»), иначе в карточке она терялась бы.
	const daysLeft = licenseDaysLeft(license)
	const expirySubline =
		status === 'expiring' && daysLeft !== null
			? { text: `через ${daysLeft} ${pluralize(daysLeft, ['день', 'дня', 'дней'])}`, color: expiringSoonColor(daysLeft) }
			: status === 'expired' && daysLeft !== null
				? { text: `${-daysLeft} ${pluralize(-daysLeft, ['день', 'дня', 'дней'])} назад`, color: '#dc2626' }
				: null
	const subtitle = [license.categoryName, license.version, license.edition, license.externalId, license.siteName]
		.filter(Boolean)
		.join(' · ')
	const holdersLine =
		license.holders.length > 0
			? license.holders
					.slice(0, 2)
					.map(h => (h.kind === 'device' ? h.label : shortenPersonName(h.label)))
					.join(', ') + (license.holders.length > 2 ? ` +${license.holders.length - 2}` : '')
			: ''

	return (
		<Box
			onClick={() => onOpen(license.id)}
			sx={{
				bgcolor: expired ? '#ef44440a' : '#fff',
				border: '1px solid #e5e7eb',
				borderRadius: 2.5,
				p: 1.5,
				cursor: 'pointer',
				overflow: 'hidden',
				transition: 'box-shadow 0.2s ease, border-color 0.2s ease',
				'&:hover': { boxShadow: '0 2px 8px rgba(0,0,0,0.06)', borderColor: '#d1d5db' },
			}}
		>
			<Stack direction='row' spacing={1} sx={{ alignItems: 'flex-start', minWidth: 0 }}>
				<Box
					sx={{
						width: 36,
						height: 36,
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
								display: '-webkit-box',
								WebkitLineClamp: 2,
								WebkitBoxOrient: 'vertical',
								overflow: 'hidden',
								wordBreak: 'break-word',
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

					{license.expiresAt && (
						<Box sx={{ display: 'flex', alignItems: 'center', gap: 0.5, mt: 0.5, minWidth: 0 }}>
							<CalendarDaysIcon sx={{ fontSize: 12, color: '#9ca3af', flexShrink: 0 }} />
							<Typography
								sx={{ fontSize: '0.75rem', color: '#6b7280', fontVariantNumeric: 'tabular-nums', whiteSpace: 'nowrap' }}
							>
								{getShortDate(license.expiresAt)}
							</Typography>
							{expirySubline && (
								<Typography
									component='span'
									sx={{
										fontSize: '0.75rem',
										fontWeight: 600,
										color: expirySubline.color,
										fontVariantNumeric: 'tabular-nums',
										whiteSpace: 'nowrap',
									}}
								>
									· {expirySubline.text}
								</Typography>
							)}
						</Box>
					)}

					{holdersLine && (
						<Box sx={{ display: 'flex', alignItems: 'center', gap: 0.5, mt: 0.5, minWidth: 0 }}>
							<UsersIcon sx={{ fontSize: 12, color: '#9ca3af', flexShrink: 0 }} />
							<Typography
								sx={{ fontSize: '0.75rem', color: '#6b7280', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}
								title={license.holders.map(h => h.label).join(', ')}
							>
								{holdersLine}
							</Typography>
						</Box>
					)}

					<Stack direction='row' spacing={0.75} useFlexGap sx={{ alignItems: 'center', flexWrap: 'wrap', mt: 0.75 }}>
						<LicenseStatusBadge license={license} />
						<SeatsChip license={license} />
						{license.siteName && (
							<Box
								component='span'
								sx={{
									display: 'inline-flex',
									alignItems: 'center',
									px: 1,
									py: 0.25,
									borderRadius: '999px',
									fontSize: '0.7rem',
									fontWeight: 500,
									bgcolor: '#eff6ff',
									color: '#2563eb',
									maxWidth: '100%',
									overflow: 'hidden',
									textOverflow: 'ellipsis',
									whiteSpace: 'nowrap',
								}}
							>
								{license.siteName}
							</Box>
						)}
					</Stack>
				</Box>
			</Stack>
		</Box>
	)
}
