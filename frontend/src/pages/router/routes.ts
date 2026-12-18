export const AppRoutes = Object.freeze({
	Home: '/' as const,
	Auth: '/auth' as const,

	Tasks: '/tasks' as const,
	TaskDetail: '/tasks/:id' as const,
	Favorites: '/favorites' as const,
	Statistics: '/statistics' as const,
	Groups: '/groups' as const,
	Sites: '/sites' as const,
	Departments: '/departments' as const,
	Equipment: '/equipment' as const,
	EquipmentDetail: '/equipment/:id' as const,
	EquipmentSettings: '/equipment/settings' as const,
	Licenses: '/licenses' as const,
	LicenseDetail: '/licenses/:id' as const,
	LicensesSettings: '/licenses/settings' as const,
	Categories: '/categories' as const,
	NotificationSettings: '/settings/notifications' as const,

	Accesses: '/accesses' as const,
	Realms: '/accesses/realms' as const,
	UserAccess: '/accesses/user' as const,
	RoleAccess: '/accesses/roles' as const,
	Permissions: '/accesses/permissions' as const
})
