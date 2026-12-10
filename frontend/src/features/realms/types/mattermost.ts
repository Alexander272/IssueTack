export interface IRealmMattermost {
	realmId: string
	botToken: string
	botUserId: string
	channelId: string
	webhookSecret: string
	isActive: boolean
	createdAt: string
	updatedAt: string
}

export interface IRealmMattermostDTO {
	botToken: string
	channelId: string
}

export interface IMattermostSyncResult {
	created: number
	linked: number
	failed: number
	deactivated: number
	reactivated: number
}

export interface IMattermostRecipient {
	id: string
	name: string
	username: string
}

export interface IMattermostBroadcastFailure {
	userId: string
	name: string
	reason: string
}

export type IMattermostBroadcastStatus = 'running' | 'done'

// IMattermostBroadcastJob — фоновая рассылка: пока status === 'running',
// интерфейс опрашивает прогресс, после 'done' показывает итоговый отчёт.
export interface IMattermostBroadcastJob {
	id: string
	status: IMattermostBroadcastStatus
	total: number
	processed: number
	sent: number
	failed: number
	failures: IMattermostBroadcastFailure[]
	startedAt: string
	finishedAt?: string
}

export interface IMattermostBroadcastDTO {
	text: string
	all: boolean
	recipients: string[]
	files: File[]
}
