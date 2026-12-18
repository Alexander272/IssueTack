export type EquipmentTypeKind = 'device' | 'component' | 'periphery' | 'consumable'

export const EQUIPMENT_TYPE_KIND_LABELS: Record<EquipmentTypeKind, string> = {
	device: 'Устройство',
	component: 'Комплектующее',
	periphery: 'Периферия',
	consumable: 'Расходник',
}

export const EQUIPMENT_TYPE_KIND_OPTIONS = (Object.keys(EQUIPMENT_TYPE_KIND_LABELS) as EquipmentTypeKind[]).map(
	value => ({
		value,
		label: EQUIPMENT_TYPE_KIND_LABELS[value],
	}),
)

// canBePart сообщает, можно ли единицу такого типа включить в физический состав
// (parent_id): комплектующее или расходник.
export const canBePart = (kind?: EquipmentTypeKind) => kind === 'component' || kind === 'consumable'

// canTrackQuantity — количественный учёт доступен только расходникам и
// периферии: у устройств и комплектующих есть серийный номер и держатель.
export const canTrackQuantity = (kind?: EquipmentTypeKind) => kind === 'consumable' || kind === 'periphery'

// EquipmentUnit — единица измерения позиции, задаётся на типе. API отдаёт
// фиксированный список; quantity всегда строка с тремя знаками («12.500»).
export type EquipmentUnit = 'piece' | 'meter' | 'kg' | 'set'

export const EQUIPMENT_UNIT_LABELS: Record<EquipmentUnit, string> = {
	piece: 'шт.',
	meter: 'м',
	kg: 'кг',
	set: 'компл.',
}

export const EQUIPMENT_UNIT_OPTIONS = (Object.keys(EQUIPMENT_UNIT_LABELS) as EquipmentUnit[]).map(value => ({
	value,
	label: EQUIPMENT_UNIT_LABELS[value],
}))

export interface IEquipmentType {
	id: string
	realmId: string
	name: string
	kind: EquipmentTypeKind
	// icon — ключ из реестра typeIcons; '' = «Авто» (подбор по названию типа).
	icon: string
	// quantityTracked — позиции этого типа учитываются количеством, а не
	// штучными карточками: одинаковые позиции сливаются, выдача недоступна.
	quantityTracked: boolean
	// showInLicenseList — единицы типа выводятся в выборе оборудования при
	// выдаче/переносе лицензии. Дефолт false: в лицензионные списки тип
	// попадает, только когда его явно включили. На реестр оборудования не
	// влияет.
	showInLicenseList: boolean
	unit: EquipmentUnit
	sortOrder: number
	createdAt: string
	updatedAt: string
}

export interface IEquipmentTypeDTO {
	id?: string
	realmId?: string
	name: string
	kind: EquipmentTypeKind
	icon: string
	quantityTracked?: boolean
	// Опциональное: не присланное значение сервер трактует как «скрыто» на
	// создании и «не менять» на правке (указатель в DTO бэкенда отличает
	// «не прислано» от явного false).
	showInLicenseList?: boolean
	unit?: EquipmentUnit
	sortOrder: number
}

// IEquipmentShop — магазин из справочника реалма: источник подсказок для поля
// «Магазин» (autocomplete). Единица хранит название текстом, справочник лишь
// даёт варианты, чтобы одно и то же не вводили заново.
export interface IEquipmentShop {
	id: string
	realmId: string
	name: string
	createdAt: string
}

export type EquipmentStatus =
	| 'in_stock'
	| 'in_use'
	| 'repair'
	| 'defective'
	| 'reserved'
	| 'written_off'
	| 'out_of_stock'

const EQUIPMENT_STATUS_MAP: Record<EquipmentStatus, { label: string; color: string }> = {
	in_stock: { label: 'На складе', color: '#6b7280' },
	in_use: { label: 'В эксплуатации', color: '#16a34a' },
	repair: { label: 'В ремонте', color: '#ea580c' },
	defective: { label: 'Дефектное', color: '#ca8a04' },
	reserved: { label: 'Зарезервировано', color: '#2563eb' },
	written_off: { label: 'Списано', color: '#dc2626' },
	// Нулевой остаток — не списание: позицию можно пополнить приходом.
	out_of_stock: { label: 'Закончился', color: '#ca8a04' },
}

