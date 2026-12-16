import type { ITask } from '../../types/task'
import { useRowExpansion } from '@/hooks/useRowExpansion'

/**
 * Раскрытием описаний в таблице заявок владеет общий useRowExpansion
 * (дефолт + исключения, персист в localStorage); здесь — только адаптер
 * под заявки: ключ хранилища и «есть описание» как признак содержимого.
 * Формат сохранённого состояния тот же, что был до вынесения в хук, —
 * ранее сохранённые раскрытия продолжают работать.
 */
const STORAGE_KEY = '@issueTrack/taskDescriptionsExpanded'

export interface DescriptionExpansionState {
	isExpanded: (id: string) => boolean
	/** Клик по шеврону строки: переключает состояние относительно дефолта. */
	toggle: (id: string) => void
	/** «Развернуть все»: все раскрыты, отдельных id не храним. */
	expandAll: () => void
	/** «Свернуть все»: полный дефолт, ключ из localStorage удаляется. */
	collapseAll: () => void
	/** Все строки с непустым описанием раскрыты (с учётом исключений). */
	allExpanded: boolean
	/** Есть ли в выдаче хотя бы одна строка с описанием. */
	hasDescriptions: boolean
}

export const useDescriptionExpansion = (tasks: ITask[]): DescriptionExpansionState => {
	const state = useRowExpansion(
		tasks.map(task => ({ id: task.id, hasContent: Boolean(task.description?.trim()) })),
		STORAGE_KEY,
	)

	return {
		isExpanded: state.isExpanded,
		toggle: state.toggle,
		expandAll: state.expandAll,
		collapseAll: state.collapseAll,
		allExpanded: state.allExpanded,
		hasDescriptions: state.hasItems,
	}
}
