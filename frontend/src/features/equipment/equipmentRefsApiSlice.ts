import type {
	IEquipmentKitTemplate,
	IEquipmentKitTemplateDTO,
	IEquipmentShop,
	IEquipmentType,
	IEquipmentTypeDTO,
} from './types/equipment'

import { apiSlice } from '@/app/apiSlice'
import { API } from '@/app/api'
import { notifyQueryResult } from './equipmentApiToast'

const equipmentRefsApiSlice = apiSlice.injectEndpoints({
	overrideExisting: false,
	endpoints: builder => ({
		getAllEquipmentTypes: builder.query<{ data: IEquipmentType[] }, void>({
			query: () => ({
				url: API.equipment.types,
				method: 'GET',
			}),
			providesTags: [{ type: 'EquipmentTypes', id: 'ALL' }],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		getAllEquipmentShops: builder.query<{ data: IEquipmentShop[] }, void>({
			query: () => ({
				url: API.equipment.shops,
				method: 'GET',
			}),
			providesTags: [{ type: 'EquipmentTypes', id: 'ALL' }],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		getEquipmentType: builder.query<IEquipmentType, string>({
			query: id => ({
				url: API.equipment.typeById(id),
				method: 'GET',
			}),
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		createEquipmentType: builder.mutation<IEquipmentType, IEquipmentTypeDTO>({
			query: body => ({
				url: API.equipment.types,
				method: 'POST',
				body,
			}),
			invalidatesTags: [{ type: 'EquipmentTypes', id: 'ALL' }],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		updateEquipmentType: builder.mutation<IEquipmentType, IEquipmentTypeDTO>({
			query: body => ({
				url: API.equipment.typeById(body.id!),
				method: 'PUT',
				body,
			}),
			invalidatesTags: [{ type: 'EquipmentTypes', id: 'ALL' }],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		deleteEquipmentType: builder.mutation<void, string>({
			query: id => ({
				url: API.equipment.typeById(id),
				method: 'DELETE',
			}),
			invalidatesTags: [{ type: 'EquipmentTypes', id: 'ALL' }],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		getAllEquipmentTemplates: builder.query<{ data: IEquipmentKitTemplate[] }, void>({
			query: () => ({
				url: API.equipment.templates,
				method: 'GET',
			}),
			providesTags: [{ type: 'EquipmentTemplates', id: 'ALL' }],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		getEquipmentTemplate: builder.query<{ data: IEquipmentKitTemplate }, string>({
			query: id => ({
				url: API.equipment.templateById(id),
				method: 'GET',
			}),
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		createEquipmentTemplate: builder.mutation<{ id: string; message: string }, IEquipmentKitTemplateDTO>({
			query: body => ({
				url: API.equipment.templates,
				method: 'POST',
				body,
			}),
			invalidatesTags: [{ type: 'EquipmentTemplates', id: 'ALL' }],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		updateEquipmentTemplate: builder.mutation<{ id: string; message: string }, IEquipmentKitTemplateDTO>({
			query: body => ({
				url: API.equipment.templateById(body.id!),
				method: 'PUT',
				body,
			}),
			invalidatesTags: [{ type: 'EquipmentTemplates', id: 'ALL' }],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		deleteEquipmentTemplate: builder.mutation<void, string>({
			query: id => ({
				url: API.equipment.templateById(id),
				method: 'DELETE',
			}),
			invalidatesTags: [{ type: 'EquipmentTemplates', id: 'ALL' }],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),
	}),
})

export const {
	useGetAllEquipmentTypesQuery,
	useGetAllEquipmentShopsQuery,
	useGetEquipmentTypeQuery,
	useCreateEquipmentTypeMutation,
	useUpdateEquipmentTypeMutation,
	useDeleteEquipmentTypeMutation,
	useGetAllEquipmentTemplatesQuery,
	useGetEquipmentTemplateQuery,
	useCreateEquipmentTemplateMutation,
	useUpdateEquipmentTemplateMutation,
	useDeleteEquipmentTemplateMutation,
} = equipmentRefsApiSlice