export const getEquipmentStatus = (status: EquipmentStatus) =>
	EQUIPMENT_STATUS_MAP[status] ?? { label: status, color: '#6b7280' }

// Статусы, скрытые из селектов: «в ремонте» и «зарезервировано» пока нечем
// управлять (нет ни ремонтных работ, ни брони); «закончился» ставит бэкенд при
// нулевом остатке. Из мапы и из типа они не убраны: значение остаётся в БД и в
// истории, а карточка/лента показывают его как раньше (иначе уже отправленные в
// ремонт единицы отобразились бы сырым кодом).
export const EQUIPMENT_STATUS_HIDDEN: EquipmentStatus[] = ['repair', 'reserved', 'out_of_stock']

export const EQUIPMENT_STATUS_OPTIONS = Object.entries(EQUIPMENT_STATUS_MAP)
	.filter(([value]) => !EQUIPMENT_STATUS_HIDDEN.includes(value as EquipmentStatus))
	.map(([value, { label }]) => ({
		value: value as EquipmentStatus,
		label,
	}))

// В фильтре нужны все статусы, включая скрытые из форм: единицы в ремонте и
// зарезервированные остаются в БД и в истории, их должно быть чем найти.
export const EQUIPMENT_FILTER_STATUS_OPTIONS = Object.entries(EQUIPMENT_STATUS_MAP).map(([value, { label }]) => ({
	value: value as EquipmentStatus,
	label,
}))

// Статусы, которые выводятся из держателя, а не выбираются вручную: «в
// эксплуатации» ставит выдача, «на складе» — возврат (бэкенд делает это в
// Assign/Unassign и повторно в Create/Update). Поэтому их нет в селекте статуса
// формы, а в шапке карточки они не дублируются чипом — про «на складе»/«в
// эксплуатации» и так говорит блок «Закреплено за» ниже.
export const HOLDER_DERIVED_STATUSES: EquipmentStatus[] = ['in_stock', 'in_use']

export interface IEquipment {
	id: string
	realmId: string
	// typeId — null у комплекта: у комплекта нет типа (только у единиц).
	typeId: string | null
	typeName: string
	typeKind: EquipmentTypeKind
	// typeIcon — явный ключ иконки типа; '' = «Авто» (подбор по typeName).
	typeIcon: string
	name: string
	vendor: string
	model: string
	serialNumber: string | null
	inventoryNumber: string | null
	// specs — свободные характеристики единицы: плоский словарь строк
	// (ключ — название характеристики). Правится списком в форме.
	specs: Record<string, string>
	// shop/orderNumber — где и по какому заказу куплена единица.
	shop: string | null
	orderNumber: string | null
	status: EquipmentStatus
	parentId: string | null
	siteId: string | null
	siteName: string
	holderUserId: string | null
	holderName: string | null
	holderFullName: string
	// Отдел текущего системного держателя (резолвится бэкендом по users.department_id).
	holderDepartmentName: string
	// returnDueAt — срок возврата текущей (открытой) выдачи. null — держателя нет
	// или срок не задавали. По нему карточка рисует «просрочен возврат».
	returnDueAt: string | null
	// locationId — ссылка на расположение площадки; locationName — подпись,
	// резолвится бэкендом (как siteName), поэтому справочник клиенту не нужен.
	locationId: string | null
	locationName: string
	purchaseDate: string | null
	commissionedAt: string | null
	warrantyDurationValue: number
	warrantyDurationUnit: 'years' | 'months'
	warrantyUntil: string | null
	serviceLifeDurationValue: number
	serviceLifeDurationUnit: 'years' | 'months'
	serviceLifeUntil: string | null
	notes: string
	// quantityTracked — позиция ведётся количеством: quantity — остаток строкой
	// с тремя знаками, unit — единица измерения из справочника типа. Такие
	// позиции не выдаются и не списываются как физические единицы.
	quantityTracked: boolean
	quantity: string
	unit: EquipmentUnit
	// containerName — имя контейнера для подписи «внутри …» в плоском списке
	// (физический родитель или логический комплект).
	containerName: string | null
	isKit: boolean
	kitId: string | null
	createdBy: string | null
	createdAt: string
	updatedAt: string
}

