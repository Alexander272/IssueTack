import type { EquipmentStatus, IEquipmentFilter } from '../../types/equipment'

// Фильтр по типу в тулбаре: всё / единицы / комплекты.
export type TypeFilter = 'all' | 'unit' | 'kit'

// Один выбранный адрес: площадка целиком (locationId === null) или локация
// внутри площадки (оба поля). Плюральное поле нужно, чтобы выбрать сразу
// несколько площадок/локаций — одиночный PlaceSelect для этого не годится.
export type PlaceFilter = {
	siteId: string
	locationId: string | null
}

export type EquipmentFilters = {
	search: string
	typeFilter: TypeFilter
	statuses: EquipmentStatus[]
	// Тип оборудования из справочника (не путать с typeFilter: единица/комплект).
	typeIds: string[]
	holderIds: string[]
	places: PlaceFilter[]
	// Гарантия истекает в ближайшие N дней; 0 — не фильтровать.
	warrantyWithinDays: number
}

// Фабрика, а не константа: массивы не должны делиться между сбросом и текущим
// состоянием (иначе случайный push в одном месте мутировал бы «дефолт»).
export const createDefaultEquipmentFilters = (): EquipmentFilters => ({
	search: '',
	typeFilter: 'all',
	statuses: [],
	typeIds: [],
	holderIds: [],
	places: [],
	warrantyWithinDays: 0,
})

// Тип фильтра → is_kit для запроса: не задан («all») — не фильтровать, единицы / комплекты — только свои.
export const IS_KIT_BY_TYPE: Record<TypeFilter, boolean | undefined> = { all: undefined, unit: false, kit: true }

// Единая сборка серверного фильтра из состояния тулбара: плоский список,
// экспорт в шапке и дерево должны видеть один и тот же срез. query — уже
// дебаунсированный и обрезанный поиск; пагинация — только у списочных запросов.
export const toEquipmentFilter = (
	filters: EquipmentFilters,
	query: string,
	pagination?: { limit: number; offset: number },
): IEquipmentFilter => ({
	search: query || undefined,
	statuses: filters.statuses.length > 0 ? filters.statuses : undefined,
	isKit: IS_KIT_BY_TYPE[filters.typeFilter],
	typeIds: filters.typeIds.length > 0 ? filters.typeIds : undefined,
	holderIds: filters.holderIds.length > 0 ? filters.holderIds : undefined,
	places: filters.places.length > 0 ? JSON.stringify(filters.places) : undefined,
	warrantyWithinDays: filters.warrantyWithinDays > 0 ? filters.warrantyWithinDays : undefined,
	...pagination,
})

// Дерево понимает только статусы/isKit/includeWrittenOff и поиск по реквизитам
// уровня. Остальные фильтры могут найти совпадение на любой глубине, поэтому
// уводят в плоский серверный список — как это раньше делали поиск и место.
// query — уже дебаунсированный поиск из списка.
export const isTreeMode = (filters: EquipmentFilters, query = filters.search) =>
	query.trim().length === 0 &&
	filters.typeIds.length === 0 &&
	filters.holderIds.length === 0 &&
	filters.places.length === 0 &&
	filters.warrantyWithinDays === 0
