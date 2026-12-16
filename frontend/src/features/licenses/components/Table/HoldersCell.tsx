import { useRef, type FC } from 'react'
import { Box, Tooltip, Typography } from '@mui/material'

import { useFitCount } from '@/hooks/useFitCount'
import { measureTextWidth } from '@/utils/textMeasure'
import type { ILicenseHolderRef } from '../../types/license'
import { shortenPersonName } from '../../utils/holderName'
import { plusCountChipSx } from '../detailConsts'

// Подпись для строки реестра: людям — «Фамилия И.О.», устройствам — имя как есть.
const displayLabel = (h: ILicenseHolderRef) => (h.kind === 'device' ? h.label : shortenPersonName(h.label))

type Props = {
	holders: ILicenseHolderRef[]
	// Клик по ячейке (как по шевронной колонке в заявках) разворачивает строку.
	onToggle?: () => void
}

// Ячейка «Держатели» реестра лицензий: сколько фамилий влезает в ширину
// колонки замером (общий useFitCount), остальные «+N»; наведение показывает
// полный список тултипом. Раскрытие строки (шеврон) рисует LicenseRow отдельной
// строкой-подложкой, как описание в заявках.
export const HoldersCell: FC<Props> = ({ holders, onToggle }) => {
	const rowRef = useRef<HTMLDivElement>(null)
	const labels = holders.map(h => displayLabel(h))
	const labelsWithCommas = labels.map((label, i) => label + (i < labels.length - 1 ? ',' : ''))
	// minVisible не форсим: если первая фамилия целиком не влезает, ниже
	// показываем её обрезанной с эллипсисом + чип остальных (полный список —
	// в тултипе и раскрытии строки), а не голый «+N».
	const visibleCount = useFitCount(rowRef, labelsWithCommas, {
		font: el => `500 14px ${getComputedStyle(el).fontFamily}`,
		gap: 6,
		inset: 8,
		reserveForHidden: n => measureTextWidth(`+${n}`, '600 12px Roboto, Helvetica, Arial, sans-serif') + 20,
	})

	if (holders.length === 0) {
		return <Typography sx={{ fontSize: '0.875rem', color: '#9ca3af' }}>—</Typography>
	}

	return (
		<Tooltip title={labels.join(', ')} placement='top'>
			<Box
				ref={rowRef}
				onClick={
					onToggle
						? e => {
								// Клик по ячейке не должен открывать карточку (строка кликабельна).
								e.stopPropagation()
								onToggle()
							}
						: undefined
				}
				sx={{
					display: 'flex',
					alignItems: 'center',
					gap: 0.75,
					overflow: 'hidden',
					whiteSpace: 'nowrap',
					minWidth: 0,
					cursor: onToggle ? 'pointer' : 'default',
				}}
			>
				{visibleCount === 0 ? (
					<>
						<Typography
							sx={{
								fontSize: '0.875rem',
								fontWeight: 500,
								color: '#374151',
								whiteSpace: 'nowrap',
								overflow: 'hidden',
								textOverflow: 'ellipsis',
								flexGrow: 1,
								minWidth: 0,
							}}
						>
							{labels[0]}
						</Typography>
						{labels.length > 1 && (
							<Box component='span' sx={plusCountChipSx}>
								+{labels.length - 1}
							</Box>
						)}
					</>
				) : (
					<>
						{labels.slice(0, visibleCount).map((label, i) => (
							<Typography
								key={i}
								sx={{ fontSize: '0.875rem', fontWeight: 500, color: '#374151', whiteSpace: 'nowrap', flexShrink: 0 }}
							>
								{label}
								{i < visibleCount - 1 ? ',' : ''}
							</Typography>
						))}
						{visibleCount < labels.length && (
							<Box component='span' sx={plusCountChipSx}>
								+{labels.length - visibleCount}
							</Box>
						)}
					</>
				)}
			</Box>
		</Tooltip>
	)
}
