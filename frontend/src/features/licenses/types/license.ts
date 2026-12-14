export type LicenseStatus = 'active' | 'expiring' | 'expired' | 'perpetual'

export interface ILicense {
	id: string
	realmId: string
	name: string
	vendor: string
	/** Ключ продукта. Пуст и keyMasked=true, если нет license:write. */
	licenseKey: string
	keyMasked: boolean
	totalSeats: number
	usedSeats: number
	purchaseDate: string | null
	expiresAt: string | null
	autoRenew: boolean
	supplier: string
	purchasePrice: string | null
	siteId: string | null
	siteName: string
	renewalTaskEnabled: boolean
	notes: string
	createdBy: string | null
	createdAt: string
	updatedAt: string
}

export interface ILicenseDTO {
	id?: string | null
	name: string
	vendor: string
	licenseKey: string
	totalSeats: number
	purchaseDate: string | null
	expiresAt: string | null
	autoRenew: boolean
	supplier: string
	purchasePrice: string | null
	siteId: string | null
	renewalTaskEnabled: boolean
	notes: string
}

export interface ILicenseList {
	data: ILicense[]
	total: number
}

export interface ILicenseFilter {
	search?: string
	vendor?: string
	siteId?: string
	status?: LicenseStatus | ''
	freeSeats?: boolean
	sort?: string
	limit?: number
	offset?: number
}

export interface ILicenseStats {
	total: number
	expiringSoon: number
	expired: number
	perpetual: number
	freeSeats: number
}

export interface ILicenseAssignment {
	id: string
	licenseId: string
	holderUserId: string | null
	holderName: string
	holderFullName: string
	equipmentId: string | null
	equipmentName: string
	siteId: string | null
	siteName: string
	seats: number
	assignedAt: string
	returnedAt: string | null
	assignedBy: string | null
	assignedByName: string
	comment: string
}

export interface ILicenseHolderInput {
	holderUserId?: string | null
	holderName?: string
	equipmentId?: string | null
}

export interface IAssignLicenseDTO {
	/** Пакетная выдача: все держатели одним запросом (по строке на каждого). */
	holders?: ILicenseHolderInput[]
	holderUserId?: string | null
	holderName?: string
	equipmentId?: string | null
	siteId?: string | null
	seats: number
	assignedAt?: string | null
	comment: string
}

export interface IReturnLicenseDTO {
	returnedAt?: string | null
	comment: string
}

export interface ILicenseRenewalTask {
	id: string
	licenseId: string
	expiresAt: string
	ticketId: string | null
	ticketNumber: number | null
	ticketTitle: string
	ticketStatus: string
	source: 'auto' | 'manual'
	createdBy: string | null
	createdAt: string
}

export interface ILicenseTaskSettings {
	realmId: string
	enabled: boolean
	daysBefore: number
	categoryId: string | null
	categoryName: string
	priority: string
	title: string
	description: string
	createdBy: string | null
	configured: boolean
	updatedAt: string
}

export interface ILicenseTaskSettingsDTO {
	enabled: boolean
	daysBefore: number
	categoryId: string | null
	priority: string
	title: string
	description: string
}
