import type {
	IAddQuantityDTO,
	ICreateQuantityEquipmentDTO,
	IEquipment,
	IEquipmentStock,
	IQuantityCreateResult,
	IWriteOffQuantityDTO,
} from './types/equipment'

import { apiSlice } from '@/app/apiSlice'
import { API } from '@/app/api'
import { notifyQueryResult } from './equipmentApiToast'

const equipmentStockApiSlice = apiSlice.injectEndpoints({
	overrideExisting: false,
	endpoints: builder => ({
		// Количественный учёт: createQuantity отвечает тем же {data}, что и остальные
		// мутации; внутри — {equipment, merged} (флаг автослития).
		createQuantityEquipment: builder.mutation<{ data: IQuantityCreateResult }, ICreateQuantityEquipmentDTO>({
			query: body => ({
				url: API.equipment.quantity,
				method: 'POST',
				body,
			}),
			invalidatesTags: [{ type: 'Equipment', id: 'ALL' }],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		addEquipmentQuantity: builder.mutation<{ data: IEquipment }, { id: string; body: IAddQuantityDTO }>({
			query: ({ id, body }) => ({
				url: API.equipment.stockAdd(id),
				method: 'POST',
				body,
			}),
			invalidatesTags: (_result, _err, { id }) => [
				{ type: 'Equipment', id: 'ALL' },
				{ type: 'Equipment', id },
				{ type: 'Equipment', id: `events-${id}` },
				{ type: 'Equipment', id: `stock-${id}` },
			],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		writeOffEquipmentQuantity: builder.mutation<{ data: IEquipment }, { id: string; body: IWriteOffQuantityDTO }>({
			query: ({ id, body }) => ({
				url: API.equipment.stockWriteOff(id),
				method: 'POST',
				body,
			}),
			invalidatesTags: (_result, _err, { id }) => [
				{ type: 'Equipment', id: 'ALL' },
				{ type: 'Equipment', id },
				{ type: 'Equipment', id: `events-${id}` },
				{ type: 'Equipment', id: `stock-${id}` },
			],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),

		getEquipmentStock: builder.query<{ data: IEquipmentStock }, string>({
			query: id => ({
				url: API.equipment.stock(id),
				method: 'GET',
			}),
			providesTags: (_result, _err, id) => [{ type: 'Equipment', id: `stock-${id}` }],
			onQueryStarted: (_arg, api) => notifyQueryResult(api.queryFulfilled),
		}),
	}),
})

export const {
	useCreateQuantityEquipmentMutation,
	useAddEquipmentQuantityMutation,
	useWriteOffEquipmentQuantityMutation,
	useGetEquipmentStockQuery,
} = equipmentStockApiSlice
