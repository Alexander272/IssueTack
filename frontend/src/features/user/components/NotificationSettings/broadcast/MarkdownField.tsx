import { useLayoutEffect, useRef, type FC, type KeyboardEvent } from 'react'
import { Box, Divider, IconButton, Stack, TextField, Tooltip, type SvgIconProps } from '@mui/material'
import type { ComponentType } from 'react'
import {
	BoldIcon,
	CodeIcon,
	ItalicIcon,
	LinkIcon,
	ListIcon,
	SquareCodeIcon,
	StrikethroughIcon,
	TextQuoteIcon,
} from 'lucide-mui'

import {
	insertLink,
	toggleLinePrefix,
	wrapCodeBlock,
	wrapSelection,
	type MarkdownEdit,
} from './markdownEditing'

interface MarkdownFieldProps {
	value: string
	onChange: (value: string) => void
	placeholder?: string
	minRows?: number
	maxRows?: number
	disabled?: boolean
}

interface ToolbarAction {
	label: string
	icon: ComponentType<SvgIconProps>
	run: (state: MarkdownEdit) => MarkdownEdit
}

// Панель повторяет набор, который Mattermost рисует над композером: выделение
// оборачивается маркерами, префиксы списка/цитаты переключаются повторным нажатием.
const ACTIONS: ToolbarAction[] = [
	{ label: 'Жирный (Ctrl+B)', icon: BoldIcon, run: state => wrapSelection(state, '**') },
	{ label: 'Курсив (Ctrl+I)', icon: ItalicIcon, run: state => wrapSelection(state, '*') },
	{ label: 'Зачёркнутый', icon: StrikethroughIcon, run: state => wrapSelection(state, '~~') },
	{ label: 'Код (Ctrl+E)', icon: CodeIcon, run: state => wrapSelection(state, '`') },
	{ label: 'Блок кода (Ctrl+Shift+C)', icon: SquareCodeIcon, run: wrapCodeBlock },
	{ label: 'Цитата', icon: TextQuoteIcon, run: state => toggleLinePrefix(state, '> ') },
	{ label: 'Список', icon: ListIcon, run: state => toggleLinePrefix(state, '- ') },
	{ label: 'Ссылка', icon: LinkIcon, run: insertLink },
]

const SHORTCUTS: Record<string, (state: MarkdownEdit) => MarkdownEdit> = {
	b: state => wrapSelection(state, '**'),
	i: state => wrapSelection(state, '*'),
	e: state => wrapSelection(state, '`'),
}

// MarkdownField — многострочное поле с панелью форматирования: админ области
// пишет текст так же, как в Mattermost, и видит, какие маркеры уйдут получателю.
export const MarkdownField: FC<MarkdownFieldProps> = ({
	value,
	onChange,
	placeholder = 'Текст сообщения',
	minRows = 3,
	maxRows = 10,
	disabled,
}) => {
	const inputRef = useRef<HTMLTextAreaElement | null>(null)
	const pendingSelection = useRef<{ start: number; end: number } | null>(null)

	const apply = (run: (state: MarkdownEdit) => MarkdownEdit) => {
		const input = inputRef.current
		const start = input?.selectionStart ?? value.length
		const end = input?.selectionEnd ?? value.length
		const result = run({ value, start, end })
		pendingSelection.current = { start: result.start, end: result.end }
		onChange(result.value)
	}

	// Позицию курсора восстанавливаем после того, как родитель отдаст новое
	// значение: до рендера textarea ещё содержит старый текст.
	useLayoutEffect(() => {
		const selection = pendingSelection.current
		const input = inputRef.current
		if (!selection || !input) return

		pendingSelection.current = null
		input.focus()
		input.setSelectionRange(selection.start, selection.end)
	}, [value])

	const onKeyDown = (event: KeyboardEvent<HTMLTextAreaElement>) => {
		if (!(event.ctrlKey || event.metaKey)) return

		const key = event.key.toLowerCase()
		if (event.shiftKey && key === 'c') {
			event.preventDefault()
			apply(wrapCodeBlock)
			return
		}
		const shortcut = SHORTCUTS[key]
		if (!shortcut || event.shiftKey || event.altKey) return
		event.preventDefault()
		apply(shortcut)
	}

	return (
		<Stack spacing={0.5}>
			<Stack direction='row' sx={{ alignItems: 'center', flexWrap: 'wrap', gap: 0.25 }}>
				{ACTIONS.map((action, index) => {
					const Icon = action.icon
					return (
						<Box key={action.label} sx={{ display: 'flex', alignItems: 'center' }}>
							{/* Разделяем вставку в строку, блоки и список — как в панели MM. */}
							{index === 4 || index === 5 || index === 7 ? (
								<Divider orientation='vertical' flexItem sx={{ mx: 0.5, my: 1 }} />
							) : null}
							<Tooltip title={action.label} disableInteractive>
								<span>
									<IconButton
										size='small'
										disabled={disabled}
										onClick={() => apply(action.run)}
										aria-label={action.label}
										sx={{ color: 'text.secondary' }}
									>
										<Icon sx={{ fontSize: 18 }} />
									</IconButton>
								</span>
							</Tooltip>
						</Box>
					)
				})}
			</Stack>

			<TextField
				value={value}
				onChange={event => onChange(event.target.value)}
				multiline
				minRows={minRows}
				maxRows={maxRows}
				fullWidth
				disabled={disabled}
				placeholder={placeholder}
				slotProps={{
					htmlInput: {
						onKeyDown,
						ref: (node: HTMLInputElement | HTMLTextAreaElement | null) => {
							inputRef.current = node instanceof HTMLTextAreaElement ? node : null
						},
					},
				}}
			/>
		</Stack>
	)
}
