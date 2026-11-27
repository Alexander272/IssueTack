import { useState } from 'react'
import { useForm } from 'react-hook-form'
import { toast } from 'react-toastify'

import type { IFetchError } from '@/app/types/error'
import { PermRules } from '@/features/access/constants/permissions'
import { useCheckPermissions } from '@/features/access/hooks/checkPerms'
import type { IEquipment, IEquipmentDTO } from '../../../types/equipment'
import {
	useCreateEquipmentMutation,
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
				await create(payload).unwrap()
				toast.success('Оборудование создано')
			}
			onClose()
		} catch (error) {
			const fetchError = error as IFetchError
			toast.error(fetchError.data?.message || 'Ошибка при сохранении', { autoClose: false })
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
		} catch (error) {
			const fetchError = error as IFetchError
			toast.error(fetchError.data?.message || 'Ошибка при удалении', { autoClose: false })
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
		isLoading: isCreating || isUpdating || isDeleting,
		isDeleting,
		saveHandler,
		handleDelete,
	}
}
