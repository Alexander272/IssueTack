import type { ILicense, ILicenseDTO } from '../../types/license'

// Значения формы лицензии: тумблеры «Без лимита»/«Бессрочная» — локальная
// UI-семантика мокапа; в DTO превращаются обратно в totalSeats=0 / expiresAt=null.
export type LicenseFormValues = {
	name: string
	vendor: string
	externalId: string
	version: string
	edition: string
	login: string
	password: string
	licenseKey: string
	cardKey: string
	// Причина смены ключа — поле показывается только при реальной смене.
	keyChangeReason: string
	// Срок в месяцах с даты активации; 0 — срока нет (дата окончания ручная).
	termMonths: number
	unlimited: boolean
	totalSeats: number
	purchaseDate: string | null
	activationDate: string | null
	expiresAt: string | null
	perpetual: boolean
	autoRenew: boolean
	shop: string
	orderNumber: string
	siteId: string
	categoryId: string
	renewalTaskEnabled: boolean
	isDefective: boolean
	notes: string
}

export const toFormValues = (license: ILicense | null): LicenseFormValues =>
	license
		? {
				name: license.name,
				vendor: license.vendor,
				externalId: license.externalId,
				version: license.version,
				edition: license.edition,
				login: license.login,
				password: license.password,
				licenseKey: license.licenseKey,
				cardKey: license.cardKey ?? '',
				keyChangeReason: '',
				termMonths: license.termMonths ?? 0,
				unlimited: license.totalSeats === 0,
				totalSeats: license.totalSeats,
				purchaseDate: license.purchaseDate,
				activationDate: license.activationDate,
				expiresAt: license.expiresAt,
				// Неактивированная со сроком — не бессрочная, а pending.
				perpetual: !license.expiresAt && !license.termMonths,
				autoRenew: license.autoRenew,
				shop: license.shop,
				orderNumber: license.orderNumber,
				siteId: license.siteId ?? '',
				categoryId: license.categoryId ?? '',
				renewalTaskEnabled: license.renewalTaskEnabled,
				isDefective: license.isDefective ?? false,
				notes: license.notes,
			}
		: {
				name: '',
				vendor: '',
				externalId: '',
				version: '',
				edition: '',
				login: '',
				password: '',
				licenseKey: '',
				cardKey: '',
				keyChangeReason: '',
				termMonths: 0,
				unlimited: false,
				totalSeats: 1,
				purchaseDate: null,
				activationDate: null,
				expiresAt: null,
				perpetual: false,
				autoRenew: false,
				shop: '',
				orderNumber: '',
				siteId: '',
				categoryId: '',
				renewalTaskEnabled: true,
				isDefective: false,
				notes: '',
			}

// Клиентская валидация до запроса (серверная зеркалит те же правила).
export const validateLicenseForm = (form: LicenseFormValues): string | null => {
	if (!form.name.trim()) return 'Укажите название лицензии'
	if (!form.unlimited && !Number(form.totalSeats)) return 'Укажите всего мест или включите «Без лимита»'
	if (form.purchaseDate && form.expiresAt && !form.perpetual && form.expiresAt < form.purchaseDate) {
		return 'Дата окончания не может быть раньше даты покупки'
	}
	if (form.purchaseDate && form.activationDate && form.activationDate < form.purchaseDate) {
		return 'Дата активации не может быть раньше даты покупки'
	}
	if (form.activationDate && form.expiresAt && !form.perpetual && form.expiresAt < form.activationDate) {
		return 'Дата окончания не может быть раньше даты активации'
	}
	return null
}

export const buildLicenseDTO = (form: LicenseFormValues, license: ILicense | null): ILicenseDTO => ({
	id: license?.id ?? null,
	name: form.name.trim(),
	vendor: form.vendor.trim(),
	externalId: form.externalId.trim(),
	version: form.version.trim(),
	edition: form.edition.trim(),
	login: form.login.trim(),
	password: form.password,
	licenseKey: form.licenseKey.trim(),
	cardKey: form.cardKey.trim(),
	keyChangeReason: form.keyChangeReason.trim(),
	termMonths: form.termMonths > 0 ? form.termMonths : 0,
	totalSeats: form.unlimited ? 0 : Math.max(0, Number(form.totalSeats) || 0),
	purchaseDate: form.purchaseDate || null,
	activationDate: form.activationDate || null,
	expiresAt: form.perpetual ? null : form.expiresAt || null,
	autoRenew: form.autoRenew,
	shop: form.shop.trim(),
	orderNumber: form.orderNumber.trim(),
	siteId: form.siteId || null,
	categoryId: form.categoryId || null,
	renewalTaskEnabled: form.renewalTaskEnabled,
	isDefective: form.isDefective,
	notes: form.notes,
})
