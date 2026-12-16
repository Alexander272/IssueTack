import type { IUserData } from '@/features/user/types/user'
import type { ILicenseCategoryAccess } from '../../../types/license'

export type SubjectType = ILicenseCategoryAccess['subjectType']
export type AccessLevel = 'read' | 'write'

export interface GrantDraft {
	categoryId: string
	subjectType: SubjectType
	subjectId: string
	level: AccessLevel
}

export const emptyDraft = (categoryId = ''): GrantDraft => ({
	categoryId,
	subjectType: 'group',
	subjectId: '',
	level: 'write',
})

export const userLabel = (u: IUserData) => {
	const name = [u.lastName, u.firstName].filter(Boolean).join(' ').trim()
	if (name && u.username) return `${name} (${u.username})`
	return name || u.username || u.id
}
