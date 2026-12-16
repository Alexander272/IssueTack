import { type FC, useEffect } from 'react'
import { Box } from '@mui/material'
import { FormProvider, useForm, useWatch } from 'react-hook-form'
import { toast } from 'react-toastify'

import type { ILicenseTaskSettingsDTO } from '@/features/licenses/types/license'
import { toFormValues, type FormValues } from './types'
import { useAppSelector } from '@/hooks/redux'
import { useGetAllCategoriesQuery } from '@/features/categories/categoriesApiSlice'
import { useGetLicenseTaskSettingsQuery, useSaveLicenseTaskSettingsMutation } from '@/features/realms/realmsApiSlice'
import { getRealm } from '@/features/realms/realmSlice'
import { Loader } from '@/components/Fallback/Loader'
import { RenewalPreviewCard } from './RenewalPreviewCard'
import { RenewalSettingsForm } from './RenewalSettingsForm'

/**
 * Секция «Задача на продление» страницы настроек лицензий: слева форма
 * (мастер-тумблер, пресеты дней, вставка переменных кликом), справа живой
 * предпросмотр заявки на образцовой лицензии. Отдельная форма со своим
 * сохранением; право (начальник области) проверяет бэкенд повторно.
 */
export const LicenseExpirySettingsSection: FC = () => {
	const realm = useAppSelector(getRealm)
	const { data, isLoading } = useGetLicenseTaskSettingsQuery(realm?.id ?? '', { skip: !realm?.id })
	const [save, { isLoading: saving }] = useSaveLicenseTaskSettingsMutation()
	const { data: categoriesData } = useGetAllCategoriesQuery()

	const methods = useForm<FormValues>({ defaultValues: toFormValues(undefined) })
	const { control, handleSubmit, reset, formState } = methods
	const [
		enabledValue,
		daysBeforeValue,
		priorityValue,
		categoryIdValue,
		titleValue,
		descriptionValue,
		skipAutoRenewValue,
	] = useWatch({
		control,
		name: ['enabled', 'daysBefore', 'priority', 'categoryId', 'title', 'description', 'skipAutoRenew'],
	})

	const categoryName = (categoriesData?.data ?? []).find(c => c.id === categoryIdValue)?.name ?? ''

	useEffect(() => {
		if (data?.data) reset(toFormValues(data.data))
	}, [data, reset])

	const onSave = handleSubmit(async form => {
		if (!realm?.id) return
		if (form.enabled && !form.categoryId) {
			toast.error('Выберите категорию для задачи на продление')
			return
		}
		if (!Number.isFinite(form.daysBefore) || form.daysBefore < 0 || form.daysBefore > 3650) {
			toast.error('За сколько дней создавать задачу: от 0 до 3650')
			return
		}
		const dto: ILicenseTaskSettingsDTO = {
			enabled: form.enabled,
			daysBefore: Math.round(form.daysBefore),
			categoryId: form.categoryId || null,
			priority: form.priority,
			title: form.title.trim(),
			description: form.description.trim(),
			skipAutoRenew: form.skipAutoRenew,
		}
		try {
			const saved = await save({ realmId: realm.id, dto }).unwrap()
			reset(toFormValues(saved.data))
			toast.success('Настройки задачи на продление сохранены')
		} catch {
			// Ошибку уже показал apiSlice.
		}
	})

	if (isLoading) {
		return (
			<Box sx={{ py: 6, display: 'flex', justifyContent: 'center' }}>
				<Loader />
			</Box>
		)
	}

	return (
		<FormProvider {...methods}>
			<Box
				sx={{
					display: 'grid',
					gridTemplateColumns: { xs: '1fr', lg: '1.45fr 1fr' },
					gap: 2,
					alignItems: 'start',
				}}
			>
				<RenewalSettingsForm
					saving={saving}
					isDirty={formState.isDirty}
					onSave={() => void onSave()}
					onReset={() => reset(toFormValues(data?.data))}
				/>
				<RenewalPreviewCard
					enabled={enabledValue}
					daysBefore={daysBeforeValue}
					priority={priorityValue}
					categoryName={categoryName}
					title={titleValue}
					description={descriptionValue}
					skipAutoRenew={skipAutoRenewValue}
				/>
			</Box>
		</FormProvider>
	)
}
