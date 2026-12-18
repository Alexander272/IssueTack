export type LicenseStatus = 'active' | 'expiring' | 'expired' | 'perpetual' | 'pending'

/**
 * Фасет-фильтр реестра (чипы сводки): одно измерение «на что смотреть»,
 * активен ровно один. Персистится в URL (?focus=soon|expired|nofree|notactivated).
 */
export type LicenseFocus = 'all' | 'soon' | 'expired' | 'nofree' | 'notactivated'

/** Поля сортировки реестра (колонки таблицы; совпадают с бэкенд-репозиторием). */
export type LicenseSortField = 'name' | 'seats' | 'expiresAt' | 'site' | 'purchaseDate'

/** Группировка реестра: пустая строка — без группировки (плоский список). */
export type LicenseGroupBy = '' | 'category'

/** Открытый держатель в списке реестра: подпись и тип (иконка/сокращение),
 *  id выдачи — для действий из раскрытой строки (открепить). */
export interface ILicenseHolderRef {
	id: string
	label: string
	kind: 'employee' | 'free' | 'device'
	seats: number
}

export interface ILicense {
	id: string
	realmId: string
	name: string
	vendor: string
	/** Идентификатор лицензии у поставщика (MS License ID и т.п.). */
	externalId: string
	version: string
	/** Редакция/вид: Home & Business, Professional, OEM, Retail… */
	edition: string
	login: string
	/** Пароль аккаунта активации. Пуст и passwordMasked=true без license:write. */
	password: string
	passwordMasked: boolean
	/** Ключ продукта. Пуст и keyMasked=true, если нет license:write. */
	licenseKey: string
	keyMasked: boolean
	/** Ключ на карточке от поставщика (активация на сайте). Секрет, как licenseKey. */
	cardKey: string
	cardKeyMasked: boolean
	totalSeats: number
	usedSeats: number
	purchaseDate: string | null
	/** Дата активации ключа у вендора; null — не активирована/не ведётся. */
	activationDate: string | null
	/** Срок в месяцах с даты активации; null — срока от активации нет (дата ручная или бессрочная). */
	termMonths: number | null
	expiresAt: string | null
	/** Открытые держатели (для колонки реестра); пустой список — массив, не null. */
	holders: ILicenseHolderRef[]
	autoRenew: boolean
	/** Магазин/поставщик (подсказки свободного ввода, как у оборудования). */
	shop: string
	orderNumber: string
	siteId: string | null
	siteName: string
	/** Категория по назначению продукта; null — не задана. */
	categoryId: string | null
	categoryName: string
	renewalTaskEnabled: boolean
	/** Бракованная лицензия (не активируется у вендора): исключается из статистики мест и прогноза. */
	isDefective: boolean
	notes: string
	createdBy: string | null
	createdAt: string
	updatedAt: string
}

export interface ILicenseDTO {
	id?: string | null
	name: string
	vendor: string
	externalId: string
	version: string
	edition: string
	login: string
	password: string
	licenseKey: string
	/** Ключ на карточке; пустой при правке — «не менять» (как licenseKey). */
	cardKey?: string
	// Причина смены ключа из формы — пишется в историю только при реальной
	// смене ключа при правке.
	keyChangeReason?: string
	totalSeats: number
	purchaseDate: string | null
	activationDate: string | null
	// Срок в месяцах с активации: nil — не менять (правка), 0 — сбросить, >0 — установить.
	termMonths?: number | null
	expiresAt: string | null
	autoRenew: boolean
	/** Магазин/поставщик (подсказки свободного ввода, как у оборудования). */
	shop: string
	orderNumber: string
	siteId: string | null
	categoryId?: string | null
	renewalTaskEnabled: boolean
	isDefective?: boolean
	notes: string
}

/** Категория лицензий из справочника настроек (ведение — менеджер реалма). */
export interface ILicenseCategory {
	id: string
	realmId: string
	name: string
	createdAt: string
	updatedAt: string
}

/** Тип субъекта гранта доступа по категории. */
export type LicenseAccessSubjectType = 'group' | 'user'

/** Грант доступа к категории лицензий: субъект (группа или пользователь
 * реалма) может читать и/или писать лицензии этой категории. */
export interface ILicenseCategoryAccess {
	id: string
	realmId: string
	categoryId: string
	subjectType: LicenseAccessSubjectType
	subjectId: string
	canRead: boolean
	canWrite: boolean
	createdAt?: string
	updatedAt?: string
}

/** DTO установки гранта (upsert по категории+субъекту). */
export interface ILicenseCategoryAccessDTO {
	categoryId: string
	subjectType: LicenseAccessSubjectType
	subjectId: string
	canRead: boolean
	canWrite: boolean
}

export interface ILicenseList {
	data: ILicense[]
	total: number
}

