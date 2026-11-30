import type {
	IAddDefectDTO,
	IAssignEquipmentDTO,
	IChangeStatusDTO,
	ICompositionOpDTO,
	IEquipment,
	IEquipmentAssignment,
	IEquipmentDTO,
	IEquipmentEvent,
	IEquipmentFilter,
	IEquipmentList,
	IEquipmentStats,
	IEquipmentTreeArgs,
	IEquipmentTreeList,
	IKitComposition,
	IUnassignEquipmentDTO,
	IWriteOffEquipmentDTO,
} from './types/equipment'

import { apiSlice } from '@/app/apiSlice'
import { API } from '@/app/api'
import { notifyQueryResult } from './equipmentApiToast'

const equipmentCoreApiSlice = apiSlice.injectEndpoints({
	overrideExisting: false,
	endpoints: builder => ({
		getAllEquipment: builder.query<IEquipmentList, IEquipmentFilter | void>({
			query: filter => ({
				url: API.equipment.base,
				method: 'GET',
				params: filter ?? undefined,
			}),
			providesTags: [{ type: 'Equipment', id: 'ALL' }],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		getEquipment: builder.query<{ data: IEquipment }, string>({
			query: id => ({
				url: API.equipment.byId(id),
				method: 'GET',
			}),
			providesTags: (_result, _err, id) => [{ type: 'Equipment', id }],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		getEquipmentStats: builder.query<{ data: IEquipmentStats }, void>({
			query: () => ({
				url: API.equipment.stats,
				method: 'GET',
			}),
			providesTags: [{ type: 'Equipment', id: 'ALL' }],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		getEquipmentTree: builder.query<IEquipmentTreeList, IEquipmentTreeArgs | void>({
			query: args => ({
				url: API.equipment.tree,
				method: 'GET',
				params: args ?? undefined,
			}),
			providesTags: [{ type: 'Equipment', id: 'ALL' }],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		getEquipmentChildren: builder.query<{ data: IEquipment[] }, string>({
			query: id => ({
				url: API.equipment.children(id),
				method: 'GET',
			}),
			// Список детей слушает и общий тег ALL: состав меняется не только самой
			// единицей, а апдейтом ребёнка (прикрепили/открепили составную часть),
			// поэтому без ALL раздел «Физический состав» оставался бы протухшим.
			providesTags: (_result, _err, id) => [
				{ type: 'Equipment', id: 'ALL' },
				{ type: 'Equipment', id: `children-${id}` },
			],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		createEquipment: builder.mutation<{ id: string; message: string }, IEquipmentDTO>({
			query: body => ({
				url: API.equipment.base,
				method: 'POST',
				body,
			}),
			invalidatesTags: [{ type: 'Equipment', id: 'ALL' }],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		updateEquipment: builder.mutation<{ id: string; message: string }, IEquipmentDTO>({
			query: body => ({
				url: API.equipment.byId(body.id!),
				method: 'PUT',
				body,
			}),
			invalidatesTags: (_result, _err, body) => [
				{ type: 'Equipment', id: 'ALL' },
				{ type: 'Equipment', id: body.id! },
			],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		deleteEquipment: builder.mutation<void, string>({
			query: id => ({
				url: API.equipment.byId(id),
				method: 'DELETE',
			}),
			invalidatesTags: [{ type: 'Equipment', id: 'ALL' }],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		assignEquipment: builder.mutation<{ id: string; message: string }, { id: string; body: IAssignEquipmentDTO }>({
			query: ({ id, body }) => ({
				url: API.equipment.assign(id),
				method: 'POST',
				body,
			}),
			// Выдача может сформировать акт (createAct), поэтому список актов тоже
			// устаревает: без этого тега новый акт появился бы на вкладке только
			// после перезагрузки страницы.
			invalidatesTags: (_result, _err, { id }) => [
				{ type: 'Equipment', id: 'ALL' },
				{ type: 'Equipment', id },
				{ type: 'EquipmentActs', id: 'ALL' },
			],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		unassignEquipment: builder.mutation<
			{ id: string; message: string },
			{ id: string; body: IUnassignEquipmentDTO }
		>({
			query: ({ id, body }) => ({
				url: API.equipment.unassign(id),
				method: 'POST',
				body,
			}),
			invalidatesTags: (_result, _err, { id }) => [
				{ type: 'Equipment', id: 'ALL' },
				{ type: 'Equipment', id },
			],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		changeEquipmentStatus: builder.mutation<IEquipment, { id: string; body: IChangeStatusDTO }>({
			query: ({ id, body }) => ({
				url: API.equipment.status(id),
				method: 'POST',
				body,
			}),
			invalidatesTags: (_result, _err, { id }) => [
				{ type: 'Equipment', id: 'ALL' },
				{ type: 'Equipment', id },
			],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		addEquipmentDefect: builder.mutation<IEquipment, { id: string; body: IAddDefectDTO }>({
			query: ({ id, body }) => ({
				url: API.equipment.defect(id),
				method: 'POST',
				body,
			}),
			invalidatesTags: (_result, _err, { id }) => [
				{ type: 'Equipment', id: 'ALL' },
				{ type: 'Equipment', id },
				{ type: 'Equipment', id: `events-${id}` },
			],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		writeOffEquipment: builder.mutation<IEquipment, { id: string; body: IWriteOffEquipmentDTO }>({
			query: ({ id, body }) => ({
				url: API.equipment.writeOff(id),
				method: 'POST',
				body,
			}),
			invalidatesTags: (_result, _err, { id }) => [
				{ type: 'Equipment', id: 'ALL' },
				{ type: 'Equipment', id },
				{ type: 'Equipment', id: `events-${id}` },
			],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		getEquipmentAssignments: builder.query<{ data: IEquipmentAssignment[] }, string>({
			query: id => ({
				url: API.equipment.assignments(id),
				method: 'GET',
			}),
			providesTags: (_result, _err, id) => [{ type: 'Equipment', id: `assignments-${id}` }],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		getEquipmentEvents: builder.query<{ data: IEquipmentEvent[] }, { id: string; limit?: number; offset?: number }>(
			{
				query: ({ id, ...params }) => ({
					url: API.equipment.events(id),
					method: 'GET',
					params,
				}),
				providesTags: (_result, _err, { id }) => [{ type: 'Equipment', id: `events-${id}` }],
				onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
			},
		),

		getEquipmentComposition: builder.query<{ data: IEquipment[] }, string>({
			query: id => ({
				url: API.equipment.composition(id),
				method: 'GET',
			}),
			providesTags: (_result, _err, id) => [{ type: 'Equipment', id: `composition-${id}` }],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		getEquipmentCompositionHistory: builder.query<{ data: IKitComposition[] }, string>({
			query: id => ({
				url: API.equipment.compositionHistory(id),
				method: 'GET',
			}),
			providesTags: (_result, _err, id) => [{ type: 'Equipment', id: `composition-history-${id}` }],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		addEquipmentComponents: builder.mutation<
			{ id: string; message: string },
			{ id: string; body: ICompositionOpDTO }
		>({
			query: ({ id, body }) => ({
				url: API.equipment.composition(id),
				method: 'POST',
				body,
			}),
			invalidatesTags: (_result, _err, { id }) => [
				{ type: 'Equipment', id: 'ALL' },
				{ type: 'Equipment', id },
				{ type: 'Equipment', id: `composition-${id}` },
				{ type: 'Equipment', id: `composition-history-${id}` },
			],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		removeEquipmentComponents: builder.mutation<
			{ id: string; message: string },
			{ id: string; body: ICompositionOpDTO }
		>({
			query: ({ id, body }) => ({
				url: API.equipment.composition(id),
				method: 'DELETE',
				body,
			}),
			invalidatesTags: (_result, _err, { id }) => [
				{ type: 'Equipment', id: 'ALL' },
				{ type: 'Equipment', id },
				{ type: 'Equipment', id: `composition-${id}` },
				{ type: 'Equipment', id: `composition-history-${id}` },
			],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		attachPhysicalComponents: builder.mutation<
			{ id: string; message: string },
			{ id: string; body: ICompositionOpDTO }
		>({
			query: ({ id, body }) => ({
				url: API.equipment.physicalCompositionAttach(id),
				method: 'POST',
				body,
			}),
			invalidatesTags: (_result, _err, { id }) => [
				{ type: 'Equipment', id: 'ALL' },
				{ type: 'Equipment', id },
				{ type: 'Equipment', id: `events-${id}` },
			],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		detachPhysicalComponents: builder.mutation<
			{ id: string; message: string },
			{ id: string; body: ICompositionOpDTO }
		>({
			query: ({ id, body }) => ({
				url: API.equipment.physicalCompositionDetach(id),
				method: 'POST',
				body,
			}),
			invalidatesTags: (_result, _err, { id }) => [
				{ type: 'Equipment', id: 'ALL' },
				{ type: 'Equipment', id },
				{ type: 'Equipment', id: `events-${id}` },
			],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),
	}),
})

export const {
	useGetAllEquipmentQuery,
	useGetEquipmentQuery,
	useGetEquipmentStatsQuery,
	useGetEquipmentTreeQuery,
	useGetEquipmentChildrenQuery,
	useCreateEquipmentMutation,
	useUpdateEquipmentMutation,
	useDeleteEquipmentMutation,
	useAssignEquipmentMutation,
	useUnassignEquipmentMutation,
	useChangeEquipmentStatusMutation,
	useAddEquipmentDefectMutation,
	useWriteOffEquipmentMutation,
	useGetEquipmentAssignmentsQuery,
	useGetEquipmentEventsQuery,
	useGetEquipmentCompositionQuery,
	useGetEquipmentCompositionHistoryQuery,
	useAddEquipmentComponentsMutation,
	useRemoveEquipmentComponentsMutation,
	useAttachPhysicalComponentsMutation,
	useDetachPhysicalComponentsMutation,
} = equipmentCoreApiSlice
