import { toast } from 'react-toastify'

import type { IBaseFetchError } from '@/app/types/error'
import type { ITask } from '@/features/tasks/types/task'
import type {
	IStatisticsFilter,
	IStatisticsTicketsFilter,
	ITicketStatistics,
	KpiCardKey,
	IEquipmentStatistics,
	IEquipmentStatItem,
	IEquipmentStatQueryParams,
	IEquipmentStatListParams,
	ILicenseStatItem,
	ILicenseStatistics,
	ILicenseStatQueryParams,
	ILicenseStatListParams,
} from './types/statistics'
import { API } from '@/app/api'
import { apiSlice } from '@/app/apiSlice'

interface IKpiTicketsFilter extends IStatisticsFilter {
	cardKey: KpiCardKey
	limit?: number
	offset?: number
}

const statisticsApiSlice = apiSlice.injectEndpoints({
	overrideExisting: false,
	endpoints: builder => ({
		getTicketStatistics: builder.query<{ data: ITicketStatistics }, IStatisticsFilter>({
			query: filter => ({
				url: API.statistics.tickets,
				method: 'GET',
				params: filter,
			}),
			providesTags: [{ type: 'Statistics', id: 'TICKETS' }],
			onQueryStarted: async (_arg, api) => {
				try {
					await api.queryFulfilled
				} catch (error) {
					const fetchError = (error as IBaseFetchError).error
					toast.error(fetchError.data?.message, { autoClose: false })
				}
			},
		}),

		// Список заявок сектора диаграммы (drill-down). Срез считается на бэкенде по
		// тем же период/уточнениям, что и агрегаты, поэтому число в списке совпадает
		// с числом в секции.
		getStatisticsTickets: builder.query<{ data: ITask[]; total?: number }, IStatisticsTicketsFilter>({
			query: params => ({
				url: API.statistics.ticketsList,
				method: 'GET',
				params,
			}),
			providesTags: (_result, _error, arg) => [
				{ type: 'Statistics', id: `TICKETS-${arg.dim}-${arg.id}-${arg.ring ?? 'all'}` },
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

		// Список заявок для KPI-карточек
		getKpiTickets: builder.query<{ data: ITask[]; total?: number }, IKpiTicketsFilter>({
			query: params => ({
				url: API.statistics.kpiTickets,
				method: 'GET',
				params,
			}),
			providesTags: (_result, _error, arg) => [{ type: 'Statistics', id: `KPI-${arg.cardKey}` }],
			onQueryStarted: async (_arg, api) => {
				try {
					await api.queryFulfilled
				} catch (error) {
					const fetchError = (error as IBaseFetchError).error
					toast.error(fetchError.data?.message, { autoClose: false })
				}
			},
		}),

		// Агрегаты статистики оборудования (вкладка tab=equipment).
		getEquipmentStatistics: builder.query<{ data: IEquipmentStatistics }, IEquipmentStatQueryParams>({
			query: params => ({
				url: API.statistics.equipment,
				method: 'GET',
				params: params ?? undefined,
			}),
			providesTags: () => [{ type: 'Statistics', id: 'EQUIPMENT' }],
			onQueryStarted: async (_arg, api) => {
				try {
					await api.queryFulfilled
				} catch (error) {
					const fetchError = (error as IBaseFetchError).error
					toast.error(fetchError.data?.message, { autoClose: false })
				}
			},
		}),

		// Drill-down оборудования: фильтр по разрезу (dim/id), limit/offset.
		getEquipmentStatisticsList: builder.query<{ data: IEquipmentStatItem[]; total?: number }, IEquipmentStatListParams>({
			query: params => ({
				url: API.statistics.equipmentList,
				method: 'GET',
				params,
			}),
			providesTags: (_result, _error, arg) => [
				{ type: 'Statistics', id: `EQUIPMENT-${arg.dim}-${arg.id ?? 'all'}` },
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

		// Агрегаты статистики лицензий (вкладка tab=licenses).
		getLicensesStatistics: builder.query<{ data: ILicenseStatistics }, ILicenseStatQueryParams>({
			query: params => ({
				url: API.statistics.licenses,
				method: 'GET',
				params: params ?? undefined,
			}),
			providesTags: () => [{ type: 'Statistics', id: 'LICENSES' }],
			onQueryStarted: async (_arg, api) => {
				try {
					await api.queryFulfilled
				} catch (error) {
					const fetchError = (error as IBaseFetchError).error
					toast.error(fetchError.data?.message, { autoClose: false })
				}
			},
		}),

		// Drill-down лицензий: фильтр по разрезу (dim/id), limit/offset.
		getLicensesList: builder.query<{ data: ILicenseStatItem[]; total?: number }, ILicenseStatListParams>({
			query: params => ({
				url: API.statistics.licensesList,
				method: 'GET',
				params,
			}),
			providesTags: (_result, _error, arg) => [
				{ type: 'Statistics', id: `LICENSES-${arg.dim}-${arg.id ?? 'all'}` },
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
	}),
})

export const {
	useGetTicketStatisticsQuery,
	useGetStatisticsTicketsQuery,
	useGetKpiTicketsQuery,
	useGetEquipmentStatisticsQuery,
	useGetEquipmentStatisticsListQuery,
	useGetLicensesStatisticsQuery,
	useGetLicensesListQuery,
} = statisticsApiSlice