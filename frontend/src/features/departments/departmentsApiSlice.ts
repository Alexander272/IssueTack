import { toast } from 'react-toastify'

import type { IBaseFetchError } from '@/app/types/error'
import type { IDepartment, IDepartmentDTO } from './types/department'
import { apiSlice } from '@/app/apiSlice'
import { API } from '@/app/api'

const onErrorToast = async (_arg: unknown, api: { queryFulfilled: Promise<unknown> }) => {
	try {
		await api.queryFulfilled
	} catch (error) {
		const fetchError = (error as IBaseFetchError).error
		toast.error(fetchError.data?.message, { autoClose: false })
	}
}

const departmentsApiSlice = apiSlice.injectEndpoints({
	overrideExisting: false,
	endpoints: builder => ({
		getAllDepartments: builder.query<{ data: IDepartment[] }, { siteId?: string } | void>({
			query: arg => ({
				url: API.departments.base,
				method: 'GET',
				params: arg?.siteId ? { siteId: arg.siteId } : undefined,
			}),
			providesTags: [{ type: 'Departments', id: 'ALL' }],
			onQueryStarted: onErrorToast,
		}),

		createDepartment: builder.mutation<{ data: string }, IDepartmentDTO>({
			query: body => ({
				url: API.departments.base,
				method: 'POST',
				body,
			}),
			invalidatesTags: [{ type: 'Departments', id: 'ALL' }],
			onQueryStarted: onErrorToast,
		}),

		updateDepartment: builder.mutation<{ message: string }, IDepartmentDTO>({
			query: body => ({
				url: API.departments.byId(body.id ?? ''),
				method: 'PUT',
				body,
			}),
			invalidatesTags: [{ type: 'Departments', id: 'ALL' }],
			onQueryStarted: onErrorToast,
		}),

		deleteDepartment: builder.mutation<void, string>({
			query: id => ({
				url: API.departments.byId(id),
				method: 'DELETE',
			}),
			invalidatesTags: [{ type: 'Departments', id: 'ALL' }],
			onQueryStarted: onErrorToast,
		}),
	}),
})

export const {
	useGetAllDepartmentsQuery,
	useCreateDepartmentMutation,
	useUpdateDepartmentMutation,
	useDeleteDepartmentMutation,
} = departmentsApiSlice
