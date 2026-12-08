import { BarLabel, type BarLabelProps } from '@mui/x-charts/BarChart'

// Подпись внутри столбца (дефолтный barLabelPlacement).
export function CustomBarLabel(props: BarLabelProps) {
	const { seriesId, width, ...other } = props

	// Не рисуем цифру, если ширина полосы меньше 8px (чтобы не налезала на края)
	if (typeof width === 'number' && width < 8) {
		return null
	}

	// Для светлых серий (закрытые задачи) делаем темный текст, для ярких — белый
	const isLightSeries = String(seriesId).startsWith('closed')

	return (
		<BarLabel
			{...other}
			seriesId={seriesId}
			width={width}
			style={{
				...props.style,
				fontSize: 12,
				fontWeight: 600,
				fill: isLightSeries ? '#2b3c57' : '#ffffff',
			}}
		/>
	)
}

// Подпись снаружи столбца (barLabelPlacement='outside'): текст должен читаться на белом фоне карточки.
export function OutsideBarLabel(props: BarLabelProps) {
	const { seriesId, width, children, ...other } = props

	// Нули/пустые значения не подписываем — на дневном графике это шум.
	const text = typeof children === 'string' || typeof children === 'number' ? String(children) : ''
	if (!text || text === '0') return null

	const isLightSeries = String(seriesId).startsWith('closed')

	return (
		<BarLabel
			{...other}
			seriesId={seriesId}
			width={width}
			style={{
				...props.style,
				fontSize: 12,
				fontWeight: 600,
				fill: isLightSeries ? '#2b3c57' : '#374151',
			}}
		>
			{children}
		</BarLabel>
	)
}
