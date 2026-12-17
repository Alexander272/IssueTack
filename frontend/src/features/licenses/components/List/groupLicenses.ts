import type { ILicense } from '../../types/license'

export const NO_CATEGORY_GROUP_KEY = '__no_category__'
export const NO_CATEGORY_LABEL = 'Без категории'

export interface LicenseCategoryGroup {
	/** categoryId, для лицензий без категории — NO_CATEGORY_GROUP_KEY. */
	key: string
	label: string
	licenses: ILicense[]
}

/**
 * Режет уже отсортированный сервером список на группы по категориям в порядке
 * первого появления: сервер при groupBy=category отдаёт категории по имени
 * (без категории — последними), клиент порядок не пересортировывает.
 */
export const groupLicensesByCategory = (licenses: ILicense[]): LicenseCategoryGroup[] => {
	const groups: LicenseCategoryGroup[] = []
	const byKey = new Map<string, LicenseCategoryGroup>()
	for (const license of licenses) {
		const key = license.categoryId ?? NO_CATEGORY_GROUP_KEY
		let group = byKey.get(key)
		if (!group) {
			group = { key, label: license.categoryName || NO_CATEGORY_LABEL, licenses: [] }
			byKey.set(key, group)
			groups.push(group)
		}
		group.licenses.push(license)
	}
	return groups
}
