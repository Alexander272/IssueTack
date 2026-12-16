import { type FC, useRef } from 'react'
import { Box, Button, Stack, Tooltip, Typography } from '@mui/material'
import { PackageCheckIcon, UsersIcon } from 'lucide-mui'

import { useFitCount } from '@/hooks/useFitCount'
import { measureTextWidth } from '@/utils/textMeasure'
import { shortenPersonName } from '../utils/holderName'

import type { ILicense, ILicenseAssignment } from '../types/license'
import { licenseHolderLabel } from '../utils/licenseStatus'
import { LICENSE_ACCENT, plusCountChipSx as chipSx, sectionLabelSx, softButtonSx } from './detailConsts'
import { DetailCard } from './DetailCard'
import { SeatsProgress } from './LicenseStatusBadge'

type Props = {
	license: ILicense
	assignments: ILicenseAssignment[]
	canWrite: boolean
	onAssign: () => void
	// Клик по строке держателей открывает вкладку со списком выдач (там полный
	// список: здесь в одну строку влезают не все фамилии).
	onOpenAssignments?: () => void
}

// Короткая подпись держателя для строки «Обзора»: человеку — «Фамилия И.О.»
// (читаемо и помещается заметно больше полных ФИО), устройству — его имя.
// Сокращение — только для настоящих ФИО из букв: свободные имена вида
// «SmarTest2 (ХП)» или «Kosolapov-yv (ноут Lenovo)» не ФИО, «инициалы» из
// скобок там выглядят как «SmarTest2 (.» — их показываем как есть.
const shortHolderLabel = (a: ILicenseAssignment): string => {
	const full = licenseHolderLabel(a)
	if (!a.holderUserId && !a.holderName) return full
	return shortenPersonName(full)
}

const holderLabelSx = { fontSize: 14, fontWeight: 600, color: '#0f172a', whiteSpace: 'nowrap', flexShrink: 0 } as const

