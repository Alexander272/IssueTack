// Отдел организации-заказчика внутри площадки (не путать с группами —
// зонами ответственности внутри ИТ-отдела). siteId=null — общий отдел.
export interface IDepartment {
	id: string
	siteId: string | null
	siteName: string
	name: string
	createdAt: string
	updatedAt: string
}

export interface IDepartmentDTO {
	id?: string | null
	siteId: string | null
	name: string
}