export interface IEquipmentDTO {
	id?: string
	typeId?: string
	name: string
	vendor?: string
	model?: string
	serialNumber?: string | null
	inventoryNumber?: string | null
	specs?: Record<string, string>
	shop?: string | null
	orderNumber?: string | null
	status: EquipmentStatus
	parentId?: string | null
	siteId?: string | null
	holderUserId?: string | null
	holderName?: string | null
	locationId?: string | null
	purchaseDate?: string | null
	commissionedAt?: string | null
	warrantyDurationValue?: number
	warrantyDurationUnit?: 'years' | 'months'
	warrantyUntil?: string | null
	serviceLifeDurationValue?: number
	serviceLifeDurationUnit?: 'years' | 'months'
	serviceLifeUntil?: string | null
	notes?: string
	// quantity — только для создания количественной позиции; при правке карточки
	// остаток меняется действиями прихода/списания, а не полем формы.
	quantity?: string
	isKit?: boolean
	kitId?: string | null
	// components — стартовый состав комплекта, принимается только при создании
	// (POST /equipment). В PUT поле игнорируется: состав правится отдельными
	// операциями состава.
	components?: { componentId: string }[]
}

export interface IEquipmentFilter {
	typeId?: string
	status?: EquipmentStatus
	isKit?: boolean
	siteId?: string
	// locationId — фильтр по локации площадки (вместе с siteId из селектора «Место»).
	locationId?: string
	holderId?: string
	serial?: string
	inventory?: string
	search?: string
	// includeWrittenOff — показывать списанное в общем списке. По умолчанию
	// (или при явном статусе) списанные скрыты: это архив, а не рабочий список.
	includeWrittenOff?: boolean
	// Мультиселекты тулбара. statuses заменяет одиночный status и позволяет
	// выбрать «Списано» наравне с другими статусами, не включая архив всегда.
	typeIds?: string[]
	statuses?: EquipmentStatus[]
	holderIds?: string[]
	// places — JSON-массив пар {siteId, locationId}: площадка целиком или
	// конкретная локация. Backend разбирает его отдельно от query-структуры.
	places?: string
	// warrantyWithinDays — гарантия истекает в ближайшие N дней.
	warrantyWithinDays?: number
	// excludeKits — исключить комплекты из выборки. Заявки заводятся на
	// конкретную единицу оборудования, а не на логический комплект.
	excludeKits?: boolean
	// licenseList — срез для селектов выдачи лицензий: только типы с флагом
	// showInLicenseList плюс единицы без типа (комплекты), фильтрует сервер.
	licenseList?: boolean
	limit?: number
	offset?: number
}

export interface IEquipmentList {
	data: IEquipment[]
	total: number
}

// IEquipmentStats — счётчики шапки страницы: единицы, комплекты и
// комплектующие/расходники на складе. Количественные позиции считаются по
// остатку (целые единицы), обычные карточки — по одной за карточку.
export interface IEquipmentStats {
	units: number
	kits: number
	stockParts: number
}

// IEquipmentTreeNode — узел дерева оборудования: единица с текущими детьми
// (члены логического комплекта и/или физический состав). Дерево грузится лениво,
// поэтому children заполнены только у раскрытого уровня, а hasChildren/childCount
// приходят с сервера — по ним рисуется шеврон и счётчик «(N)» без загрузки детей.
export interface IEquipmentTreeNode extends IEquipment {
	children: IEquipmentTreeNode[]
	hasChildren: boolean
	childCount: number
}

export interface IEquipmentTreeList {
	data: IEquipmentTreeNode[]
	total: number
}

