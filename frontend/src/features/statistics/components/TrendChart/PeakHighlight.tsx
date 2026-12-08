import { alpha } from '@mui/material'
import { useDrawingArea, useXScale } from '@mui/x-charts/hooks'

export function PeakHighlight({ keys, values, color }: { keys: string[]; values: number[]; color: string }) {
	const { top, height } = useDrawingArea()
	const xScale = useXScale() as unknown as {
		(v: string): number | undefined
		bandwidth?: () => number
		step?: () => number
	}

	let peakIdx = -1
	let peak = 0
	values.forEach((v, i) => {
		if (v > peak) {
			peak = v
			peakIdx = i
		}
	})
	if (peakIdx < 0 || peak <= 0) return null

	const key = keys[peakIdx]
	const x = xScale(key)
	if (x == null) return null
	const bandwidth = typeof xScale.bandwidth === 'function' ? xScale.bandwidth() : 0
	const step = typeof xScale.step === 'function' ? xScale.step() : bandwidth
	const left = x - (step - bandwidth) / 2

	return (
		<g pointerEvents='none'>
			<rect
				x={left}
				y={top}
				width={Math.max(0, step)}
				height={height}
				fill='none'
				stroke={alpha(color, 0.35)}
				strokeWidth={1}
				rx={2}
			/>
		</g>
	)
}
