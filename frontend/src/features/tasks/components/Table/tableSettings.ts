import { useCallback, useEffect, useState } from 'react'

import {
	TASK_COLUMNS,
	isColumnWidthStep,
	type ColumnWidthStep,
	type ResizableColumnField,
	type TaskColumnField,
} from './taskView'

/** Настройки таблицы заявок: видимость/шаги ширин колонок и доп. строка с описанием. */
export interface TaskTableSettings {
	/** Колонки, скрытые пользователем. Поверх правил вкладки/группировки/роли. */
	hidden: TaskColumnField[]
	/**
	 * Шаг ширины (-2..+2) относительно дефолта колонки. Отсутствие записи = 0:
	 * централизованная правка базовых ширин/шкалы доходит до всех, кто не менял колонку.
	 */
	widthSteps: Partial<Record<ResizableColumnField, ColumnWidthStep>>
	/** Показывать описание заявки раскрываемой дополнительной строкой. */
	showDescription: boolean
}

/** Возвращаемое значение useTaskTableSettings — то, что нужно и панели, и таблице. */
export interface TaskTableSettingsState {
	settings: TaskTableSettings
	onChange: (patch: Partial<TaskTableSettings>) => void
	onReset: () => void
}

const STORAGE_KEY = '@issueTrack/taskTableSettings'
/** v3: вместо пикселей/пресетов хранится шаг ширины; старые форматы игнорируются. */
const STORAGE_VERSION = 3

/** Колонки, которые нельзя скрыть: «Тема» — смысл строки, без неё таблица нечитаема. */
export const LOCKED_COLUMN_FIELDS = new Set<TaskColumnField>(['title'])

export const isColumnLocked = (field: TaskColumnField): boolean => LOCKED_COLUMN_FIELDS.has(field)

/** Быстрые наборы колонок — скрывают всё, чего нет в наборе. */
export interface TaskTablePreset {
	id: 'min' | 'std' | 'all'
	label: string
	fields: TaskColumnField[]
}

export const TASK_TABLE_PRESETS: TaskTablePreset[] = [
	{ id: 'min', label: 'Минимум', fields: ['ticketNumber', 'title', 'status'] },
	{ id: 'std', label: 'Стандарт', fields: ['ticketNumber', 'title', 'owner', 'dueDate', 'priority', 'status'] },
	{ id: 'all', label: 'Все', fields: TASK_COLUMNS.map(col => col.field) },
]

/** Скрытие, соответствующее пресету: набор общий, а не контекстный. */
export const presetHiddenFields = (preset: TaskTablePreset): TaskColumnField[] =>
	TASK_COLUMNS.map(col => col.field).filter(
		field => !preset.fields.includes(field) && !isColumnLocked(field),
	)

export const DEFAULT_TASK_TABLE_SETTINGS: TaskTableSettings = {
	hidden: [],
	widthSteps: {},
	showDescription: false,
}

const KNOWN_FIELDS = new Set<string>(TASK_COLUMNS.map(col => col.field))

const emptySettings = (): TaskTableSettings => ({ hidden: [], widthSteps: {}, showDescription: false })

export const isDefaultTableSettings = (settings: TaskTableSettings): boolean =>
	settings.hidden.length === 0 &&
	Object.keys(settings.widthSteps).length === 0 &&
	!settings.showDescription

/**
 * Приводит произвольное (в т.ч. сохранённое в localStorage) значение к настройкам:
 * неизвестные колонки выкидываются, невалидные шаги игнорируются,
 * закреплённые колонки («Тема») скрыть нельзя.
 */
const normalize = (raw: unknown): TaskTableSettings => {
	if (!raw || typeof raw !== 'object') return emptySettings()

	const data = raw as Record<string, unknown>

	const hidden = Array.isArray(data.hidden)
		? Array.from(
				new Set(
					data.hidden.filter(
						(value): value is TaskColumnField =>
							typeof value === 'string' &&
							KNOWN_FIELDS.has(value) &&
							!isColumnLocked(value as TaskColumnField),
					),
				),
			)
		: []

	const widthSteps: TaskTableSettings['widthSteps'] = {}
	if (data.widthSteps && typeof data.widthSteps === 'object') {
		for (const [field, value] of Object.entries(data.widthSteps as Record<string, unknown>)) {
			if (!KNOWN_FIELDS.has(field) || isColumnLocked(field as TaskColumnField)) continue
			// 0 = дефолт; не сохраняем, чтобы правка базы/шкалы доходила до всех.
			if (!isColumnWidthStep(value) || value === 0) continue
			widthSteps[field as ResizableColumnField] = value
		}
	}

	return {
		hidden,
		widthSteps,
		showDescription: data.showDescription === true,
	}
}

const loadTableSettings = (): TaskTableSettings => {
	try {
		const saved = localStorage.getItem(STORAGE_KEY)
		if (!saved) return emptySettings()
		const parsed = JSON.parse(saved)
		if (!parsed || typeof parsed !== 'object') return emptySettings()
		return normalize(parsed)
	} catch {
		return emptySettings()
	}
}

export const useTaskTableSettings = (): TaskTableSettingsState => {
	const [settings, setSettings] = useState<TaskTableSettings>(loadTableSettings)

	useEffect(() => {
		try {
			localStorage.setItem(STORAGE_KEY, JSON.stringify({ v: STORAGE_VERSION, ...settings }))
		} catch {
			/* storage может быть недоступен — настройки просто не переживут перезагрузку */
		}
	}, [settings])

	const onChange = useCallback((patch: Partial<TaskTableSettings>) => {
		setSettings(prev => normalize({ ...prev, ...patch }))
	}, [])

	const onReset = useCallback(() => setSettings(emptySettings()), [])

	return { settings, onChange, onReset }
}
