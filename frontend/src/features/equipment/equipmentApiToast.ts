import { toast } from 'react-toastify'

import type { IBaseFetchError } from '@/app/types/error'

// Единая точка показа ошибок API для equipment-слайсов: серверный текст
// выводится один раз на уровне slice, компоненты больше не дублируют toast.
export const notifyQueryResult = async (queryFulfilled: Promise<unknown>, successMessage?: string) => {
	try {
		await queryFulfilled
		if (successMessage) toast.success(successMessage)
	} catch (error) {
		const fetchError = (error as IBaseFetchError).error
		toast.error(fetchError.data?.message, { autoClose: false })
	}
}
