import { useEffect, useLayoutEffect, useRef, useState, type RefObject } from 'react'

import { measureTextWidth } from '@/utils/textMeasure'

type UseFitCountOptions = {
	/** Шрифт замера: строка или функция от элемента контейнера.
	 *  По умолчанию — вычисленный стиль контейнера (вес/размер/семейство). */
	font?: string | ((el: HTMLElement) => string)
	/** px между элементами (flex-gap) — альтернатива separator. */
	gap?: number
	/** Строка-разделитель между элементами; её ширина меряется и прибавляется. */
	separator?: string
	/** Сколько px зарезервировать под бейдж «+N», когда что-то скрыто. */
	reserveForHidden?: (hidden: number, font: string) => number
	/** Сколько px вычесть из доступной ширины (паддинги инпута, запас округления). */
	inset?: number | ((el: HTMLElement) => number)
	/** Минимум видимых, даже если первый не влезает (дальше режет CSS). */
	minVisible?: number
}

/**
 * Сколько элементов из списка влезает в ширину контейнера (остальные — в «+N»).
 * Ширины меряются canvas-ом по шрифту контейнера, пересчёт — по
 * ResizeObserver, при смене элементов и после загрузки веб-шрифта.
 * Раньше эта логика жила инлайном в SelectWithFilter и в карточке держателей
 * лицензий (включая баг со скрытым дубликатом строки в DOM — здесь его нет).
 */
export const useFitCount = (
	containerRef: RefObject<HTMLElement | null>,
	items: string[],
	options: UseFitCountOptions = {},
): number => {
	const { font, gap = 0, separator, inset = 0, minVisible = 0 } = options
	const [visible, setVisible] = useState(items.length)

	// reserveForHidden приходит инлайн-лямбдой и меняется на каждом рендере —
	// держим самую свежую в ref, чтобы не перезапускать эффект от её идентичности.
	const reserveRef = useRef(options.reserveForHidden)
	useEffect(() => {
		reserveRef.current = options.reserveForHidden
	})

	const itemsKey = items.join('\u0001')

	useLayoutEffect(() => {
		const compute = () => {
			const el = containerRef.current
			if (!el || items.length === 0) {
				setVisible(items.length)
				return
			}
			const style = window.getComputedStyle(el)
			const resolvedFont =
				typeof font === 'function' ? font(el) : (font ?? `${style.fontWeight} ${style.fontSize} ${style.fontFamily}`)
			const sepWidth = separator ? measureTextWidth(separator, resolvedFont) : gap
			const insetPx = typeof inset === 'function' ? inset(el) : inset
			const available = el.clientWidth - insetPx

			let used = 0
			let count = 0
			for (let i = 0; i < items.length; i++) {
				const w = measureTextWidth(items[i] ?? '', resolvedFont) + (i > 0 ? sepWidth : 0)
				const remaining = items.length - i - 1
				const reserve = remaining > 0 ? (reserveRef.current?.(remaining, resolvedFont) ?? 0) : 0
				if (used + w + reserve <= available) {
					used += w
					count = i + 1
				} else {
					break
				}
			}
			const next = Math.max(count, Math.min(minVisible, items.length))
			setVisible(prev => (prev === next ? prev : next))
		}

		compute()
		// Веб-шрифт мог догрузиться после первого замера и расширить текст.
		let cancelled = false
		document.fonts?.ready
			.then(() => {
				if (!cancelled) compute()
			})
			.catch(() => {})
		const el = containerRef.current
		if (!el)
			return () => {
				cancelled = true
			}
		const ro = new ResizeObserver(compute)
		ro.observe(el)
		return () => {
			cancelled = true
			ro.disconnect()
		}
		// itemsKey представляет items; reserveForHidden — через ref выше.
		// eslint-disable-next-line react-hooks/exhaustive-deps
	}, [itemsKey, containerRef, font, gap, separator, inset, minVisible])

	return visible
}
