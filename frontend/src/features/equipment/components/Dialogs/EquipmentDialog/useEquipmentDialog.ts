import { useState } from 'react'
import { useForm } from 'react-hook-form'
import { toast } from 'react-toastify'

import { PermRules } from '@/features/access/constants/permissions'
import { useCheckPermissions } from '@/features/access/hooks/checkPerms'
import type { ICreateQuantityEquipmentDTO, IEquipment, IEquipmentDTO } from '../../../types/equipment'
import {
	useCreateEquipmentMutation,
	useCreateQuantityEquipmentMutation,
	useDeleteEquipmentMutation,
	useGetAllEquipmentShopsQuery,
	useGetAllEquipmentTypesQuery,
	useUpdateEquipmentMutation,
} from '../../../equipmentApiSlice'
import { specsToPairs, type ISpecPair } from '../UnitForm/specs'
import { buildEquipmentPayload, toEquipmentFormDefaults } from './form'

type Args = {
	unit?: IEquipment | null
	onClose: () => void
	onDeleted?: () => void
}

export const useEquipmentDialog = ({ unit, onClose, onDeleted }: Args) => {
	const isEdit = Boolean(unit?.id)
	const canDelete = useCheckPermissions({ anyOf: [PermRules.Equipment.Delete] })

	const { data: typesData } = useGetAllEquipmentTypesQuery()
	const { data: shopsData } = useGetAllEquipmentShopsQuery()
	const types = typesData?.data ?? []
	const shops = (shopsData?.data ?? []).map(shop => shop.name)

	const [create, { isLoading: isCreating }] = useCreateEquipmentMutation()
	const [createQuantity, { isLoading: isCreatingQuantity }] = useCreateQuantityEquipmentMutation()
	const [update, { isLoading: isUpdating }] = useUpdateEquipmentMutation()
	const [remove, { isLoading: isDeleting }] = useDeleteEquipmentMutation()

	const [deleteOpen, setDeleteOpen] = useState(false)
	const [specsPairs, setSpecsPairs] = useState<ISpecPair[]>(() => specsToPairs(unit?.specs))

	const form = useForm<IEquipmentDTO>({
		defaultValues: toEquipmentFormDefaults(unit),
		mode: 'onTouched',
	})

	const saveHandler = form.handleSubmit(async (values: IEquipmentDTO) => {
		const payload = buildEquipmentPayload(values, specsPairs)
		try {
			if (isEdit) {
				await update(payload).unwrap()
				toast.success('Оборудование обновлено')
			} else {
				const quantityType = types.find(type => type.id === values.typeId)?.quantityTracked
				if (quantityType) {
					// Количественная позиция создаётся отдельным эндпоинтом: он сливает
					// дубли по ключу и пишет движение остатка. Обычный POST такой тип
					// отклоняет, чтобы позиция не обошла ключ слития.
					const body: ICreateQuantityEquipmentDTO = {
						typeId: values.typeId ?? '',
						name: values.name,
						vendor: values.vendor,
						model: values.model,
						specs: payload.specs,
						shop: payload.shop ?? null,
						orderNumber: payload.orderNumber ?? null,
						siteId: payload.siteId ?? null,
						locationId: payload.locationId ?? null,
						quantity: (values.quantity ?? '').replace(',', '.'),
						notes: payload.notes ?? '',
					}
					const result = await createQuantity(body).unwrap()
					toast.success(
						result.data.merged
							? 'Количество добавлено к существующей позиции. Остальные поля новой формы проигнорированы.'
							: 'Позиция создана',
					)
				} else {
					await create(payload).unwrap()
					toast.success('Оборудование создано')
				}
			}
			onClose()
		} catch {
			// Ошибку показывает apiSlice; форму не закрываем.
		}
	})

	const handleDelete = async () => {
		if (!unit?.id) return
		try {
			await remove(unit.id).unwrap()
			toast.success('Оборудование удалено')
			setDeleteOpen(false)
			onClose()
			onDeleted?.()
		} catch {
			// Ошибку показывает apiSlice; диалог подтверждения не закрываем.
		}
	}

	return {
		isEdit,
		canDelete,
		types,
		shops,
		form,
		specsPairs,
		setSpecsPairs,
		deleteOpen,
		setDeleteOpen,
		isLoading: isCreating || isCreatingQuantity || isUpdating || isDeleting,
		isDeleting,
		saveHandler,
		handleDelete,
	}
}
