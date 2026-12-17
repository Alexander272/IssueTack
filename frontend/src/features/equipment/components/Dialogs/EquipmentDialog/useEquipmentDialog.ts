import { useState } from 'react'
import { useForm } from 'react-hook-form'
import { toast } from 'react-toastify'

import { PermRules } from '@/features/access/constants/permissions'
import { useCheckPermissions } from '@/features/access/hooks/checkPerms'
import type {
	ICreateQuantityEquipmentDTO,
	IEquipment,
	IEquipmentBatchFailure,
	IEquipmentDTO,
} from '../../../types/equipment'
import {
	useCreateEquipmentBatchMutation,
	useCreateEquipmentMutation,
	useCreateQuantityEquipmentMutation,
	useDeleteEquipmentMutation,
	useGetAllEquipmentShopsQuery,
	useGetAllEquipmentTypesQuery,
	useUpdateEquipmentMutation,
	useUploadEquipmentAttachmentMutation,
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
	const [createBatch, { isLoading: isCreatingBatch }] = useCreateEquipmentBatchMutation()
	const [createQuantity, { isLoading: isCreatingQuantity }] = useCreateQuantityEquipmentMutation()
	const [update, { isLoading: isUpdating }] = useUpdateEquipmentMutation()
	const [remove, { isLoading: isDeleting }] = useDeleteEquipmentMutation()
	const [uploadAttachment] = useUploadEquipmentAttachmentMutation()
	// Очередь файлов из формы создания: грузятся после сохранения на созданную
	// единицу; отмена форму ничего не применяет.
	const [pendingFiles, setPendingFiles] = useState<File[]>([])
	const [uploadingFiles, setUploadingFiles] = useState(false)

	const [deleteOpen, setDeleteOpen] = useState(false)
	const [specsPairs, setSpecsPairs] = useState<ISpecPair[]>(() => specsToPairs(unit?.specs))

	// Пакетное создание одинаковых единиц: серийники сканируются в список
	// (сканер завершает каждый ввод Enter), либо задаётся количество без серийников.
	const [batchEnabled, setBatchEnabled] = useState(false)
	const [batchSerials, setBatchSerials] = useState<string[]>([])
	const [batchSerialInput, setBatchSerialInput] = useState('')
	const [batchCount, setBatchCount] = useState(0)
	const [batchFailures, setBatchFailures] = useState<IEquipmentBatchFailure[]>([])
	const batchTotal = batchSerials.length > 0 ? batchSerials.length : batchCount

	const addBatchSerial = () => {
		const serial = batchSerialInput.trim()
		if (!serial) return
		setBatchSerials(prev => [...prev, serial])
		setBatchSerialInput('')
	}
	const removeBatchSerial = (index: number) => {
		setBatchSerials(prev => prev.filter((_, i) => i !== index))
	}

	const form = useForm<IEquipmentDTO>({
		defaultValues: toEquipmentFormDefaults(unit),
		mode: 'onTouched',
	})

	// Загрузка очереди файлов после успешного создания: единица уже сохранена,
	// частичный отказ честно сообщаем счётчиком (дозагрузить — во вкладке карточки).
	const uploadPendingFiles = async (unitId: string) => {
		if (pendingFiles.length === 0) return
		setUploadingFiles(true)
		try {
			const results = await Promise.allSettled(
				pendingFiles.map(file => uploadAttachment({ id: unitId, file }).unwrap()),
			)
			const failed = results.filter(result => result.status === 'rejected').length
			if (failed > 0) {
				toast.error(
					`Оборудование сохранено, но не удалось загрузить вложения: ${failed} из ${pendingFiles.length}. Их можно добавить во вкладке «Вложения» карточки.`,
				)
			}
		} finally {
			setUploadingFiles(false)
			setPendingFiles([])
		}
	}

	const saveHandler = form.handleSubmit(async (values: IEquipmentDTO) => {
		const payload = buildEquipmentPayload(values, specsPairs)
		try {
			if (isEdit) {
				await update(payload).unwrap()
				toast.success('Оборудование обновлено')
			} else {
				const quantityType = types.find(type => type.id === values.typeId)?.quantityTracked
				if (!quantityType && batchEnabled) {
					// Пакетное создание: серийники списком или количество; сервер
					// создаёт каждую единицу обычным путём и возвращает отчёт.
					if (batchTotal <= 0) {
						toast.error('Добавьте серийные номера сканером или укажите количество')
						return
					}
					const result = await createBatch({
						...payload,
						serialNumber: null,
						inventoryNumber: null,
						serials: batchSerials.length > 0 ? batchSerials : undefined,
						count: batchSerials.length > 0 ? 0 : batchCount,
					}).unwrap()
					const failures = result.data.failed
					if (failures.length === 0) {
						toast.success(`Создано единиц: ${result.data.created.length}`)
					} else {
						// Частичный успех: диалог остаётся открытым, в списке остаются
						// только проваленные серийники — повтор не создаст дубли.
						setBatchFailures(failures)
						if (batchSerials.length > 0) {
							setBatchSerials(failures.map(f => f.serial).filter(Boolean))
						} else {
							setBatchCount(failures.length)
						}
						toast.warning(`Создано: ${result.data.created.length}, не создано: ${failures.length}`)
						return
					}
				} else if (quantityType) {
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
					await uploadPendingFiles(result.data.equipment.id)
				} else {
					const created = await create(payload).unwrap()
					toast.success('Оборудование создано')
					await uploadPendingFiles(created.id)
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
		isLoading: isCreating || isCreatingBatch || isCreatingQuantity || isUpdating || isDeleting || uploadingFiles,
		isDeleting,
		saveHandler,
		handleDelete,
		pendingFiles,
		setPendingFiles,
		batch: {
			enabled: batchEnabled,
			// Включённое пакетное создание прячет поле файлов — очередь чистим,
			// чтобы молча не загрузить её потом на «неправильные» единицы.
			setEnabled: (enabled: boolean) => {
				setBatchEnabled(enabled)
				if (enabled) setPendingFiles([])
			},
			serials: batchSerials,
			serialInput: batchSerialInput,
			setSerialInput: setBatchSerialInput,
			addSerial: addBatchSerial,
			removeSerial: removeBatchSerial,
			count: batchCount,
			setCount: setBatchCount,
			total: batchTotal,
			duplicateSerials: new Set(batchSerials.filter((s, i) => batchSerials.indexOf(s) !== i)),
			failures: batchFailures,
		},
	}
}