// IEquipmentTreeArgs — параметры одного уровня дерева: parentId = undefined — корни,
// иначе дети узла. status/isKit применяются только к корням (как было раньше на клиенте).
export interface IEquipmentTreeArgs {
	parentId?: string
	status?: EquipmentStatus
	// statuses — мультивыбор статусов корней; дерево понимает его наравне с
	// одиночным status. Остальные мультифильтры уводят список в flat-режим.
	statuses?: EquipmentStatus[]
	isKit?: boolean
	// search — подстрочный поиск по реквизитам единицы (имя, серийный/инвентарный
	// номер, магазин, номер заказа). В дереве сужает узлы уровня: на корнях — корни,
	// у детей — состав узла.
	search?: string
	// includeWrittenOff — как в списке: списанные скрыты, пока флаг не выставлен.
	includeWrittenOff?: boolean
	limit?: number
	offset?: number
}

export interface IEquipmentAssignment {
	id: string
	equipmentId: string
	userId: string | null
	holderName: string | null
	siteId: string | null
	locationId: string | null
	locationName: string
	assignedAt: string
	unassignedAt: string | null
	// returnDueAt — ожидаемый срок возврата (null = срок не задавали). Реквизит
	// конкретной выдачи.
	returnDueAt: string | null
	assignedBy: string | null
	comment: string
	// Подписи ссылок резолвит бэкенд (SQL-джойн): клиенту не нужен справочник
	// пользователей и площадок ради строки истории.
	holderFullName: string
	siteName: string
	assignedByName: string
	departmentId: string | null
	departmentName: string
}

export type EquipmentEventType =
	| 'created'
	| 'updated'
	| 'assigned'
	| 'unassigned'
	| 'moved'
	| 'status_changed'
	| 'component_added'
	| 'component_removed'
	| 'component_replaced'
	| 'repaired'
	| 'written_off'
	| 'defective'
	| 'stock_received'
	| 'stock_written_off'
	| 'stock_adjusted'

const EQUIPMENT_EVENT_LABELS: Record<EquipmentEventType, string> = {
	created: 'Создано',
	updated: 'Изменено',
	assigned: 'Выдано',
	unassigned: 'Возвращено',
	moved: 'Перемещено',
	status_changed: 'Смена статуса',
	component_added: 'Добавлен компонент',
	component_removed: 'Удалён компонент',
	component_replaced: 'Замена компонента',
	repaired: 'Ремонт',
	written_off: 'Списание',
	defective: 'Обнаружен дефект',
	stock_received: 'Приход',
	stock_written_off: 'Списание количества',
	stock_adjusted: 'Корректировка остатка',
}

export const getEquipmentEventLabel = (type: EquipmentEventType) => EQUIPMENT_EVENT_LABELS[type] ?? type

export interface IEquipmentEvent {
	id: string
	equipmentId: string
	eventType: EquipmentEventType
	operationId: string
	componentId: string | null
	oldValue: Record<string, unknown> | null
	newValue: Record<string, unknown> | null
	userId: string | null
	// ФИО актора резолвит бэкенд (SQL-джойн по user_id).
	userName: string
	comment: string
	createdAt: string
	// Явная связь операции и строк выдачи: событие открыло строку
	// (assignmentId — выдача или возврат на склад) и/или закрыло её
	// (closedAssignmentId — прежняя выдача). Лента истории соединяет строку и
	// событие по этим ссылкам, а не по близости моментов: момент выдачи из
	// формы и момент записи в журнал — разные факты.
	assignmentId: string | null
	closedAssignmentId: string | null
}

export interface IKitComposition {
	id: string
	kitId: string
	componentId: string
	startedAt: string
	endedAt: string | null
	startedBy: string | null
	endedBy: string | null
	reason: string
	actId: string | null
	// Подписи ссылок резолвит бэкенд (SQL-джойн).
	componentName: string
	startedByName: string
	endedByName: string
}

