// Замер ширины текста canvas-ом по заданному шрифту — общий примитив для
// фит-логики «сколько влезет, остальное в +N» (SelectWithFilter, карточки
// с обрезанными списками, FilterChip): раньше каждый потребитель держал
// свой canvas и свою копию замера.
let context: CanvasRenderingContext2D | null = null

const getContext = (): CanvasRenderingContext2D | null => {
	if (typeof document === 'undefined') return null
	if (!context) {
		context = document.createElement('canvas').getContext('2d')
	}
	return context
}

export const measureTextWidth = (text: string, font: string): number => {
	const ctx = getContext()
	// Грубая оценка, если canvas недоступен (SSR/тесты).
	if (!ctx) return text.length * 7.2
	ctx.font = font
	return ctx.measureText(text).width
}
