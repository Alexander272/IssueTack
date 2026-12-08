import { alpha, useTheme } from '@mui/material'
import { useDrawingArea, useXScale } from '@mui/x-charts/hooks'

import type { OffDay } from './utils'

export function OffDayBands({ days }: { days: OffDay[] }) {
	const { left: areaLeft, top, width: areaWidth, height } = useDrawingArea()
	const xScale = useXScale() as unknown as {
		(v: string): number | undefined
		bandwidth?: () => number
		step?: () => number
	}
	const theme = useTheme()
	if (days.length === 0) return null

	const bandwidth = typeof xScale.bandwidth === 'function' ? xScale.bandwidth() : 0
	const step = typeof xScale.step === 'function' ? xScale.step() : bandwidth
	const areaRight = areaLeft + areaWidth

	return (
		<g pointerEvents='none'>
			{days.map(day => {
				const x = xScale(day.key)
				if (x == null) return null
				// band: x — начало полосы; point: x — центр точки (bandwidth=0).
				const rawLeft = x - (step - bandwidth) / 2
				const rawRight = rawLeft + Math.max(0, step)
				const left = Math.max(areaLeft, rawLeft)
				const right = Math.min(areaRight, rawRight)
				if (right <= left) return null
				return (
					<rect
						key={day.key}
						x={left}
						y={top}
						width={right - left}
						height={height}
						fill={
							day.kind === 'holiday'
								? alpha(theme.palette.warning.main, 0.14)
								: alpha(theme.palette.text.primary, 0.07)
						}
					/>
				)
			})}
		</g>
	)
}
