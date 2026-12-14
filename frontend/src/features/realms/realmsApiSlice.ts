import { toast } from 'react-toastify'

import type { IBaseFetchError } from '@/app/types/error'
import type { IRealm, IRealmDTO } from './types/realm'
import type {
	IRealmMattermost,
	IMattermostSyncResult,
	IRealmMattermostDTO,
	IMattermostRecipient,
	IMattermostBroadcastJob,
	IMattermostBroadcastDTO,
} from './types/mattermost'
import type {
	IPriorityReminderSetting,
	IPriorityReminderSettingsDTO,
	IOverdueReminderSetting,
	IOverdueReminderSettingsDTO,
	IReminderSettingsDTO,
} from './types/priorityReminders'
import type {
	ILicenseTaskSettings,
	ILicenseTaskSettingsDTO,
} from '@/features/licenses/types/license'
import { apiSlice } from '@/app/apiSlice'
import { API } from '@/app/api'

const realmsApiSlice = apiSlice.injectEndpoints({
	overrideExisting: false,
	endpoints: builder => ({
		getAllRealms: builder.query<{ data: IRealm[] }, void>({
			query: () => ({
				url: API.realms.base,
				method: 'GET',
			}),
			onQueryStarted: async (_arg, api) => {
				try {
					await api.queryFulfilled
				} catch (error) {
					const fetchError = (error as IBaseFetchError).error
					toast.error(fetchError.data?.message, { autoClose: false })
				}
			},
			providesTags: [{ type: 'Realms', id: 'ALL' }],
		}),

		getRealm: builder.query<IRealm, string>({
			query: id => ({
				url: API.realms.byId(id),
				method: 'GET',
			}),
			onQueryStarted: async (_arg, api) => {
				try {
					await api.queryFulfilled
				} catch (error) {
					const fetchError = (error as IBaseFetchError).error
					toast.error(fetchError.data?.message, { autoClose: false })
				}
			},
		}),

		createRealm: builder.mutation<IRealm, Omit<IRealmDTO, 'id'>>({
			query: body => ({
				url: API.realms.base,
				method: 'POST',
				body,
			}),
			invalidatesTags: [{ type: 'Realms', id: 'ALL' }],
		}),

		updateRealm: builder.mutation<IRealm, IRealmDTO>({
			query: body => ({
				url: API.realms.byId(body.id),
				method: 'PUT',
				body,
			}),
			invalidatesTags: [{ type: 'Realms', id: 'ALL' }],
		}),

		deleteRealm: builder.mutation<void, string>({
			query: id => ({
				url: API.realms.byId(id),
				method: 'DELETE',
			}),
			invalidatesTags: [{ type: 'Realms', id: 'ALL' }],
		}),

		getMattermostSettings: builder.query<{ data: IRealmMattermost }, string>({
			query: realmId => ({
				url: API.realms.mattermost(realmId),
				method: 'GET',
			}),
			onQueryStarted: async (_arg, api) => {
				try {
					await api.queryFulfilled
				} catch (error) {
					const fetchError = error as IBaseFetchError
					if (fetchError.error?.status !== 404) {
						toast.error(fetchError.error.data?.message, { autoClose: false })
					}
				}
			},
			providesTags: [{ type: 'Mattermost', id: 'ALL' }],
		}),

		saveMattermostSettings: builder.mutation<void, { realmId: string; dto: IRealmMattermostDTO }>({
			query: ({ realmId, dto }) => ({
				url: API.realms.mattermost(realmId),
				method: 'PUT',
				body: dto,
			}),
			invalidatesTags: [{ type: 'Mattermost', id: 'ALL' }],
		}),

		deleteMattermostSettings: builder.mutation<void, string>({
			query: realmId => ({
				url: API.realms.mattermost(realmId),
				method: 'DELETE',
			}),
			invalidatesTags: [{ type: 'Mattermost', id: 'ALL' }],
		}),

		syncMattermostUsers: builder.mutation<{ data: IMattermostSyncResult }, string>({
			query: realmId => ({
				url: API.realms.mattermostSync(realmId),
				method: 'POST',
			}),
			invalidatesTags: [
				{ type: 'Mattermost', id: 'ALL' },
				{ type: 'Users', id: 'All' },
				{ type: 'Users', id: 'available' },
			],
		}),

		getMattermostRecipients: builder.query<{ data: IMattermostRecipient[] }, string>({
			query: realmId => ({
				url: API.realms.mattermostRecipients(realmId),
				method: 'GET',
			}),
		}),

		sendMattermostMessage: builder.mutation<
			{ data: IMattermostBroadcastJob },
			{ realmId: string; dto: IMattermostBroadcastDTO }
		>({
			query: ({ realmId, dto }) => {
				const formData = new FormData()
				formData.append('text', dto.text)
				formData.append('all', String(dto.all))
				dto.recipients.forEach(id => formData.append('recipients', id))
				dto.files.forEach(file => formData.append('files', file))
				return {
					url: API.realms.mattermostMessage(realmId),
					method: 'POST',
					body: formData,
				}
			},
		}),

		// Прогресс фоновой рассылки: интерфейс опрашивает задачу, пока она не
		// завершится (pollingInterval передаёт компонент).
		getMattermostMessage: builder.query<
			{ data: IMattermostBroadcastJob },
			{ realmId: string; jobId: string }
		>({
			query: ({ realmId, jobId }) => ({
				url: API.realms.mattermostMessageStatus(realmId, jobId),
				method: 'GET',
			}),
		}),

		getPriorityReminderSettings: builder.query<{ data: IPriorityReminderSetting[] }, string>({
			query: realmId => ({
				url: API.realms.priorityReminders(realmId),
				method: 'GET',
			}),
			providesTags: [{ type: 'Realms', id: 'ALL' }],
		}),

		savePriorityReminderSettings: builder.mutation<
			{ data: IPriorityReminderSetting[] },
			{ realmId: string; dto: IPriorityReminderSettingsDTO }
		>({
			query: ({ realmId, dto }) => ({
				url: API.realms.priorityReminders(realmId),
				method: 'PUT',
				body: dto,
			}),
			invalidatesTags: [{ type: 'Realms', id: 'ALL' }],
		}),

		getOverdueReminderSettings: builder.query<{ data: IOverdueReminderSetting[] }, string>({
			query: realmId => ({
				url: API.realms.overdueReminders(realmId),
				method: 'GET',
			}),
			providesTags: [{ type: 'Realms', id: 'ALL' }],
		}),

		saveOverdueReminderSettings: builder.mutation<
			{ data: IOverdueReminderSetting[] },
			{ realmId: string; dto: IOverdueReminderSettingsDTO }
		>({
			query: ({ realmId, dto }) => ({
				url: API.realms.overdueReminders(realmId),
				method: 'PUT',
				body: dto,
			}),
			invalidatesTags: [{ type: 'Realms', id: 'ALL' }],
		}),

		getReminderSettings: builder.query<{ data: IReminderSettingsDTO }, string>({
			query: realmId => ({
				url: API.realms.reminderSettings(realmId),
				method: 'GET',
			}),
			providesTags: [{ type: 'Realms', id: 'ALL' }],
		}),

		saveReminderSettings: builder.mutation<
			{ data: IReminderSettingsDTO },
			{ realmId: string; dto: IReminderSettingsDTO }
		>({
			query: ({ realmId, dto }) => ({
				url: API.realms.reminderSettings(realmId),
				method: 'PUT',
				body: dto,
			}),
			onQueryStarted: async (_arg, api) => {
				try {
					await api.queryFulfilled
				} catch (error) {
					const fetchError = (error as IBaseFetchError).error
					toast.error(fetchError.data?.message, { autoClose: false })
				}
			},
			invalidatesTags: [{ type: 'Realms', id: 'ALL' }],
		}),

		getLicenseTaskSettings: builder.query<{ data: ILicenseTaskSettings }, string>({
			query: realmId => ({
				url: API.realms.licenseTaskSettings(realmId),
				method: 'GET',
			}),
			providesTags: [{ type: 'Realms', id: 'ALL' }],
		}),

		saveLicenseTaskSettings: builder.mutation<
			{ data: ILicenseTaskSettings },
			{ realmId: string; dto: ILicenseTaskSettingsDTO }
		>({
			query: ({ realmId, dto }) => ({
				url: API.realms.licenseTaskSettings(realmId),
				method: 'PUT',
				body: dto,
			}),
			onQueryStarted: async (_arg, api) => {
				try {
					await api.queryFulfilled
				} catch (error) {
					const fetchError = (error as IBaseFetchError).error
					toast.error(fetchError.data?.message, { autoClose: false })
				}
			},
			invalidatesTags: [{ type: 'Realms', id: 'ALL' }],
		}),
	}),
})

export const {
	useGetAllRealmsQuery,
	useGetRealmQuery,
	useCreateRealmMutation,
	useUpdateRealmMutation,
	useDeleteRealmMutation,
	useGetMattermostSettingsQuery,
	useSaveMattermostSettingsMutation,
	useDeleteMattermostSettingsMutation,
	useSyncMattermostUsersMutation,
	useGetMattermostRecipientsQuery,
	useSendMattermostMessageMutation,
	useGetMattermostMessageQuery,
	useLazyGetMattermostMessageQuery,
	useGetPriorityReminderSettingsQuery,
	useSavePriorityReminderSettingsMutation,
	useGetOverdueReminderSettingsQuery,
	useSaveOverdueReminderSettingsMutation,
	useGetReminderSettingsQuery,
	useSaveReminderSettingsMutation,
	useGetLicenseTaskSettingsQuery,
	useSaveLicenseTaskSettingsMutation,
} = realmsApiSlice