export interface IAssignEquipmentDTO {
	userId?: string | null
	holderName?: string | null
	// recipientName — снимок ФИО получателя для акта: выбранный сотрудник или
	// свободное ФИО внешнего. У формы он уже есть, поэтому уходит с запросом —
	// серверу не нужно резолвить имя отдельной выборкой.
	recipientName?: string | null
	// departmentId — отдел держателя (снимок на выдаче); для системного
	// держателя бэкенд подставит его отдел при отсутствии.
	departmentId?: string | null
	recipientDepartmentName?: string | null
	siteId?: string | null
	locationId?: string | null
	comment?: string
	force?: boolean
	skipAct?: boolean
	// assignedAt — момент выдачи (RFC3339), его отдаёт DateTimePicker; не
	// передан — сервер поставит текущее время. Будущее отклоняется (EQ017).
	assignedAt?: string
	// returnDueAt — ожидаемый срок возврата (RFC3339). Не передан — выдают
	// бессрочно. Раньше даты выдачи быть не может (EQ019).
	returnDueAt?: string | null
}

export interface IUnassignEquipmentDTO {
	siteId?: string | null
	locationId?: string | null
	comment?: string
}

// IAddDefectDTO — фиксация дефекта: описание неисправности (обязательно) и дата
// обнаружения (не передана — сервер поставит текущую; будущее отклоняется).
export interface IAddDefectDTO {
	description: string
	foundAt?: string
}

export interface IWriteOffEquipmentDTO {
	comment?: string
}

// ===== Количественный учёт =====

// Количество всегда строка с тремя знаками («12.500»): сервер хранит тысячные
// целым числом, чтобы не потерять точность на дробных расходниках.
export interface ICreateQuantityEquipmentDTO {
	typeId: string
	name: string
	vendor?: string
	model?: string
	specs?: Record<string, string>
	shop?: string | null
	orderNumber?: string | null
	siteId?: string | null
	locationId?: string | null
	quantity: string
	notes?: string
}

export interface IQuantityCreateResult {
	equipment: IEquipment
	// merged=true — новая карточка не создана, количество добавлено к
	// существующей; остальные поля новой формы проигнорированы сервером.
	merged: boolean
}

export interface IAddQuantityDTO {
	quantity: string
	reason?: string
}

export interface IWriteOffQuantityDTO {
	quantity: string
	// Причина обязательна: она заменяет проверку начальника области, которая
	// есть у физического списания дефектной единицы.
	reason: string
}

export interface IEquipmentStockMovement {
	id: string
	equipmentId: string
	// adjustment — установка остатка импортом (инвентаризация), не списание.
	movementType: 'income' | 'write_off' | 'adjustment'
	quantity: string
	quantityAfter: string
	reason: string
	createdBy: string | null
	userName: string
	createdAt: string
}

export interface IEquipmentStock {
	equipmentId: string
	quantity: string
	unit: EquipmentUnit
	movements: IEquipmentStockMovement[]
}

export interface ICompositionOpDTO {
	components: { componentId: string }[]
	reason?: string
	// Бизнес-дата установки (RFC3339); пусто — серверный момент операции.
	// От неё считается первый запуск периодических задач после установки.
	installedAt?: string
}

export interface IActPosition {
	equipmentId: string
	typeName: string
	name: string
	serialNumber: string | null
	inventoryNumber: string | null
}

export interface IEquipmentAct {
	id: string
	realmId: string
	number: string
	// status: 'formed' — docx сформирован и выдан пользователю, 'signed' —
	// подгружен скан/фото подписанного акта.
	status: EquipmentActStatus
	kitEquipmentId: string | null
	recipientUserId: string | null
	recipientName: string | null
	recipientDepartmentName: string | null
	siteId: string | null
	locationId: string | null
	locationName: string
	issuedBy: string | null
	issuedAt: string
	content: IActPosition[]
	comment: string
	signedFileName: string | null
	signedMimeType: string | null
	signedFileSize: number | null
	signedAt: string | null
	signedBy: string | null
	createdAt: string
}

export type EquipmentActStatus = 'formed' | 'signed'

export interface IEquipmentActDTO {
	kitEquipmentId?: string | null
	recipientUserId?: string | null
	recipientName?: string | null
	recipientDepartmentName?: string | null
	siteId?: string | null
	locationId?: string | null
	comment?: string
}

export interface IEquipmentActFilter {
	kitId?: string
	// equipmentId — акты единицы: где она комплект и где позиция состава.
	equipmentId?: string
	limit?: number
	offset?: number
}

