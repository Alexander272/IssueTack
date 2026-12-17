import type {
	IAssignLicenseDTO,
	ILicense,
	ILicenseAssignment,
	ILicenseCategory,
	ILicenseCategoryAccess,
	ILicenseCategoryAccessDTO,
	ILicenseDTO,
	ILicenseFilter,
	ILicenseHints,
	ILicenseHolders,
	ILicenseImportResult,
	ILicenseKeyHistory,
	ILinkLicenseHolderDTO,
	ISplitLicenseAssignmentDTO,
	ILicenseList,
	ILicenseRenewalTask,
	ILicenseStats,
	IReturnLicenseDTO,
	ITransferLicenseDTO,
} from './types/license'

import { apiSlice, baseQueryWithReAuth } from '@/app/apiSlice'
import { API } from '@/app/api'
import { saveAs } from '@/utils/saveAs'
import { notifyQueryResult } from './licensesApiToast'
import type { IAttachment } from '@/features/tasks/types/task'

const licenseAttachmentUrls = new Map<string, string>()

const licensesApiSlice = apiSlice.injectEndpoints({
	overrideExisting: false,
	endpoints: builder => ({
		getLicenses: builder.query<ILicenseList, ILicenseFilter | void>({
			query: filter => ({
				url: API.licenses.base,
				method: 'GET',
				params: filter ?? undefined,
			}),
			providesTags: [{ type: 'Licenses', id: 'ALL' }],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		getLicense: builder.query<{ data: ILicense }, string>({
			query: id => ({
				url: API.licenses.byId(id),
				method: 'GET',
			}),
			providesTags: (_result, _err, id) => [{ type: 'Licenses', id }],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		getLicenseHints: builder.query<{ data: ILicenseHints }, void>({
			query: () => ({
				url: API.licenses.hints,
				method: 'GET',
			}),
			providesTags: [{ type: 'Licenses', id: 'ALL' }],
		}),

		// Держатели с открытыми выдачами лицензий — опции фильтров «Сотрудник» и
		// «Устройство» (distinct на бэкенде со скоупом категорий актора, не все
		// пользователи/единицы подряд).
		getLicenseHolders: builder.query<{ data: ILicenseHolders }, void>({
			query: () => ({
				url: API.licenses.holders,
				method: 'GET',
			}),
			providesTags: [{ type: 'Licenses', id: 'ALL' }],
		}),

		// Справочник категорий: список нужен форме/фильтру всем с license:read,
		// мутации — только начальнику реалма (проверяет сервис).
		getLicenseCategories: builder.query<{ data: ILicenseCategory[] }, void>({
			query: () => ({
				url: API.licenses.categories,
				method: 'GET',
			}),
			providesTags: [{ type: 'Licenses', id: 'categories' }],
		}),

		createLicenseCategory: builder.mutation<{ data: ILicenseCategory }, { name: string }>({
			query: body => ({
				url: API.licenses.categories,
				method: 'POST',
				body,
			}),
			invalidatesTags: [
				{ type: 'Licenses', id: 'categories' },
				{ type: 'Licenses', id: 'ALL' },
			],
		}),

		updateLicenseCategory: builder.mutation<{ data: ILicenseCategory }, { id: string; name: string }>({
			query: ({ id, name }) => ({
				url: API.licenses.categoryById(id),
				method: 'PUT',
				body: { name },
			}),
			invalidatesTags: [
				{ type: 'Licenses', id: 'categories' },
				{ type: 'Licenses', id: 'ALL' },
			],
		}),

		deleteLicenseCategory: builder.mutation<void, string>({
			query: id => ({
				url: API.licenses.categoryById(id),
				method: 'DELETE',
			}),
			invalidatesTags: [
				{ type: 'Licenses', id: 'categories' },
				{ type: 'Licenses', id: 'ALL' },
			],
		}),

		// Гранты доступа к категориям: список грантов реалма (справочник для
		// настроек секции). Категория без грантов видна всем с license:read.
		getLicenseCategoryAccess: builder.query<{ data: ILicenseCategoryAccess[] }, void>({
			query: () => ({
				url: API.licenses.categoryAccess,
				method: 'GET',
			}),
			providesTags: [{ type: 'Licenses', id: 'categoryAccess' }],
		}),

		// Upsert гранта по (категория, subjectType, subjectId).
		setLicenseCategoryAccess: builder.mutation<{ data: ILicenseCategoryAccess }, ILicenseCategoryAccessDTO>({
			query: body => ({
				url: API.licenses.categoryAccess,
				method: 'POST',
				body,
			}),
			invalidatesTags: [
				{ type: 'Licenses', id: 'categoryAccess' },
				{ type: 'Licenses', id: 'ALL' },
			],
		}),

		deleteLicenseCategoryAccess: builder.mutation<void, string>({
			query: id => ({
				url: API.licenses.categoryAccessById(id),
				method: 'DELETE',
			}),
			invalidatesTags: [
				{ type: 'Licenses', id: 'categoryAccess' },
				{ type: 'Licenses', id: 'ALL' },
			],
		}),

		// Фасетные счётчики: аргумент — фильтр без самого фасета (search/siteId/vendor),
		// пустой объект — глобальные счётчики реалма (пустой реестр).
		getLicenseStats: builder.query<{ data: ILicenseStats }, ILicenseFilter | void>({
			query: filter => ({
				url: API.licenses.stats,
				method: 'GET',
				params: filter ?? undefined,
			}),
			providesTags: [{ type: 'Licenses', id: 'ALL' }],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		createLicense: builder.mutation<{ id: string; message: string }, ILicenseDTO>({
			query: body => ({
				url: API.licenses.base,
				method: 'POST',
				body,
			}),
			invalidatesTags: [{ type: 'Licenses', id: 'ALL' }],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		updateLicense: builder.mutation<{ id: string; message: string }, ILicenseDTO>({
			query: body => ({
				url: API.licenses.byId(body.id!),
				method: 'PUT',
				body,
			}),
			invalidatesTags: (_result, _err, body) => [
				{ type: 'Licenses', id: 'ALL' },
				{ type: 'Licenses', id: body.id! },
				// Ключ мог смениться при продлении — история ключей устарела.
				{ type: 'Licenses', id: `key-history-${body.id!}` },
			],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		deleteLicense: builder.mutation<void, string>({
			query: id => ({
				url: API.licenses.byId(id),
				method: 'DELETE',
			}),
			invalidatesTags: [{ type: 'Licenses', id: 'ALL' }],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		getLicenseAssignments: builder.query<{ data: ILicenseAssignment[] }, string>({
			query: id => ({
				url: API.licenses.assignments(id),
				method: 'GET',
			}),
			providesTags: (_result, _err, id) => [{ type: 'Licenses', id: `assignments-${id}` }],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		assignLicense: builder.mutation<
			{ data: ILicenseAssignment[] },
			{ id: string; body: IAssignLicenseDTO }
		>({
			query: ({ id, body }) => ({
				url: API.licenses.assign(id),
				method: 'POST',
				body,
			}),
			invalidatesTags: (_result, _err, { id }) => [
				{ type: 'Licenses', id: 'ALL' },
				{ type: 'Licenses', id },
				{ type: 'Licenses', id: `assignments-${id}` },
			],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		returnLicenseAssignment: builder.mutation<
			{ id: string; message: string },
			{ id: string; assignmentId: string; body: IReturnLicenseDTO }
		>({
			query: ({ id, assignmentId, body }) => ({
				url: API.licenses.returnAssignment(id, assignmentId),
				method: 'POST',
				body,
			}),
			invalidatesTags: (_result, _err, { id }) => [
				{ type: 'Licenses', id: 'ALL' },
				{ type: 'Licenses', id },
				{ type: 'Licenses', id: `assignments-${id}` },
			],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		transferLicenseAssignment: builder.mutation<
			{ data: ILicenseAssignment },
			{ id: string; assignmentId: string; body: ITransferLicenseDTO }
		>({
			query: ({ id, assignmentId, body }) => ({
				url: API.licenses.transferAssignment(id, assignmentId),
				method: 'POST',
				body,
			}),
			invalidatesTags: (_result, _err, { id }) => [
				{ type: 'Licenses', id: 'ALL' },
				{ type: 'Licenses', id },
				{ type: 'Licenses', id: `assignments-${id}` },
			],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		getLicenseKeyHistory: builder.query<{ data: ILicenseKeyHistory[] }, string>({
			query: id => ({
				url: API.licenses.keyHistory(id),
				method: 'GET',
			}),
			providesTags: (_result, _err, id) => [{ type: 'Licenses', id: `key-history-${id}` }],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		// Импорт лицензий из файла (xlsx/csv): только создание, отчёт по строкам
		// возвращается с ответом. Список и счётчики шапки обновляются инвалидацией.
		importLicenses: builder.mutation<{ data: ILicenseImportResult; total: number }, File>({
			query: file => {
				const formData = new FormData()
				formData.append('file', file)
				return {
					url: API.licenses.import,
					method: 'POST',
					body: formData,
				}
			},
			invalidatesTags: [{ type: 'Licenses', id: 'ALL' }],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		// Шаблон файла импорта — csv с шапкой и примером строки; скачивание
		// запускается здесь же, в кэш уходит только null.
		getLicenseImportTemplate: builder.query<null, void>({
			queryFn: async (_arg, api, extraOptions) => {
				const res = await baseQueryWithReAuth(
					{
						url: API.licenses.importTemplate,
						responseHandler: (response: Response) => response.blob(),
						cache: 'no-cache',
					},
					api,
					extraOptions,
				)
				if (res.error) return { error: res.error }

				if (res.data instanceof Blob) {
					saveAs(res.data, 'licenses-import-template.csv')
				}
				return { data: null }
			},
		}),

		getLicenseRenewalTasks: builder.query<{ data: ILicenseRenewalTask[] }, string>({
			query: id => ({
				url: API.licenses.renewalTasks(id),
				method: 'GET',
			}),
			providesTags: (_result, _err, id) => [{ type: 'Licenses', id: `renewal-${id}` }],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		linkLicenseHolder: builder.mutation<
			{ id: string; message: string },
			{ id: string; assignmentId: string; body: ILinkLicenseHolderDTO }
		>({
			query: ({ id, assignmentId, body }) => ({
				url: API.licenses.linkHolder(id, assignmentId),
				method: 'POST',
				body,
			}),
			invalidatesTags: (_result, _err, { id }) => [
				{ type: 'Licenses', id: 'ALL' },
				{ type: 'Licenses', id },
				{ type: 'Licenses', id: `assignments-${id}` },
			],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		splitLicenseAssignment: builder.mutation<
			{ data: ILicenseAssignment[] },
			{ id: string; assignmentId: string; body: ISplitLicenseAssignmentDTO }
		>({
			query: ({ id, assignmentId, body }) => ({
				url: API.licenses.splitAssignment(id, assignmentId),
				method: 'POST',
				body,
			}),
			invalidatesTags: (_result, _err, { id }) => [
				{ type: 'Licenses', id: 'ALL' },
				{ type: 'Licenses', id },
				{ type: 'Licenses', id: `assignments-${id}` },
			],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		// Аудит раскрытия секрета: факт показа пишется в журнал активности
		// (без значения). Ошибки не тостим — показ не должен зависеть от лога.
		logLicenseKeyReveal: builder.mutation<
			{ id: string; message: string },
			{ id: string; field: string; action: 'revealed' | 'copied' }
		>({
			query: ({ id, field, action }) => ({
				url: API.licenses.keyReveal(id),
				method: 'POST',
				body: { field, action },
			}),
		}),

		runLicenseRenewal: builder.mutation<{ id: string; message: string }, string>({
			query: id => ({
				url: API.licenses.renewalRun(id),
				method: 'POST',
			}),
			invalidatesTags: (_result, _err, id) => [
				{ type: 'Licenses', id: 'ALL' },
				{ type: 'Licenses', id },
				{ type: 'Licenses', id: `renewal-${id}` },
			],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		// Вложения лицензии — как у оборудования: общий AttachmentService,
		// маршруты под license:read/write/delete (см. licenses_attachments.go).
		getLicenseAttachments: builder.query<{ data: IAttachment[] }, string>({
			query: id => ({
				url: API.licenses.attachments(id),
				method: 'GET',
			}),
			providesTags: (_result, _err, id) => [{ type: 'Licenses', id: `attachments-${id}` }],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		uploadLicenseAttachment: builder.mutation<{ id: string; message: string }, { id: string; file: File }>({
			query: ({ id, file }) => {
				const formData = new FormData()
				formData.append('file', file)
				return {
					url: API.licenses.attachments(id),
					method: 'POST',
					body: formData,
				}
			},
			invalidatesTags: (_result, _err, { id }) => [{ type: 'Licenses', id: `attachments-${id}` }],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		deleteLicenseAttachment: builder.mutation<void, { id: string; attId: string }>({
			query: ({ id, attId }) => ({
				url: API.licenses.attachmentById(id, attId),
				method: 'DELETE',
			}),
			invalidatesTags: (_result, _err, { id }) => [{ type: 'Licenses', id: `attachments-${id}` }],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		getLicenseAttachmentContent: builder.query<{ url: string; size: number }, string>({
			queryFn: async (id, api, extraOptions) => {
				const res = await baseQueryWithReAuth(
					{
						url: API.licenses.attachmentContent(id),
						responseHandler: (response: Response) => response.blob(),
					},
					api,
					extraOptions,
				)
				if (res.error) return { error: res.error }

				const blob = res.data as Blob
				const url = URL.createObjectURL(blob)
				const prev = licenseAttachmentUrls.get(id)
				licenseAttachmentUrls.set(id, url)
				if (prev) setTimeout(() => URL.revokeObjectURL(prev), 0)
				return { data: { url, size: blob.size } }
			},
			onCacheEntryAdded: async (id, { cacheEntryRemoved }) => {
				await cacheEntryRemoved
				const url = licenseAttachmentUrls.get(id)
				if (url) URL.revokeObjectURL(url)
				licenseAttachmentUrls.delete(id)
			},
		}),

		// Экспорт реестра по текущему фильтру — бинарный XLSX (как у оборудования).
		getLicensesExport: builder.query<null, { filter: ILicenseFilter; filename: string }>({
			queryFn: async ({ filter, filename }, api, extraOptions) => {
				const res = await baseQueryWithReAuth(
					{
						url: API.licenses.exportList,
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
	}),
})

export const {
	useGetLicensesQuery,
	useGetLicenseQuery,
	useGetLicenseHintsQuery,
	useGetLicenseHoldersQuery,
	useGetLicenseCategoriesQuery,
	useCreateLicenseCategoryMutation,
	useUpdateLicenseCategoryMutation,
	useDeleteLicenseCategoryMutation,
	useGetLicenseCategoryAccessQuery,
	useSetLicenseCategoryAccessMutation,
	useDeleteLicenseCategoryAccessMutation,
	useGetLicenseStatsQuery,
	useCreateLicenseMutation,
	useUpdateLicenseMutation,
	useDeleteLicenseMutation,
	useGetLicenseAssignmentsQuery,
	useAssignLicenseMutation,
	useReturnLicenseAssignmentMutation,
	useTransferLicenseAssignmentMutation,
	useImportLicensesMutation,
	useLazyGetLicenseImportTemplateQuery,
	useGetLicenseKeyHistoryQuery,
	useGetLicenseRenewalTasksQuery,
	useRunLicenseRenewalMutation,
	useLogLicenseKeyRevealMutation,
	useLinkLicenseHolderMutation,
	useSplitLicenseAssignmentMutation,
	useGetLicenseAttachmentsQuery,
	useUploadLicenseAttachmentMutation,
	useDeleteLicenseAttachmentMutation,
	useLazyGetLicenseAttachmentContentQuery,
	useLazyGetLicensesExportQuery,
} = licensesApiSlice
