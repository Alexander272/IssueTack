import { toast } from 'react-toastify'

import type { IBaseFetchError } from '@/app/types/error'
import type { IUserData, IUserDataDTO, IUserCapabilities, IUserLogin } from './types/user'
import type { IUserDepartmentImportResult } from '@/features/departments/types/department'
import { API } from '@/app/api'
import { apiSlice, baseQueryWithReAuth } from '@/app/apiSlice'
import { saveAs } from '@/utils/saveAs'

export type MembershipFilter = 'all' | 'customers' | 'executors'

export const usersApiSlice = apiSlice.injectEndpoints({
	overrideExisting: false,
	endpoints: builder => ({
		getAllUsers: builder.query<{ data: IUserData[] }, void>({
			query: () => ({
				url: API.users.base,
				method: 'GET',
			}),
			providesTags: [{ type: 'Users', id: 'All' }],
			onQueryStarted: async (_arg, api) => {
				try {
					await api.queryFulfilled
				} catch (error) {
					const fetchError = (error as IBaseFetchError).error
					toast.error(fetchError.data?.message, { autoClose: false })
				}
			},
		}),
		getUserByAccess: builder.query<{ data: IUserData[] }, void>({
			query: () => ({
				url: `${API.users.access}`,
				method: 'GET',
			}),
			providesTags: [
				{ type: 'Users', id: 'All' },
				{ type: 'Users', id: 'access' },
			],
			onQueryStarted: async (_arg, api) => {
				try {
					await api.queryFulfilled
				} catch (error) {
					const fetchError = (error as IBaseFetchError).error
					toast.error(fetchError.data?.message, { autoClose: false })
				}
			},
		}),

		getAvailableUsers: builder.query<{ data: IUserData[] }, void>({
			query: () => ({
				url: API.users.available,
				method: 'GET',
			}),
			providesTags: [{ type: 'Users', id: 'available' }],
		}),

		getRealmUsers: builder.query<{ data: IUserData[] }, MembershipFilter | void>({
			query: membership => {
				const params = membership && membership !== 'all' ? { membership } : undefined
				return { url: API.users.available, method: 'GET', params }
			},
			providesTags: [{ type: 'Users', id: 'available' }],
		}),

		getCapabilities: builder.query<{ data: Record<string, IUserCapabilities> }, void>({
			query: () => ({
				url: API.users.capabilities,
				method: 'GET',
			}),
			providesTags: [{ type: 'Users', id: 'capabilities' }],
		}),

		getUserLogins: builder.query<{ data: IUserLogin[] }, string>({
			query: id => ({
				url: `${API.users.logins}/${id}`,
				method: 'GET',
			}),
		}),

		syncUsers: builder.mutation<null, { force?: boolean } | void>({
			query: arg => ({
				url: API.users.sync,
				method: 'POST',
				params: arg?.force ? { force: 1 } : undefined,
			}),
			invalidatesTags: [
				{ type: 'Users', id: 'All' },
				{ type: 'Users', id: 'available' },
			],
		}),

		// Назначение/сброс отдела пользователя (отдельный эндпоинт: отдел не часть
		// UpdateAccount, валидация площадки — на бэкенде).
		// Массовое назначение отдела пользователям; skipped — id пропущенных
		// (площадка пользователя не совпадает с площадкой отдела).
		// Импорт отделов из файла: отделы создаются при необходимости, сотрудники
		// назначаются; построчные причины пропуска — в skipped результата.
		importUserDepartments: builder.mutation<{ data: IUserDepartmentImportResult }, FormData>({
			query: body => ({
				url: API.users.departmentImport,
				method: 'POST',
				body,
			}),
			invalidatesTags: [
				{ type: 'Users', id: 'All' },
				{ type: 'Users', id: 'available' },
				{ type: 'Departments', id: 'ALL' },
			],
			onQueryStarted: async (_arg, api) => {
				try {
					await api.queryFulfilled
				} catch (error) {
					const fetchError = (error as IBaseFetchError).error
					toast.error(fetchError.data?.message, { autoClose: false })
				}
			},
		}),

		// Шаблон файла импорта отделов — csv с шапкой и примером; скачивание
		// запускается здесь же, в кэш уходит только null (как у лицензий).
		getUserDepartmentImportTemplate: builder.query<null, void>({
			queryFn: async (_arg, api, extraOptions) => {
				const res = await baseQueryWithReAuth(
					{
						url: API.users.departmentImportTemplate,
						responseHandler: (response: Response) => response.blob(),
						cache: 'no-cache',
					},
					api,
					extraOptions,
				)
				if (res.error) return { error: res.error }

				if (res.data instanceof Blob) {
					saveAs(res.data, 'departments-import-template.csv')
				}
				return { data: null }
			},
		}),

		setUsersDepartment: builder.mutation<
			{ data: { updated: number; skipped: string[] } },
			{ userIds: string[]; departmentId: string | null }
		>({
			query: body => ({
				url: `${API.users.base}/department`,
				method: 'PUT',
				body,
			}),
			invalidatesTags: [
				{ type: 'Users', id: 'All' },
				{ type: 'Users', id: 'available' },
			],
		}),

		setUserDepartment: builder.mutation<null, { id: string; departmentId: string | null }>({
			query: ({ id, departmentId }) => ({
				url: `${API.users.base}/${id}/department`,
				method: 'PUT',
				body: { departmentId },
			}),
			invalidatesTags: [
				{ type: 'Users', id: 'All' },
				{ type: 'Users', id: 'available' },
			],
		}),

		updateUser: builder.mutation<null, IUserDataDTO>({
			query: user => ({
				url: `${API.users.base}/${user.id}`,
				method: 'PUT',
				body: user,
			}),
			// Смена is_active влияет и на realm-селекты заказчика/исполнителя.
			invalidatesTags: [
				{ type: 'Users', id: 'All' },
				{ type: 'Users', id: 'available' },
			],
		}),
	}),
})

export const {
	useGetAllUsersQuery,
	useGetUserByAccessQuery,
	useGetUserLoginsQuery,
	useGetAvailableUsersQuery,
	useGetRealmUsersQuery,
	useGetCapabilitiesQuery,
	useSyncUsersMutation,
	useUpdateUserMutation,
	useSetUserDepartmentMutation,
	useSetUsersDepartmentMutation,
	useImportUserDepartmentsMutation,
	useLazyGetUserDepartmentImportTemplateQuery,
} = usersApiSlice
