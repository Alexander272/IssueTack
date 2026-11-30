import type {
	EquipmentOperation,
	IManualPeriodicTaskRunDTO,
	IEquipmentOperationTask,
	IEquipmentOperationTaskDTO,
	IEquipmentPeriodicTaskInstanceFilter,
	IEquipmentPeriodicTaskInstanceList,
	IEquipmentTypePeriodicTask,
	IEquipmentTypePeriodicTaskDTO,
} from './types/equipment'

import { apiSlice } from '@/app/apiSlice'
import { API } from '@/app/api'
import { notifyQueryResult } from './equipmentApiToast'

const equipmentTasksApiSlice = apiSlice.injectEndpoints({
	overrideExisting: false,
	endpoints: builder => ({
		// ===== Периодические задачи =====
		getPeriodicTaskTemplates: builder.query<
			{ data: IEquipmentTypePeriodicTask[] },
			{ realmId: string; equipmentTypeId?: string }
		>({
			query: ({ realmId, equipmentTypeId }) => ({
				url: API.equipment.periodicTasks.base,
				method: 'GET',
				params: { realmId, equipmentTypeId },
			}),
			providesTags: [{ type: 'EquipmentPeriodicTasks', id: 'ALL' }],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		getPeriodicTaskTemplate: builder.query<{ data: IEquipmentTypePeriodicTask }, string>({
			query: id => ({
				url: API.equipment.periodicTasks.templateById(id),
				method: 'GET',
			}),
			// Шаблон по id тоже помечается ALL: мутации инвалидируют только ALL, и без
			// этого тега кэш одиночного запроса не сбрасывался (диалог показывал старые
			// данные при повторном открытии).
			providesTags: (_result, _err, id) => [
				{ type: 'EquipmentPeriodicTasks', id: 'ALL' },
				{ type: 'EquipmentPeriodicTasks', id },
			],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		createPeriodicTaskTemplate: builder.mutation<IEquipmentTypePeriodicTask, IEquipmentTypePeriodicTaskDTO>({
			query: body => ({
				url: API.equipment.periodicTasks.templates,
				method: 'POST',
				body,
			}),
			invalidatesTags: [{ type: 'EquipmentPeriodicTasks', id: 'ALL' }],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled, 'Шаблон периодической задачи создан'),
		}),

		updatePeriodicTaskTemplate: builder.mutation<IEquipmentTypePeriodicTask, IEquipmentTypePeriodicTaskDTO>({
			query: body => ({
				url: API.equipment.periodicTasks.templateById(body.id!),
				method: 'PUT',
				body,
			}),
			invalidatesTags: [{ type: 'EquipmentPeriodicTasks', id: 'ALL' }],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled, 'Шаблон периодической задачи обновлён'),
		}),

		deletePeriodicTaskTemplate: builder.mutation<void, string>({
			query: id => ({
				url: API.equipment.periodicTasks.templateById(id),
				method: 'DELETE',
			}),
			invalidatesTags: [{ type: 'EquipmentPeriodicTasks', id: 'ALL' }],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled, 'Шаблон периодической задачи удалён'),
		}),

		getPeriodicTaskInstances: builder.query<
			IEquipmentPeriodicTaskInstanceList,
			IEquipmentPeriodicTaskInstanceFilter
		>({
			query: filter => ({
				url: API.equipment.periodicTasks.instances,
				method: 'GET',
				params: filter,
			}),
			providesTags: [{ type: 'EquipmentPeriodicTaskInstances', id: 'ALL' }],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		runPeriodicTask: builder.mutation<void, IManualPeriodicTaskRunDTO>({
			query: body => ({
				url: API.equipment.periodicTasks.run,
				method: 'POST',
				body,
			}),
			invalidatesTags: [{ type: 'EquipmentPeriodicTaskInstances', id: 'ALL' }],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled, 'Периодическая задача запущена'),
		}),

		// ===== Автоматические задачи после операций =====
		getOperationTasks: builder.query<
			{ data: IEquipmentOperationTask[] },
			{ realmId: string; operation?: EquipmentOperation }
		>({
			query: ({ realmId, operation }) => ({
				url: API.equipment.operationTasks.base,
				method: 'GET',
				params: { realmId, operation },
			}),
			providesTags: [{ type: 'EquipmentOperationTasks', id: 'ALL' }],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		getOperationTask: builder.query<{ data: IEquipmentOperationTask }, string>({
			query: id => ({
				url: API.equipment.operationTasks.byId(id),
				method: 'GET',
			}),
			providesTags: (_result, _err, id) => [
				{ type: 'EquipmentOperationTasks', id: 'ALL' },
				{ type: 'EquipmentOperationTasks', id },
			],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		createOperationTask: builder.mutation<{ data: IEquipmentOperationTask }, IEquipmentOperationTaskDTO>({
			query: body => ({
				url: API.equipment.operationTasks.base,
				method: 'POST',
				body,
			}),
			invalidatesTags: [{ type: 'EquipmentOperationTasks', id: 'ALL' }],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled, 'Правило создано'),
		}),

		updateOperationTask: builder.mutation<{ data: IEquipmentOperationTask }, IEquipmentOperationTaskDTO>({
			query: body => ({
				url: API.equipment.operationTasks.byId(body.id!),
				method: 'PUT',
				body,
			}),
			invalidatesTags: [{ type: 'EquipmentOperationTasks', id: 'ALL' }],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled, 'Правило обновлено'),
		}),

		deleteOperationTask: builder.mutation<void, string>({
			query: id => ({
				url: API.equipment.operationTasks.byId(id),
				method: 'DELETE',
			}),
			invalidatesTags: [{ type: 'EquipmentOperationTasks', id: 'ALL' }],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled, 'Правило удалено'),
		}),
	}),
})

export const {
	useGetPeriodicTaskTemplatesQuery,
	useGetPeriodicTaskTemplateQuery,
	useCreatePeriodicTaskTemplateMutation,
	useUpdatePeriodicTaskTemplateMutation,
	useDeletePeriodicTaskTemplateMutation,
	useGetPeriodicTaskInstancesQuery,
	useRunPeriodicTaskMutation,
	useGetOperationTasksQuery,
	useGetOperationTaskQuery,
	useCreateOperationTaskMutation,
	useUpdateOperationTaskMutation,
	useDeleteOperationTaskMutation,
} = equipmentTasksApiSlice
