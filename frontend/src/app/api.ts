export const API = {
	auth: {
		signIn: `auth/sign-in` as const,
		refresh: `auth/refresh` as const,
		signOut: `auth/sign-out` as const,
	},

	realms: {
		base: '/realms',
		byId: (id: string) => `/realms/${id}`,
		mattermost: (id: string) => `/realms/${id}/mattermost`,
		mattermostSync: (id: string) => `/realms/${id}/mattermost/sync`,
		mattermostRecipients: (id: string) => `/realms/${id}/mattermost/recipients`,
		mattermostMessage: (id: string) => `/realms/${id}/mattermost/message`,
		mattermostMessageStatus: (id: string, jobId: string) =>
			`/realms/${id}/mattermost/message/${jobId}`,
		priorityReminders: (id: string) => `/realms/${id}/notifications/priority-reminders`,
		overdueReminders: (id: string) => `/realms/${id}/notifications/overdue-reminders`,
		reminderSettings: (id: string) => `/realms/${id}/notifications/reminder-settings`,
		licenseTaskSettings: (id: string) => `/realms/${id}/notifications/license-task-settings`,
	},

	users: {
		base: '/users' as const,
		sync: '/users/sync' as const,
		access: '/users/access' as const,
		logins: '/users/logins' as const,
		available: '/users/by-realm' as const,
		capabilities: '/users/me/capabilities' as const,
	},
	roles: {
		base: '/roles' as const,
		stats: '/roles/all/stats' as const,
		permissions: (id: string) => `/roles/${id}/permissions` as const,
	},

	permissions: {
		base: '/permissions' as const,
		resources: '/permissions/resources' as const,
	},
	audit: '/audit' as const,
	activityLog: {
		base: '/activity-log' as const,
		byEntity: (entityId: string) => `/activity-log?entityId=${entityId}` as const,
		byParent: (parentId: string) => `/activity-log?parentId=${parentId}` as const,
	},
	statistics: {
		tickets: '/statistics/tickets' as const,
		ticketsList: '/statistics/tickets/list' as const,
		kpiTickets: '/statistics/kpi/tickets' as const,
	},

	categories: {
		base: '/categories' as const,
		byId: (id: string) => `/categories/${id}` as const,
		reorder: '/categories/reorder' as const,
	},
	categoryGroups: {
		base: '/category-groups' as const,
		byId: (id: string) => `/category-groups/${id}` as const,
	},
	categoryModifiers: {
		base: '/category-modifiers' as const,
		byId: (id: string) => `/category-modifiers/${id}` as const,
	},
	groups: {
		base: '/groups' as const,
		byId: (id: string) => `/groups/${id}` as const,
	},
	tickets: {
		base: '/tickets' as const,
		modifierPreview: '/tickets/modifier/preview' as const,
		byId: (id: string) => `/tickets/${id}` as const,
		take: (id: string) => `/tickets/${id}/take` as const,
		transfer: (id: string) => `/tickets/${id}/transfer` as const,
		duplicate: (id: string) => `/tickets/${id}/duplicate` as const,
		duplicates: (id: string) => `/tickets/${id}/duplicates` as const,
		unlinkDuplicate: (id: string) => `/tickets/${id}/unlink-duplicate` as const,
		dueDateRequests: (ticketId: string) => `/tickets/${ticketId}/due-date-requests` as const,
		dueDateRequestDecide: (ticketId: string, requestId: string) =>
			`/tickets/${ticketId}/due-date-requests/${requestId}/decide` as const,
	},
	favorites: {
		base: '/favorites' as const,
		byTicket: (id: string) => `/tickets/${id}/favorite` as const,
	},
	subtasks: {
		byTicket: (ticketId: string) => `/tickets/${ticketId}/subtasks` as const,
		byId: (ticketId: string, subtaskId: string) =>
			`/tickets/${ticketId}/subtasks/${subtaskId}` as const,
	},
	checklists: {
		base: '/checklists' as const,
		byId: (id: string) => `/checklists/${id}` as const,
		items: (id: string) => `/checklists/${id}/items` as const,
		apply: (id: string, ticketId: string) => `/checklists/${id}/apply/${ticketId}` as const,
	},
	attachments: {
		upload: (entityType: string, entityId: string) =>
			`/attachments/${entityType}/${entityId}` as const,
		content: (id: string) => `/attachments/content/${id}` as const,
	},
	search: '/search' as const,
	comments: {
		byTicket: (ticketId: string) => `/tickets/${ticketId}/comments` as const,
		delete: (ticketId: string, commentId: string) =>
			`/tickets/${ticketId}/comments/${commentId}` as const,
	},
	sites: {
		base: '/sites' as const,
		allLocations: '/sites/all-locations' as const,
		byId: (id: string) => `/sites/${id}` as const,
		archive: (id: string) => `/sites/${id}/archive` as const,
		locations: (id: string) => `/sites/${id}/locations` as const,
		locationById: (id: string, locationId: string) => `/sites/${id}/locations/${locationId}` as const,
		locationArchive: (id: string, locationId: string) => `/sites/${id}/locations/${locationId}/archive` as const,
	},
	equipment: {
		base: '/equipment' as const,
		byId: (id: string) => `/equipment/${id}` as const,
		children: (id: string) => `/equipment/${id}/children` as const,
		assign: (id: string) => `/equipment/${id}/assign` as const,
		unassign: (id: string) => `/equipment/${id}/unassign` as const,
		defect: (id: string) => `/equipment/${id}/defect` as const,
		writeOff: (id: string) => `/equipment/${id}/write-off` as const,
		quantity: '/equipment/quantity' as const,
		stock: (id: string) => `/equipment/${id}/stock` as const,
		stockAdd: (id: string) => `/equipment/${id}/stock/add` as const,
		stockWriteOff: (id: string) => `/equipment/${id}/stock/write-off` as const,
		assignments: (id: string) => `/equipment/${id}/assignments` as const,
		exportList: '/equipment/export' as const,
		events: (id: string) => `/equipment/${id}/events` as const,
		attachments: (id: string) => `/equipment/${id}/attachments` as const,
		attachmentById: (id: string, attId: string) => `/equipment/${id}/attachments/${attId}` as const,
		attachmentContent: (id: string) => `/equipment/attachments/content/${id}` as const,
		composition: (id: string) => `/equipment/${id}/composition` as const,
		compositionHistory: (id: string) => `/equipment/${id}/composition/history` as const,
		physicalCompositionAttach: (id: string) => `/equipment/${id}/composition/attach` as const,
		physicalCompositionDetach: (id: string) => `/equipment/${id}/composition/detach` as const,
		tree: '/equipment/tree' as const,
		stats: '/equipment/stats' as const,
		types: '/equipment/types' as const,
		typeById: (id: string) => `/equipment/types/${id}` as const,
		shops: '/equipment/shops' as const,
		import: '/equipment/import' as const,
		importTemplate: '/equipment/import/template' as const,
		templates: '/equipment/templates' as const,
		templateById: (id: string) => `/equipment/templates/${id}` as const,
		acts: '/equipment/acts' as const,
		actById: (id: string) => `/equipment/acts/${id}` as const,
		actDocument: (id: string) => `/equipment/acts/${id}/document` as const,
		actSigned: (id: string) => `/equipment/acts/${id}/signed` as const,
		periodicTasks: {
			base: '/equipment/periodic-tasks' as const,
			templates: '/equipment/periodic-tasks/templates' as const,
			templateById: (id: string) => `/equipment/periodic-tasks/templates/${id}` as const,
			instances: '/equipment/periodic-tasks/instances' as const,
			run: '/equipment/periodic-tasks/run' as const,
		},
		operationTasks: {
			base: '/equipment/operation-tasks' as const,
			byId: (id: string) => `/equipment/operation-tasks/${id}` as const,
		},
	},
	licenses: {
		base: '/licenses' as const,
		byId: (id: string) => `/licenses/${id}` as const,
		stats: '/licenses/stats' as const,
		hints: '/licenses/hints' as const,
		assignments: (id: string) => `/licenses/${id}/assignments` as const,
		assign: (id: string) => `/licenses/${id}/assign` as const,
		returnAssignment: (id: string, assignmentId: string) =>
			`/licenses/${id}/assignments/${assignmentId}/return` as const,
		renewalTasks: (id: string) => `/licenses/${id}/renewal-tasks` as const,
		renewalRun: (id: string) => `/licenses/${id}/renewal/run` as const,
		keyHistory: (id: string) => `/licenses/${id}/key-history` as const,
		transferAssignment: (id: string, assignmentId: string) =>
			`/licenses/${id}/assignments/${assignmentId}/transfer` as const,
	},
	notifications: {
		settings: '/notifications/settings',
		getSettings: '/notifications',
		deadlineReminders: '/notifications/deadline-reminders',
	},
	calendar: {
		base: '/calendar' as const,
	},
}