export interface ILicenseFilter {
	search?: string
	siteId?: string
	siteIds?: string[]
	holderIds?: string[]
	equipmentIds?: string[]
	categoryIds?: string[]
	expiresFrom?: string
	expiresTo?: string
	status?: LicenseStatus | ''
	freeSeats?: boolean
	/** Только лицензии с лимитом, где все места заняты (фасет «Без свободных мест»). */
	noFreeSeats?: boolean
	/** Строка сортировки вида "seats_desc,expiresAt_asc" (до 3 ключей, как у заявок). */
	sort?: string
	/** Группировка по категориям на бэкенде ('category'): сервер сортирует по категории, фронт режет на группы. */
	groupBy?: string
	limit?: number
	offset?: number
}

/** Измерения поповера фильтров (как EquipmentFilters у оборудования). */
export interface LicenseFilterValues {
	siteIds: string[]
	holderIds: string[]
	equipmentIds: string[]
	categoryIds: string[]
	/** Диапазон даты окончания (YYYY-MM-DD); пустая строка — не задан. */
	expiresFrom: string
	expiresTo: string
}

/** Сотрудник с открытыми выдачами лицензий — опция фильтра «Сотрудник». */
export interface ILicenseHolderUser {
	id: string
	lastName: string
	firstName: string
	username: string
}

/** Держатели с открытыми выдачами лицензий (сотрудники и устройства) для фильтров реестра. */
export interface ILicenseHolders {
	users: ILicenseHolderUser[]
	equipments: ILicenseHolderEquipment[]
}

/** Устройство с открытыми выдачами лицензий — опция фильтра «Устройство». */
export interface ILicenseHolderEquipment {
	id: string
	name: string
	typeName: string
	serialNumber: string | null
	inventoryNumber: string | null
	siteName: string
	locationName: string
}

/** Подсказки freeSolo-полей формы: уже встречавшиеся вендоры/версии реалма. */
export interface ILicenseHints {
	vendors: string[]
	versions: string[]
	shops: string[]
}

export interface ILicenseStats {
	total: number
	expiringSoon: number
	expired: number
	perpetual: number
	pending: number
	/** Лицензий с лимитом, где все места заняты; суммарные свободные места не считаем. */
	noFreeSeats: number
	/** Из noFreeSeats — с перерасходом (used > total). */
	overLimit: number
}

export interface ILicenseAssignment {
	id: string
	licenseId: string
	holderUserId: string | null
	holderName: string
	holderFullName: string
	departmentId: string | null
	departmentName: string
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
	/** Прежняя выдача, из которой перенесена эта (null — обычная выдача). */
	transferredFromId: string | null
	transferredFromHolderName: string
}

export interface ITransferLicenseDTO {
	holderUserId?: string | null
	holderName?: string
	equipmentId?: string | null
	departmentId?: string | null
	siteId?: string | null
	seats?: number
	transferredAt?: string | null
	comment: string
}

export interface ILicenseKeyHistory {
	id: string
	licenseId: string
	/** Старый и новый ключи; без license:write оба — маска «••••••••». */
	oldKey: string
	newKey: string
	/** Причина смены из формы («Продление», «Компрометация…»); null — не указана. */
	reason: string | null
	changedBy: string | null
	changedByName: string
	createdAt: string
}

export interface ILicenseHolderInput {
	holderUserId?: string | null
	holderName?: string
	equipmentId?: string | null
	departmentId?: string | null
}

export interface IAssignLicenseDTO {
	/** Пакетная выдача: все держатели одним запросом (по строке на каждого). */
	holders?: ILicenseHolderInput[]
	holderUserId?: string | null
	holderName?: string
	equipmentId?: string | null
	departmentId?: string | null
	siteId?: string | null
	seats: number
	assignedAt?: string | null
	comment: string
}

export interface ILinkLicenseHolderDTO {
	holderUserId?: string | null
	equipmentId?: string | null
}

export interface ISplitAssignmentPart {
	holderName?: string
	holderUserId?: string | null
	equipmentId?: string | null
}

export interface ISplitLicenseAssignmentDTO {
	parts: ISplitAssignmentPart[]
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
	// Исполнитель/группа и срок связанной заявки — подписи из джойнов бэкенда.
	ticketAssigneeName: string
	ticketGroupName: string
	ticketDueDate: string | null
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
	/** Не создавать авто-задачу для лицензий с автопродлением вендора. */
	skipAutoRenew: boolean
	createdBy: string | null
	configured: boolean
	updatedAt: string
}

export interface ILicenseImportRow {
	row: number
	name: string
	status: 'created' | 'failed'
	error: string
	note: string
	licenseId: string | null
}

export interface ILicenseImportResult {
	total: number
	created: number
	failed: number
	rows: ILicenseImportRow[]
}

export interface ILicenseTaskSettingsDTO {
	enabled: boolean
	daysBefore: number
	categoryId: string | null
	priority: string
	title: string
	description: string
	skipAutoRenew: boolean
}
