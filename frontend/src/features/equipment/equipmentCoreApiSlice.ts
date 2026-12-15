import type {
	IAddDefectDTO,
	IAssignEquipmentDTO,
	IEquipmentBatchDTO,
	IEquipmentBatchResult,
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

import { apiSlice, baseQueryWithReAuth } from '@/app/apiSlice'
import { API } from '@/app/api'
import { saveAs } from '@/utils/saveAs'
import { notifyQueryResult } from './equipmentApiToast'

import type { IAttachment } from '@/features/tasks/types/task'

// Blob-URL вложений оборудования (как подписанные акты): в Redux попадает
// только строка URL, сам Blob — по ссылке из этой карты.
const equipmentAttachmentUrls = new Map<string, string>()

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

		// Экспорт списка по текущему фильтру — бинарный XLSX (как акт):
		// queryFn скачивает файл сам, в кэш уходит только null.
		getEquipmentExport: builder.query<null, { filter: IEquipmentFilter; filename: string }>({
			queryFn: async ({ filter, filename }, api, extraOptions) => {
				const res = await baseQueryWithReAuth(
					{
						url: API.equipment.exportList,
						method: 'GET',
						params: filter,
						responseHandler: (response: Response) => response.blob(),
						cache: 'no-cache',
					},
					api,
					extraOptions,
				)
				if (res.error) return { error: res.error }

				if (res.data instanceof Blob) {
					saveAs(res.data, filename)
				}
				return { data: null }
			},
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

		// Пакетное создание одинаковых единиц (серийники со сканера или
		// количество): сервер создаёт каждую единицу обычным Create и
		// возвращает созданные с инвентарными номерами + отказы по серийникам.
		createEquipmentBatch: builder.mutation<{ data: IEquipmentBatchResult }, IEquipmentBatchDTO>({
			query: body => ({
				url: API.equipment.batch,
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

		getEquipmentAttachments: builder.query<{ data: IAttachment[] }, string>({
			query: id => ({
				url: API.equipment.attachments(id),
				method: 'GET',
			}),
			providesTags: (_result, _err, id) => [{ type: 'Equipment', id: `attachments-${id}` }],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		uploadEquipmentAttachment: builder.mutation<
			{ id: string; message: string },
			{ id: string; file: File }
		>({
			query: ({ id, file }) => {
				const formData = new FormData()
				formData.append('file', file)
				return {
					url: API.equipment.attachments(id),
					method: 'POST',
					body: formData,
				}
			},
			invalidatesTags: (_result, _err, { id }) => [
				{ type: 'Equipment', id: `attachments-${id}` },
			],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		deleteEquipmentAttachment: builder.mutation<void, { id: string; attId: string }>({
			query: ({ id, attId }) => ({
				url: API.equipment.attachmentById(id, attId),
				method: 'DELETE',
			}),
			invalidatesTags: (_result, _err, { id }) => [
				{ type: 'Equipment', id: `attachments-${id}` },
			],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		// Контент вложения — бинарный ответ с blob-URL (как подписанный акт):
		// скачивание/превью инициирует вызывающий компонент.
		getEquipmentAttachmentContent: builder.query<{ url: string; size: number }, string>({
			queryFn: async (id, api, extraOptions) => {
				const res = await baseQueryWithReAuth(
					{
						url: API.equipment.attachmentContent(id),
						responseHandler: (response: Response) => response.blob(),
					},
					api,
					extraOptions,
				)
				if (res.error) return { error: res.error }

				const blob = res.data as Blob
				const url = URL.createObjectURL(blob)
				const prev = equipmentAttachmentUrls.get(id)
				equipmentAttachmentUrls.set(id, url)
				if (prev) setTimeout(() => URL.revokeObjectURL(prev), 0)
				return { data: { url, size: blob.size } }
			},
			onCacheEntryAdded: async (id, { cacheEntryRemoved }) => {
				await cacheEntryRemoved
				const url = equipmentAttachmentUrls.get(id)
				if (url) URL.revokeObjectURL(url)
				equipmentAttachmentUrls.delete(id)
			},
		}),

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
	useCreateEquipmentBatchMutation,
	useUpdateEquipmentMutation,
	useDeleteEquipmentMutation,
	useAssignEquipmentMutation,
	useUnassignEquipmentMutation,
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
	useGetEquipmentAttachmentsQuery,
	useUploadEquipmentAttachmentMutation,
	useDeleteEquipmentAttachmentMutation,
	useLazyGetEquipmentAttachmentContentQuery,
	useLazyGetEquipmentExportQuery,
} = equipmentCoreApiSlice