export interface IEquipmentActList {
	data: IEquipmentAct[]
	total: number
}

// ===== Шаблоны комплектов =====

// IEquipmentKitTemplate — именованный набор типов оборудования, из которого
// собирают комплект («Стандартное рабочее место»). Позиция шаблона — именно ТИП:
// при применении шаблона слоты заполняются типами, а конкретные единицы
// выбираются со склада.
export interface IEquipmentKitTemplate {
	id: string
	realmId: string
	name: string
	description: string
	sortOrder: number
	items: IEquipmentKitTemplateItem[]
	createdAt: string
	updatedAt: string
}

export interface IEquipmentKitTemplateItem {
	id: string
	templateId: string
	typeId: string
	// typeName/typeKind резолвит сервер джойном, чтобы не тянуть справочник типов.
	typeName: string
	typeKind: EquipmentTypeKind
	sortOrder: number
}

export interface IEquipmentKitTemplateItemDTO {
	typeId: string
	sortOrder?: number
}

export interface IEquipmentKitTemplateDTO {
	id?: string
	name: string
	description?: string
	sortOrder?: number
	items: IEquipmentKitTemplateItemDTO[]
}

// ===== Импорт из файла =====

// Режим количества: 'income' прибавляет значение колонки к остатку, 'set'
// перезаписывает остаток (инвентаризация). По умолчанию — 'set'.
export type EquipmentImportQuantityMode = 'income' | 'set'

// IEquipmentImportRow — результат импорта одной строки файла. status: created —
// единица создана, failed — строка не прошла, причина в error.
export interface IEquipmentImportRow {
	// row — номер строки в файле, как в Excel (первая строка данных — 2).
	row: number
	name: string
	status: 'created' | 'failed'
	error: string
	// note — предупреждение: единица создана, но что-то пришлось поправить
	// (например, получатель не найден среди пользователей).
	note: string
	equipmentId: string | null
	inventoryNumber: string | null
	// holder — получатель из файла.
	holder: string
	// holderFound — получатель найден среди пользователей; false — записан
	// свободным значением.
	holderFound: boolean
	// quantityBefore/After — остаток количественной позиции до и после строки
	// импорта. Пустые у обычных единиц: у них нет остатка.
	quantityBefore?: string
	quantityAfter?: string
}

// IEquipmentBatchDTO — пакетное создание одинаковых единиц: поля обычной
// формы плюс серийные номера (по одному на единицу) или их количество.
export interface IEquipmentBatchDTO extends IEquipmentDTO {
	serials?: string[]
	count?: number
}

export interface IEquipmentBatchFailure {
	index: number
	serial: string
	error: string
}

// IEquipmentBatchResult — итог пакетного создания: созданные единицы
// (с присвоенными инвентарными номерами) и отказы по серийникам.
export interface IEquipmentBatchResult {
	created: IEquipment[]
	failed: IEquipmentBatchFailure[]
}

// IEquipmentImportResult — итог импорта: счётчики и отчёт по строкам.
export interface IEquipmentImportResult {
	total: number
	created: number
	failed: number
	rows: IEquipmentImportRow[]
}

// ===== Периодические задачи =====

import type { Priority } from '../../tasks/types/task'

// EquipmentPeriodicTaskBaseMode — от чего считать следующий запуск шаблона.
// plan — от планового срока (расписание + период), completion — от даты
// выполнения созданной заявки.
export type EquipmentPeriodicTaskBaseMode = 'plan' | 'completion'

// IEquipmentTypePeriodicTask — шаблон периодической задачи для типа оборудования.
export interface IEquipmentTypePeriodicTask {
	id: string
	realmId: string
	equipmentTypeId: string
	// Период задачи: годы/месяцы/дни (хотя бы один > 0).
	periodYears: number
	periodMonths: number
	periodDays: number
	title: string
	description: string
	priority: Priority
	categoryId: string
	siteId?: string
	// Автор шаблона — создатель заявок, от которого порождаются задачи.
	createdBy?: string
	// Резолвленные подписи.
	equipmentTypeName?: string
	categoryName?: string
	siteName?: string
	// База расчёта следующего запуска и создание заявки заранее.
	baseMode: EquipmentPeriodicTaskBaseMode
	createAheadDays: number
	// Автостарт при первой выдаче единицы типа.
	autoStartOnFirstAssign: boolean
	// Автостарт после установки единицы (ввод на месте, установка в устройство
	// или в комплект).
	autoStartOnInstall: boolean
	// Срок выполнения создаваемой заявки в днях от даты её создания; 0 — без срока.
	dueDays: number
	// Суммировать ли аванс со сроком: срок = плановая дата + dueDays.
	sumAheadAndDue: boolean
	// Включено ли правило.
	enabled: boolean
	createdAt: string
	updatedAt: string
}

