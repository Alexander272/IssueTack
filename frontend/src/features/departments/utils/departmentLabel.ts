import type { IDepartment } from '../types/department'

type Labelable = Pick<IDepartment, 'name' | 'abbreviation' | 'siteName'>

// departmentLabel — подпись отдела в селектах: «Отдел продаж (ОП) — Главный офис».
export const departmentLabel = (department: Labelable) =>
	`${department.name}${department.abbreviation ? ` (${department.abbreviation})` : ''}${
		department.siteName ? ` — ${department.siteName}` : ''
	}`
