import { useState, type FC } from 'react'
import { Box, IconButton, TableCell, TableRow, Tooltip, Typography } from '@mui/material'
import { ChevronDownIcon, ChevronRightIcon, FileKeyIcon } from 'lucide-mui'

import { getDate } from '@/utils/date'
import type { ILicense } from '../../types/license'
import { licenseStatusOf } from '../../utils/licenseStatus'
import { LICENSE_ACCENT } from '../detailConsts'
import { LicenseStatusBadge, SeatsProgress } from '../LicenseStatusBadge'
import { HOLDER_KIND_META } from '../detailConsts'
import { HoldersCell } from './HoldersCell'
import { LICENSES_TABLE_COLUMNS } from './LicensesTable'

type Props = {
	license: ILicense
	onOpen: (id: string) => void
}

// Строка таблицы лицензий (десктоп): иконная плитка, название с подписью и
// колонки мест/даты/площадки/статуса. Истёкшие подсвечены красным фоном.
export const LicenseRow: FC<Props> = ({ license, onOpen }) => {
	// Раскрытие строки, как описание в заявках: полный список держателей
	// вместо обрезанного в ячейке «Держатели».
	const [expanded, setExpanded] = useState(false)
	const expired = licenseStatusOf(license) === 'expired'
	// Подпись различает одноимённые лицензии: вендор/версия/редакция/идентификатор.
	const subtitle = [license.vendor, license.version, license.edition, license.externalId, license.shop]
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
			{/* Шеврон раскрытия — первым столбцом, как в таблице заявок. */}
			<TableCell sx={{ width: 44, px: 0.5 }}>
				{license.holders.length > 0 ? (
					<Tooltip title={expanded ? 'Скрыть держателей' : 'Показать всех держателей'} placement='top'>
						<IconButton
							size='small'
							aria-label={expanded ? 'Скрыть держателей' : 'Показать всех держателей'}
							onClick={e => {
								e.stopPropagation()
								setExpanded(v => !v)
							}}
							sx={{ color: '#9ca3af' }}
						>
							{expanded ? <ChevronDownIcon sx={{ fontSize: 18 }} /> : <ChevronRightIcon sx={{ fontSize: 18 }} />}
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
			<TableCell>
				<HoldersCell holders={license.holders ?? []} />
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
							{/* Все держатели одной переносимой строкой, как текст описания в заявках. */}
							<Box sx={{ display: 'flex', flexWrap: 'wrap', columnGap: 1.5, rowGap: 0.5 }}>
								{license.holders.map((h, i) => {
									const Icon = HOLDER_KIND_META[h.kind].Icon
									return (
										<Box key={i} sx={{ display: 'inline-flex', alignItems: 'center', gap: 0.75 }}>
											<Icon sx={{ fontSize: 16, color: HOLDER_KIND_META[h.kind].color, flexShrink: 0 }} />
											<Typography sx={{ fontSize: '0.825rem', whiteSpace: 'pre-wrap' }}>{h.label}</Typography>
										</Box>
									)
								})}
							</Box>
						</Box>
					</TableCell>
				</TableRow>
			)}
		</>
	)
}
