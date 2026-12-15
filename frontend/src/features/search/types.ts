// Событие открытия палитры извне (кнопка в поле обычного поиска): палитра
// слушает его на window, кнопки не тянут состояние палитры в пропсах.
export const OPEN_SEARCH_PALETTE_EVENT = 'issue-track:open-search-palette'

// Контракт глобального поиска (Ctrl+K): компактные карточки трёх реестров.

export interface IGlobalSearchTicket {
	id: string
	number: number | null
	title: string
	status: string
}

export interface IGlobalSearchEquipment {
	id: string
	name: string
	inventoryNumber: string | null
	serialNumber: string | null
	status: string
	holder: string
}

export interface IGlobalSearchLicense {
	id: string
	name: string
	vendor: string
	version: string
	edition: string
	externalId: string
	termMonths: number | null
	expiresAt: string | null
}

export interface IGlobalSearchPerson {
	id: string
	label: string
	username: string
}

export interface IGlobalSearchResults {
	tickets: IGlobalSearchTicket[]
	equipment: IGlobalSearchEquipment[]
	licenses: IGlobalSearchLicense[]
	people: IGlobalSearchPerson[]
}
