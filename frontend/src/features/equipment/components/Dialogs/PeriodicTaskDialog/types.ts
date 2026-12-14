import type { IEquipmentTypePeriodicTaskDTO } from '../../../types/equipment'

export type PeriodicTaskDialogProps = {
	open: boolean
	onClose: () => void
	templateId: string | null
	// equipmentTypeId — префилл типа оборудования в режиме создания (открытие
	// из карточки единицы: шаблон создаётся под тип этой единицы).
	equipmentTypeId?: string
}

export const EMPTY_FORM: IEquipmentTypePeriodicTaskDTO = {
	realmId: '',
	equipmentTypeId: '',
	periodYears: 1,
	periodMonths: 0,
	periodDays: 0,
	title: '',
	description: '',
	priority: 'medium',
	categoryId: '',
	siteId: undefined,
	baseMode: 'plan',
	createAheadDays: 0,
	autoStartOnFirstAssign: false,
	autoStartOnInstall: false,
	dueDays: 0,
	sumAheadAndDue: false,
	enabled: true,
}

export const FIELD_LABEL_SX = { fontWeight: 600, mb: 0.5, display: 'block', color: '#374151' } as const

// Пресеты периода: типовые интервалы ТО. «Свой» показывает поля годы/месяцы/дни.
export type PeriodPresetValue = 'month' | 'quarter' | 'halfYear' | 'year'
export type PeriodPreset = PeriodPresetValue | 'custom'

export const PERIOD_PRESETS: {
	value: PeriodPresetValue
	label: string
	years: number
	months: number
	days: number
}[] = [
	{ value: 'month', label: 'Каждый месяц', years: 0, months: 1, days: 0 },
	{ value: 'quarter', label: 'Раз в квартал', years: 0, months: 3, days: 0 },
	{ value: 'halfYear', label: 'Раз в полгода', years: 0, months: 6, days: 0 },
	{ value: 'year', label: 'Раз в год', years: 1, months: 0, days: 0 },
]

// matchPreset определяет, какой пресет соответствует текущим значениям.
// Ноль/ноль/ноль и любые нестандартные комбинации — «свой» период.
export const matchPreset = (years: number, months: number, days: number): PeriodPreset => {
	const preset = PERIOD_PRESETS.find(p => p.years === years && p.months === months && p.days === days)
	return preset ? preset.value : 'custom'
}

// minPeriodDays — нижняя граница длины периода в днях (февраль — 28). Тот же
// расчёт, что на бэкенде: аванс должен быть меньше периода, иначе следующая
// заявка попадала бы в окно создания сразу после создания текущей.
export const minPeriodDays = (years: number, months: number, days: number) => years * 365 + months * 28 + days