// Блок про держателей — зеркало HolderCard оборудования: плитка 40px, подпись
// секции, строка фамилий с инициалами (сколько влезло, остальные «+N»),
// полная шкала мест с подписью и справа кнопка «Выдать». Сами выдачи со
// списком и возвратами — на соседней вкладке, куда ведёт клик по строке.
export const LicenseHoldersCard: FC<Props> = ({ license, assignments, canWrite, onAssign, onOpenAssignments }) => {
	const openHolders = assignments.filter(a => !a.returnedAt)
	const hasHolders = openHolders.length > 0
	const freeSeats = license.totalSeats > 0 ? Math.max(0, license.totalSeats - license.usedSeats) : null

	// Подпись без дубля шкалы мест: «выдач: N» остаётся только у безлимитных
	// (там шкалы нет), при лимите занятость показывает шкала с подписью.
	const subline = [license.siteName || null, license.totalSeats <= 0 ? `выдач: ${license.usedSeats}` : null]
		.filter(Boolean)
		.join(' · ')

	const holdersFullLabel = openHolders
		.map(a => `${licenseHolderLabel(a)}${a.seats > 1 ? ` (${a.seats} мест)` : ''}`)
		.join(', ')

	// Одна строка — одна выдача: склеенные свободные имена из старых импортов
	// («Кононец В.А. Маркова М.Д. Бабин АВ.») на «Обзоре» не разрезаем —
	// разбиение таких ячеек живёт в импортере, новые файлы режутся там.
	const displayHolders = openHolders.map(a => ({ key: a.id, label: shortHolderLabel(a) }))

	// Сколько фамилий влезает в строку — общий хук замера (canvas + ResizeObserver);
	// тексты с запятыми — как отрисованы, резерв под чип «+N» — его фактическая ширина.
	const rowRef = useRef<HTMLDivElement>(null)
	const holderLabels = displayHolders.map((d, i) => d.label + (i < displayHolders.length - 1 ? ',' : ''))
	// minVisible не форсим: если первая фамилия с чипом не влезает, остаётся
	// только чип «+N» (полный список — в тултипе строки).
	const visibleHoldersCount = useFitCount(rowRef, holderLabels, {
		font: el => `600 14px ${getComputedStyle(el).fontFamily}`,
		gap: 6,
		inset: 8,
		reserveForHidden: n => measureTextWidth(`+${n}`, '600 12px Roboto, Helvetica, Arial, sans-serif') + 30,
	})

	return (
		<DetailCard>
			<Box
				sx={{
					display: 'flex',
					alignItems: 'center',
					justifyContent: 'space-between',
					gap: 2,
					flexWrap: { xs: 'wrap', sm: 'nowrap' },
				}}
			>
				<Box
					onClick={onOpenAssignments}
					sx={{
						display: 'flex',
						alignItems: 'center',
						gap: 1.75,
						minWidth: 0,
						// flexGrow обязателен: иначе блок сжимается по видимому
						// содержимому, и замер строки держателей меряет собственную
						// ширину вместо доступной (схлопывалось до одной фамилии).
						flexGrow: 1,
						flexBasis: { xs: '100%', sm: 'auto' },
						cursor: onOpenAssignments ? 'pointer' : 'default',
						// Hover-подсветка кликабельной строки: паддинги компенсированы
						// отрицательными отступами, чтобы содержимое не сдвигалось.
						...(onOpenAssignments && {
							px: 1,
							mx: -1,
							py: 0.5,
							my: -0.5,
							borderRadius: '10px',
							'&:hover': { bgcolor: '#f8fafc' },
						}),
					}}
				>
					<Box
						sx={{
							width: 40,
							height: 40,
							borderRadius: '12px',
							flexShrink: 0,
							display: 'flex',
							alignItems: 'center',
							justifyContent: 'center',
							...(hasHolders
								? { bgcolor: `${LICENSE_ACCENT}1a`, color: LICENSE_ACCENT }
								: { bgcolor: '#f1f5f9', color: '#64748b' }),
						}}
					>
						<UsersIcon sx={{ fontSize: 20 }} />
					</Box>
					<Box sx={{ minWidth: 0, flexGrow: 1 }}>
						<Typography sx={sectionLabelSx}>{hasHolders ? 'Пользуются' : 'Свободна'}</Typography>
						{hasHolders ? (
							<Box sx={{ minWidth: 0, mt: 0.25 }}>
								<Tooltip title={holdersFullLabel} placement='top'>
									<Box
										ref={rowRef}
										sx={{
											display: 'flex',
											alignItems: 'center',
											gap: 0.75,
											overflow: 'hidden',
											whiteSpace: 'nowrap',
											minWidth: 0,
										}}
									>
										{visibleHoldersCount === 0 ? (
											// Первая фамилия длиннее строки: показываем её обрезанной,
											// а не голый «+N» (полный список — в тултипе).
											<>
												<Typography
													sx={{ ...holderLabelSx, flexShrink: 1, flexGrow: 1, minWidth: 0, overflow: 'hidden', textOverflow: 'ellipsis' }}
												>
													{displayHolders[0]?.label}
												</Typography>
												{displayHolders.length > 1 && (
													<Box component='span' sx={chipSx}>
														+{displayHolders.length - 1}
													</Box>
												)}
											</>
										) : (
											<>
												{displayHolders.slice(0, visibleHoldersCount).map((d, i) => (
													<Typography key={d.key} sx={holderLabelSx}>
														{d.label}
														{i < displayHolders.length - 1 ? ',' : ''}
													</Typography>
												))}
												{visibleHoldersCount < displayHolders.length && (
													<Box component='span' sx={chipSx}>
														+{displayHolders.length - visibleHoldersCount}
													</Box>
												)}
											</>
										)}
									</Box>
								</Tooltip>
							</Box>
						) : (
							<Typography sx={{ fontSize: 14, fontWeight: 600, color: '#0f172a' }}>
								Никто не пользуется
							</Typography>
						)}
						<Typography sx={{ fontSize: 12, color: '#64748b' }} noWrap title={subline || undefined}>
							{subline}
						</Typography>
					</Box>
				</Box>

				<Stack
					direction='row'
					spacing={1}
					sx={{
						alignItems: 'center',
						flexShrink: 0,
						ml: 'auto',
						flexWrap: 'wrap',
						width: { xs: '100%', sm: 'auto' },
					}}
				>
					{freeSeats === 0 && (
						<Box
							component='span'
							sx={{
								display: 'inline-flex',
								alignItems: 'center',
								gap: 0.75,
								px: 1.25,
								py: 0.5,
								borderRadius: '8px',
								fontSize: 12,
								fontWeight: 500,
								whiteSpace: 'nowrap',
								border: '1px solid #fde68a',
								bgcolor: '#fef3c7',
								color: '#b45309',
							}}
						>
							<Box
								component='span'
								sx={{ width: 6, height: 6, borderRadius: '50%', bgcolor: '#d97706' }}
							/>
							Мест нет
						</Box>
					)}
					{/* При нуле мест кнопка скрыта: это уже показывает бейдж «Мест нет»
					    выше и шкала мест с подписью ниже. */}
					{canWrite && freeSeats !== 0 && (
						<Button
							size='small'
							startIcon={<PackageCheckIcon sx={{ fontSize: 14 }} />}
							sx={{ ...softButtonSx, flexGrow: { xs: 1, sm: 0 } }}
							onClick={onAssign}
						>
							Выдать
						</Button>
					)}
				</Stack>
			</Box>

			{/* Одна полная шкала с подписью «used/total». */}
			{license.totalSeats > 0 && (
				<Box sx={{ mt: 2 }}>
					<SeatsProgress license={license} />
				</Box>
			)}
		</DetailCard>
	)
}
