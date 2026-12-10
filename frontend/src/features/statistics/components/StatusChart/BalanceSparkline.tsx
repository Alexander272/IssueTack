import type { FC } from 'react'
import { Box, Tooltip, Typography } from '@mui/material'
import { alpha, useTheme } from '@mui/material/styles'
import dayjs from 'dayjs'

import type { BalancePoint } from './model'
import { formatShort, parseDate } from './utils'

type Props = {
	points: BalancePoint[]
	toneColor?: string
}

export const BalanceSparkline: FC<Props> = ({ points, toneColor: toneColorProp }) => {
	const theme = useTheme()
	if (points.length < 2) {
		return (
			<Typography sx={{ fontSize: '0.75rem', color: 'text.secondary', py: 2, textAlign: 'center' }}>
				Нет данных за период
			</Typography>
		)
	}

	const w = 560
	const h = 120
	const padX = 16
	const padTop = 12
	const padBottom = 2
	const values = points.map(p => p.value)
	const minV = Math.min(0, ...values)
	const maxV = Math.max(0, ...values)
	const range = Math.max(1, maxV - minV)
	const yPad = Math.max(1, Math.ceil(range * 0.12))
	const yMin = minV < 0 ? minV - yPad : 0
	const yMax = maxV + yPad
	const yRange = Math.max(1, yMax - yMin)

	const xFor = (date: string) => {
		const start = parseDate(points[0].date).getTime()
		const end = parseDate(points[points.length - 1].date).getTime()
		const t = parseDate(date).getTime()
		const span = end - start || 1
		return padX + ((t - start) / span) * (w - padX * 2)
	}
	const y = (v: number) => padTop + (h - padTop - padBottom) * (1 - (v - yMin) / yRange)
	const zeroY = y(0)
	const coords = points.map(p => ({ x: xFor(p.date), y: y(p.value), ...p }))

	// Ступенчатая линия (step-after): значение держится до следующей точки, затем скачок.
	const line = coords
		.map((p, i) => {
			if (i === 0) return `M ${p.x.toFixed(1)} ${p.y.toFixed(1)}`
			return `H ${p.x.toFixed(1)} V ${p.y.toFixed(1)}`
		})
		.join(' ')
	const area = `${line} L ${coords[coords.length - 1].x.toFixed(1)} ${zeroY.toFixed(1)} L ${coords[0].x.toFixed(1)} ${zeroY.toFixed(1)} Z`
	const last = coords[coords.length - 1]

	const toneColor =
		toneColorProp ??
		(last.value > 0
			? theme.palette.error.main
			: last.value < 0
				? theme.palette.success.main
				: theme.palette.text.secondary)

	// День с самым большим приростом (дельта created-resolved за день).
	let spikeIdx = -1
	let spikeDelta = 0
	points.forEach((p, i) => {
		if (p.delta > spikeDelta) {
			spikeDelta = p.delta
			spikeIdx = i
		}
	})
	const spike = spikeIdx >= 0 && spikeDelta > 0 ? coords[spikeIdx] : null
	const spikeColor = theme.palette.warning.main
	const labelStroke = theme.palette.background.paper

	const startLabel = '0'
	const endLabel = `${last.value > 0 ? '+' : ''}${last.value}`
	const spikeLabel = `+${spikeDelta}`
	const gap = 10

	return (
		<Box>
			<svg
				viewBox={`0 0 ${w} ${h}`}
				width='100%'
				height={h}
				role='img'
				aria-label='Изменение с начала периода: накопленная разница создано минус решено и отменено'
			>
				<line
					x1={padX}
					y1={zeroY}
					x2={w - padX}
					y2={zeroY}
					stroke={theme.palette.text.disabled}
					strokeDasharray='4 4'
				/>
				<path d={area} fill={alpha(toneColor, 0.12)} />
				<path d={line} fill='none' stroke={toneColor} strokeWidth='2.2' strokeLinejoin='round' />

				{/* начало */}
				<Tooltip
					title={`${dayjs(points[0].date).format('DD.MM.YYYY')}: 0 (точка отсчёта, начало периода)`}
					enterDelay={100}
					enterNextDelay={0}
				>
					<g>
						<circle cx={coords[0].x} cy={coords[0].y} r='3.5' fill={theme.palette.text.secondary} />
						<text
							x={coords[0].x - 4}
							y={coords[0].y - gap}
							fontSize='13'
							fill={theme.palette.text.primary}
							fontWeight='700'
							textAnchor='start'
							dominantBaseline='auto'
							paintOrder='stroke'
							stroke={labelStroke}
							strokeWidth='4'
							strokeLinejoin='round'
						>
							{startLabel}
						</text>
					</g>
				</Tooltip>

				{/* макс. прирост */}
				{spike && (
					<Tooltip
						title={`Макс. прирост: +${spikeDelta} (${dayjs(spike.date).format('DD.MM.YYYY')})`}
						enterDelay={100}
						enterNextDelay={0}
					>
						<g>
							<circle cx={spike.x} cy={spike.y} r='4' fill={spikeColor} />
							<text
								x={spike.x - 2}
								y={spike.y - gap}
								fontSize='13'
								fill={spikeColor}
								fontWeight='700'
								textAnchor='middle'
								dominantBaseline='auto'
								paintOrder='stroke'
								stroke={labelStroke}
								strokeWidth='4'
								strokeLinejoin='round'
							>
								{spikeLabel}
							</text>
						</g>
					</Tooltip>
				)}

				{/* конец */}
				<Tooltip
					title={`${dayjs(points[points.length - 1].date).format('DD.MM.YYYY')}: изменение с начала периода ${endLabel}`}
					enterDelay={100}
					enterNextDelay={0}
				>
					<g>
						<circle cx={last.x} cy={last.y} r='3.5' fill={toneColor} />
						<text
							x={last.x + 8}
							y={last.y + gap}
							fontSize='13'
							fill={theme.palette.text.primary}
							fontWeight='700'
							textAnchor='end'
							dominantBaseline='hanging'
							paintOrder='stroke'
							stroke={labelStroke}
							strokeWidth='4'
							strokeLinejoin='round'
						>
							{endLabel}
						</text>
					</g>
				</Tooltip>
			</svg>

			<Box sx={{ display: 'flex', justifyContent: 'space-between' }}>
				<Typography sx={{ fontSize: '0.75rem', color: 'text.secondary' }}>
					{formatShort(points[0].date)}
				</Typography>
				<Typography sx={{ fontSize: '0.75rem', color: 'text.secondary' }}>
					изменение с начала периода
				</Typography>
				<Typography sx={{ fontSize: '0.75rem', color: 'text.secondary' }}>
					{formatShort(points[points.length - 1].date)}
				</Typography>
			</Box>
		</Box>
	)
}
