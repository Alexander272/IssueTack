import { API } from '@/app/api'
import { apiSlice } from '@/app/apiSlice'

import type { IGlobalSearchResults } from './types'

const searchApiSlice = apiSlice.injectEndpoints({
	overrideExisting: false,
	endpoints: builder => ({
		// Глобальный поиск — ленивый запрос из палитры (Ctrl+K): аргумент —
		// сырая строка запроса, минимум 2 символа проверяет компонент.
		getGlobalSearch: builder.query<{ data: IGlobalSearchResults }, string>({
			query: q => ({
				url: API.search,
				method: 'GET',
				params: { q },
			}),
		}),
	}),
})

export const { useGetGlobalSearchQuery } = searchApiSlice
