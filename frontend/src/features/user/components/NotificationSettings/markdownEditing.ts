// Операции форматирования композера рассылки. Каждая функция получает текущий
// текст и выделение (start/end) и возвращает новое значение вместе с позицией
// курсора/выделения, которую нужно восстановить после обновления состояния.
// Mattermost понимает CommonMark/GFM: **жирный**, *курсив*, ~~зачёркнутый~~,
// `код`, ```блок кода```, > цитата, - список, [ссылка](url).

export interface MarkdownEdit {
	value: string
	start: number
	end: number
}

// wrapSelection оборачивает выделение маркерами. При пустом выделении вставляет
// пару маркеров и ставит курсор между ними — можно сразу печатать.
export const wrapSelection = (state: MarkdownEdit, before: string, after = before): MarkdownEdit => {
	const { value, start, end } = state
	const selected = value.slice(start, end)
	return {
		value: value.slice(0, start) + before + selected + after + value.slice(end),
		start: start + before.length,
		end: end + before.length,
	}
}

// wrapCodeBlock — блок кода: ограждения ``` на отдельных строках.
export const wrapCodeBlock = (state: MarkdownEdit): MarkdownEdit => {
	if (state.start === state.end) {
		const insert = '```\n\n```'
		const cursor = state.start + '```\n'.length
		return {
			value: state.value.slice(0, state.start) + insert + state.value.slice(state.end),
			start: cursor,
			end: cursor,
		}
	}
	return wrapSelection(state, '```\n', '\n```')
}

// insertLink вставляет [текст](url): при выделении текст берётся из него, иначе
// подставляется «текст». После вставки выделено то, что логично заменить —
// слово-заглушка или сам url.
export const insertLink = (state: MarkdownEdit): MarkdownEdit => {
	const { value, start, end } = state
	const selected = value.slice(start, end)
	const label = selected || 'текст'
	const insert = `[${label}](url)`
	const urlStart = start + label.length + 3 // '[' + label + ']('

	return {
		value: value.slice(0, start) + insert + value.slice(end),
		start: selected ? urlStart : start + 1,
		end: selected ? urlStart + 'url'.length : start + 1 + label.length,
	}
}

// toggleLinePrefix ставит префикс каждой непустой строке выделения (цитата,
// список) и снимает его, если он уже есть у всех строк: повторное нажатие
// кнопки возвращает текст к прежнему виду.
export const toggleLinePrefix = (state: MarkdownEdit, prefix: string): MarkdownEdit => {
	const { value, start, end } = state

	const lineStart = value.lastIndexOf('\n', start - 1) + 1
	// Выделение, кончающееся на переносе строки, не должно захватывать следующую
	// строку: иначе цитата/список «съедает» её без выделения.
	const selectedEnd = end > start && value[end - 1] === '\n' ? end - 1 : end
	const nextBreak = value.indexOf('\n', selectedEnd)
	const lineEnd = nextBreak === -1 ? value.length : nextBreak
	const block = value.slice(lineStart, lineEnd)
	const lines = block.split('\n')

	const filled = lines.filter(line => line.trim() !== '')
	const hasPrefix = filled.length > 0 && filled.every(line => line.startsWith(prefix))
	const changed = lines
		.map(line => {
			if (line.trim() === '') return line
			return hasPrefix ? line.slice(prefix.length) : prefix + line
		})
		.join('\n')

	const delta = changed.length - block.length
	let cursorStart = lineStart
	let cursorEnd = end + delta

	// Пустое выделение — это курсор внутри строки: он должен остаться на своём
	// месте относительно текста, сдвинувшись на длину добавленного/снятого префикса.
	if (start === end) {
		cursorStart = Math.max(lineStart, start + (hasPrefix ? -prefix.length : prefix.length))
		cursorEnd = cursorStart
	}

	return {
		value: value.slice(0, lineStart) + changed + value.slice(lineEnd),
		start: cursorStart,
		end: cursorEnd,
	}
}