export interface IEquipmentTypePeriodicTaskDTO {
	id?: string
	realmId?: string
	equipmentTypeId: string
	periodYears: number
	periodMonths: number
	periodDays: number
	title: string
	description: string
	priority: Priority
	categoryId: string
	siteId?: string
	baseMode: EquipmentPeriodicTaskBaseMode
	createAheadDays: number
	autoStartOnFirstAssign: boolean
	autoStartOnInstall: boolean
	dueDays: number
	sumAheadAndDue: boolean
	enabled: boolean
}

// IEquipmentPeriodicTaskInstanceStatus — статус экземпляра периодической задачи.
export type EquipmentPeriodicTaskInstanceStatus = 'pending' | 'created' | 'cancelled'

export type PeriodicStartSource = 'assign' | 'install' | 'manual'

export type PeriodicCancelReason = 'removal' | 'manual' | 'dedup'

export interface IEquipmentPeriodicTaskInstance {
	id: string
	realmId: string
	templateId: string
	equipmentId: string
	equipmentName?: string
	status: EquipmentPeriodicTaskInstanceStatus
	scheduledAt: string
	// Происхождение цепочки и причина отмены (для cancelled).
	startSource?: PeriodicStartSource
	cancelReason?: PeriodicCancelReason
	cancelledAt?: string
	nextScheduledAt?: string
	ticketId?: string
	ticketTitle?: string
	ticketNumber?: number
	createdAt?: string
	createdBy?: string
}

export interface IEquipmentPeriodicTaskInstanceFilter {
	realmId: string
	templateId?: string
	equipmentId?: string
	status?: EquipmentPeriodicTaskInstanceStatus
	limit?: number
	offset?: number
}

export interface IEquipmentPeriodicTaskInstanceList {
	data: IEquipmentPeriodicTaskInstance[]
	total: number
}

// IManualPeriodicTaskRunDTO — ручной запуск периодической задачи.
export interface IManualPeriodicTaskRunDTO {
	realmId: string
	templateId: string
	equipmentId: string
	shiftNext: boolean
}

// ===== Автоматические задачи после операций с оборудованием =====

// Операция/событие, после которого срабатывают правила.
export type EquipmentOperation =
	| 'assign'
	| 'unassign'
	| 'service_life_expiring'
	| 'return_due_expiring'
// Действие правила. Пока одно — создать заявку; CHECK в БД и enum на бэкенде
// оставляют место для новых действий без миграции контракта.
export type EquipmentOperationAction = 'create_ticket'

// Площадка заявки не настраивается: сервер всегда берёт её у единицы.
export interface IEquipmentOperationTask {
	id: string
	realmId: string
	name: string
	operation: EquipmentOperation
	action: EquipmentOperationAction
	title: string
	description: string
	categoryId: string
	// Пустой приоритет — приоритет из категории подставит TicketService.Create.
	priority: string
	daysBefore: number
	// Срок выполнения создаваемой заявки в днях от даты её создания; 0 — срок из категории.
	dueDays: number
	enabled: boolean
	createdAt: string
	updatedAt: string
	categoryName?: string
	groupName?: string
}

export interface IEquipmentOperationTaskDTO {
	id?: string
	realmId?: string
	name: string
	operation: EquipmentOperation
	action?: EquipmentOperationAction
	title?: string
	description?: string
	categoryId: string
	// Пустой — приоритет из категории.
	priority: string
	daysBefore?: number
	dueDays: number
	enabled: boolean
}
