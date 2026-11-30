import type {
	IEquipmentAct,
	IEquipmentActDTO,
	IEquipmentActFilter,
	IEquipmentActList,
	IEquipmentImportResult,
	EquipmentImportQuantityMode,
} from './types/equipment'

import { apiSlice, baseQueryWithReAuth } from '@/app/apiSlice'
import { API } from '@/app/api'
import { saveAs } from '@/utils/saveAs'
import { notifyQueryResult } from './equipmentApiToast'

// signedFileUrls — blob-URL подписанных актов по id акта. Держим их здесь (а не в
// состоянии компонента), чтобы карточка и кнопка скачивания делили один URL, а
// отзыв шёл по удалению записи из кэша RTK Query.
const signedFileUrls = new Map<string, string>()

const equipmentActsApiSlice = apiSlice.injectEndpoints({
	overrideExisting: false,
	endpoints: builder => ({
		getAllEquipmentActs: builder.query<IEquipmentActList, IEquipmentActFilter | void>({
			query: filter => ({
				url: API.equipment.acts,
				method: 'GET',
				params: filter ?? undefined,
			}),
			providesTags: [{ type: 'EquipmentActs', id: 'ALL' }],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		getEquipmentAct: builder.query<{ data: IEquipmentAct }, string>({
			query: id => ({
				url: API.equipment.actById(id),
				method: 'GET',
			}),
			providesTags: (_result, _err, id) => [{ type: 'EquipmentActs', id }],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		createEquipmentAct: builder.mutation<{ id: string; message: string }, IEquipmentActDTO>({
			query: body => ({
				url: API.equipment.acts,
				method: 'POST',
				body,
			}),
			invalidatesTags: [{ type: 'EquipmentActs', id: 'ALL' }],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		// Документ акта и подписанный файл — бинарные ответы, поэтому их читает
		// queryFn с blob-обработчиком (как вложения заявок): так срабатывает
		// обновление токена, скачивание инициируется здесь же
		getEquipmentActDocument: builder.query<null, { id: string; filename: string }>({
			queryFn: async ({ id, filename }, api, extraOptions) => {
				const res = await baseQueryWithReAuth(
					{
						url: API.equipment.actDocument(id),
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

		// Подписанный акт нужен и для предпросмотра (img src), поэтому в отличие от
		// документа он возвращает blob-URL, а не запускает скачивание: Blob при этом
		// в Redux не попадает — в кэш уходит только строка URL.
		getEquipmentActSignedFile: builder.query<{ url: string; size: number }, string>({
			queryFn: async (id, api, extraOptions) => {
				const res = await baseQueryWithReAuth(
					{
						url: API.equipment.actSigned(id),
						responseHandler: (response: Response) => response.blob(),
					},
					api,
					extraOptions,
				)
				if (res.error) return { error: res.error }

				const blob = res.data as Blob
				const url = URL.createObjectURL(blob)
				const prev = signedFileUrls.get(id)
				signedFileUrls.set(id, url)
				// Отзываем старый URL на следующем тике, чтобы живой рендер (превью)
				// успел переключиться на новый blob-URL; мгновенный revoke оборвал бы его.
				if (prev) setTimeout(() => URL.revokeObjectURL(prev), 0)
				return { data: { url, size: blob.size } }
			},
			onCacheEntryAdded: async (id, { cacheEntryRemoved }) => {
				await cacheEntryRemoved
				const url = signedFileUrls.get(id)
				if (url) URL.revokeObjectURL(url)
				signedFileUrls.delete(id)
			},
		}),

		uploadEquipmentActSigned: builder.mutation<{ id: string; message: string }, { id: string; file: File }>({
			query: ({ id, file }) => {
				const formData = new FormData()
				formData.append('file', file)
				return {
					url: API.equipment.actSigned(id),
					method: 'POST',
					body: formData,
				}
			},
			invalidatesTags: [{ type: 'EquipmentActs', id: 'ALL' }],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		// Импорт единиц из файла (xlsx/csv). Отчёт по строкам возвращается вместе
		// с ответом: импорт разовый, и сразу видно, какие строки не прошли и почему.
		// Список и счётчики шапки обновляются — созданные единицы должны появиться
		// без перезагрузки страницы.
		importEquipment: builder.mutation<
			{ data: IEquipmentImportResult; total: number },
			{ file: File; mode?: EquipmentImportQuantityMode }
		>({
			query: ({ file, mode }) => {
				const formData = new FormData()
				formData.append('file', file)
				// По умолчанию сервер тоже считает режим «установить остаток».
				formData.append('quantityMode', mode ?? 'set')
				return {
					url: API.equipment.import,
					method: 'POST',
					body: formData,
				}
			},
			invalidatesTags: [{ type: 'Equipment', id: 'ALL' }],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		// Шаблон файла импорта — csv с шапкой и примером строки: скачивание
		// запускается здесь же, поэтому в кэш уходит только null (как у документа акта).
		getEquipmentImportTemplate: builder.query<null, void>({
			queryFn: async (_arg, api, extraOptions) => {
				const res = await baseQueryWithReAuth(
					{
						url: API.equipment.importTemplate,
						responseHandler: (response: Response) => response.blob(),
						cache: 'no-cache',
					},
					api,
					extraOptions,
				)
				if (res.error) return { error: res.error }

				if (res.data instanceof Blob) {
					saveAs(res.data, 'equipment-import-template.csv')
				}
				return { data: null }
			},
		}),
	}),
})

export const {
	useGetAllEquipmentActsQuery,
	useGetEquipmentActQuery,
	useLazyGetEquipmentActQuery,
	useCreateEquipmentActMutation,
	useLazyGetEquipmentActDocumentQuery,
	useGetEquipmentActSignedFileQuery,
	useLazyGetEquipmentActSignedFileQuery,
	useUploadEquipmentActSignedMutation,
	useImportEquipmentMutation,
	useLazyGetEquipmentImportTemplateQuery,
} = equipmentActsApiSlice
