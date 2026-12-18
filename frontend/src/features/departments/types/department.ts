// Отдел организации-заказчика внутри площадки (не путать с группами —
// зонами ответственности внутри ИТ-отдела). siteId=null — общий отдел.
export interface IDepartment {
	id: string
	siteId: string | null
	siteName: string
	name: string
	/** Сокращение («ОП»): отделы в файлах и поиске пишут и так, и так. */
	abbreviation: string
	createdAt: string
	updatedAt: string
}

export interface IDepartmentDTO {
	id?: string | null
	siteId: string | null
	name: string
	abbreviation?: string
}

export interface IUserDepartmentSkipRow {
	row: number
	reason: string
}

export interface IUserDepartmentImportResult {
	assigned: number
	createdDepartments: number
	skipped: IUserDepartmentSkipRow[]
}
