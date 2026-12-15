import type { FC } from 'react'
import { Box, TableCell, TableRow, Tooltip, Typography } from '@mui/material'
import { ChevronRightIcon, FileKeyIcon } from 'lucide-mui'

import { getDate } from '@/utils/date'
import type { ILicense } from '../../types/license'
import { licenseStatusOf } from '../../utils/licenseStatus'
import { LICENSE_ACCENT } from '../detailConsts'
import { LicenseStatusBadge, SeatsProgress } from '../LicenseStatusBadge'

type Props = {
	license: ILicense
	onOpen: (id: string) => void
}

// Строка таблицы лицензий (десктоп): иконная плитка, название с подписью и
// колонки мест/даты/площадки/статуса. Истёкшие подсвечены красным фоном.
export const LicenseRow: FC<Props> = ({ license, onOpen }) => {
	const expired = licenseStatusOf(license) === 'expired'
	// Подпись различает одноимённые лицензии: вендор/версия/редакция/идентификатор.
	const subtitle = [license.vendor, license.version, license.edition, license.externalId, license.shop]
		.filter(Boolean)
		.join(' · ')

	return (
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
			<TableCell>
				<SeatsProgress license={license} />
			</TableCell>
			<TableCell>
				<Typography
					sx={{
						fontSize: '0.875rem',
						color: expired ? '#b91c1c' : '#374151',
						fontWeight: expired ? 600 : 400,
					}}
					noWrap
				>
					{/* Неактивированная со сроком — прочерк, а не «бессрочная»: даты ещё нет. */}
					{license.expiresAt ? getDate(license.expiresAt) : license.termMonths ? '—' : 'бессрочная'}
				</Typography>
			</TableCell>
			<TableCell>
				<Typography sx={{ fontSize: '0.875rem', color: '#6b7280' }} noWrap>
					{license.siteName || '—'}
				</Typography>
			</TableCell>
			<TableCell>
				<LicenseStatusBadge license={license} />
			</TableCell>
			<TableCell align='right'>
				<ChevronRightIcon sx={{ fontSize: 18, color: '#cbd5e1' }} />
			</TableCell>
		</TableRow>
	)
}
