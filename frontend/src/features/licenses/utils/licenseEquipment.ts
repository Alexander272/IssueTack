import type { IEquipment, IEquipmentType } from '@/features/equipment/types/equipment'

/**
 * Оборудование для лицензионных селектов (выдача/перенос): только единицы
 * типов, явно включённых флагом showInLicenseList. Лицензии ставятся на
 * единицы лишь немногих типов, поэтому дефолт обратный: всё скрыто, пока
 * тип не включили в настройках оборудования. Флаг действует только здесь —
 * реестр оборудования он не трогает.
 *
 * types === undefined (справочник ещё не загружен) — пустой список: до
 * загрузки показывать нечего, а не всё подряд. Комплекты (typeId === null)
 * не относятся ни к одному типу и остаются доступны, как раньше.
 */
export const filterUnitsForLicenseList = <T extends Pick<IEquipment, 'typeId'>>(
	units: T[],
	types: Pick<IEquipmentType, 'id' | 'showInLicenseList'>[] | undefined,
): T[] => {
	if (!types) return []
	const visibleTypeIds = new Set(types.filter(t => t.showInLicenseList === true).map(t => t.id))
	return units.filter(unit => !unit.typeId || visibleTypeIds.has(unit.typeId))
}
