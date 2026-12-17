import type { FC } from 'react'
import {
	Alert,
	Autocomplete,
	Box,
	Chip,
	Divider,
	FormHelperText,
	IconButton,
	Stack,
	TextField,
	Tooltip,
	Typography,
} from '@mui/material'
import { DatePicker } from '@mui/x-date-pickers/DatePicker'
import { ChevronDownIcon, InfoIcon } from 'lucide-mui'
import { Controller, useFormContext, useWatch } from 'react-hook-form'
import dayjs from 'dayjs'

import {
	EQUIPMENT_UNIT_LABELS,
	type IEquipmentBatchFailure,
	type IEquipmentDTO,
	type IEquipmentType,
} from '../../../types/equipment'
import { Switch } from '@/components/Switch/Switch'
import { FileDropZone } from '@/features/tasks/modules/attachments/FileDropZone'
import type { ISpecPair } from '../UnitForm/specs'
import { DateTextField } from '@/components/DatePicker/DatePicker'
import { Field } from '../UnitForm/Field'
import { inputProps } from '../UnitForm/consts'
import { SpecsEditor } from '../UnitForm/SpecsEditor'
import { PlaceSelect } from '../../PlaceSelect'
import { DurationField } from './DurationField'
import { SectionLabel } from './SectionLabel'

type BatchControls = {
	enabled: boolean
	setEnabled: (enabled: boolean) => void
	serials: string[]
	serialInput: string
	setSerialInput: (value: string) => void
	addSerial: () => void
	removeSerial: (index: number) => void
	count: number
	setCount: (value: number) => void
	total: number
	duplicateSerials: Set<string>
	failures: IEquipmentBatchFailure[]
}

type Props = {
	types: IEquipmentType[]
	shops: string[]
	isEdit: boolean
	specsPairs: ISpecPair[]
	onSpecsChange: (pairs: ISpecPair[]) => void
	// Пакетное создание одинаковых единиц (только при создании обычной единицы).
	batch?: BatchControls
	// Очередь файлов при создании (живёт в оболочке диалога, загрузка — после
	// сохранения). При редактировании поля нет: существующие вложения — во
	// вкладке карточки.
	pendingFiles?: File[]
	onPendingFilesChange?: (files: File[]) => void
}

const gridSx = { display: 'grid', gridTemplateColumns: { xs: '1fr', sm: '1fr 1fr' }, gap: 2 }

export const EquipmentForm: FC<Props> = ({
	types,
	shops,
	isEdit,
	specsPairs,
	onSpecsChange,
	batch,
	pendingFiles = [],
	onPendingFilesChange,
}) => {
	const { control } = useFormContext<IEquipmentDTO>()
	const typeId = useWatch({ control, name: 'typeId' })
	const selectedType = types.find(type => type.id === typeId)
	// Количественный тип создаётся отдельным эндпоинтом: у такой позиции нет
	// серийного номера и держателя, а остаток меняется приходом/списанием.
	const isQuantity = Boolean(selectedType?.quantityTracked)
	const unitLabel = selectedType?.unit ? EQUIPMENT_UNIT_LABELS[selectedType.unit] : ''

	return (
		<Box sx={{ display: 'flex', flexDirection: 'column', gap: 3 }}>
			<Box sx={gridSx}>
				<Field label='Тип оборудования' required>
					<Controller
						control={control}
						name='typeId'
						rules={{ required: 'Выберите тип' }}
						render={({ field, fieldState }) => (
							<Autocomplete
								{...field}
								// Тип количественной позиции менять нельзя: сервер не даёт
								// перевести её в штучную единицу и наоборот.
								disabled={isEdit && isQuantity}
								options={types}
								getOptionLabel={option => option.name}
								getOptionKey={option => option.id}
								value={types.find(type => type.id === field.value) ?? null}
								onChange={(_e, value) => field.onChange(value?.id ?? '')}
								renderInput={params => (
									<TextField
										{...params}
										placeholder='— Выберите тип —'
										error={Boolean(fieldState.error)}
										helperText={fieldState.error?.message}
									/>
								)}
							/>
						)}
					/>
				</Field>

				<Field label='Название' required>
					<Controller
						control={control}
						name='name'
						rules={{ required: 'Обязательное поле' }}
						render={({ field, fieldState }) => (
							<TextField
								{...field}
								{...inputProps}
								placeholder='Например: Dell OptiPlex 7090'
								error={Boolean(fieldState.error)}
								helperText={fieldState.error?.message}
							/>
						)}
					/>
				</Field>

				{isQuantity ? (
					<Field label={`Количество${unitLabel ? `, ${unitLabel}` : ''}`} required={!isEdit}>
						<Controller
							control={control}
							name='quantity'
							rules={
								isEdit
									? undefined
									: {
											required: 'Укажите количество',
											validate: value => {
												const raw = (value ?? '').replace(',', '.')
												return /^\d+(\.\d{1,3})?$/.test(raw) && Number(raw) > 0
													? true
													: 'Положительное число, не более 3 знаков после точки'
											},
										}
							}
							render={({ field, fieldState }) => (
								<TextField
									{...field}
									{...inputProps}
									disabled={isEdit}
									placeholder='12.500'
									error={Boolean(fieldState.error)}
									helperText={
										fieldState.error?.message ??
										(isEdit
											? 'Остаток меняется действиями «Добавить/Списать количество»'
											: 'Достаточность проверяется при списании')
									}
								/>
							)}
						/>
					</Field>
				) : !batch?.enabled ? (
					<>
						<Field label='Серийный номер'>
							<Controller
								control={control}
								name='serialNumber'
								render={({ field }) => (
									<TextField {...field} {...inputProps} placeholder='CN-0XYZ-12345' />
								)}
							/>
						</Field>

						<Field label='Инвентарный номер'>
							<Controller
								control={control}
								name='inventoryNumber'
								render={({ field }) => (
									<TextField
										{...field}
										{...inputProps}
										placeholder='Оставьте пустым для автогенерации'
									/>
								)}
							/>
						</Field>
					</>
				) : null}
			</Box>

			{/* Пакетное создание: одинаковые единицы пачкой — серийники сканируются
			    в список (сканер завершает каждый Enter), либо задаётся количество. */}
			{batch && !isQuantity && (
				<Box>
					<Box sx={{ display: 'flex', alignItems: 'center', gap: 1.5 }}>
						<Switch checked={batch.enabled} onChange={e => batch.setEnabled(e.target.checked)} />
						<Typography sx={{ fontSize: 13, fontWeight: 500 }}>Несколько одинаковых единиц</Typography>
					</Box>
					{batch.enabled && (
						<Stack spacing={1.5} sx={{ mt: 2 }}>
							<TextField
								autoFocus
								label='Серийные номера'
								value={batch.serialInput}
								onChange={e => batch.setSerialInput(e.target.value)}
								onKeyDown={e => {
									if (e.key === 'Enter') {
										e.preventDefault()
										batch.addSerial()
									}
								}}
								placeholder='Сканируйте серийный номер — он добавится в список'
								helperText='Каждый скан добавляет единицу; инвентарные номера присвоятся автоматически'
							/>
							{batch.serials.length > 0 && (
								<Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 0.75 }}>
									{batch.serials.map((serial, index) => (
										<Chip
											key={index}
											size='small'
											label={serial}
											color={batch.duplicateSerials.has(serial) ? 'error' : 'default'}
											variant={batch.duplicateSerials.has(serial) ? 'outlined' : 'filled'}
											onDelete={() => batch.removeSerial(index)}
										/>
									))}
								</Box>
							)}
							{batch.serials.length === 0 && (
								<TextField
									label='Количество без серийных номеров'
									type='number'
									value={batch.count || ''}
									onChange={e => batch.setCount(Number(e.target.value))}
									placeholder='Например, 5'
									helperText='Если серийники пока неизвестны — просто укажите, сколько единиц создать'
								/>
							)}
							<Typography variant='caption' sx={{ color: 'text.secondary' }}>
								{batch.total > 0
									? `Будет создано: ${batch.total}`
									: 'Отсканируйте первый серийный номер или укажите количество'}
							</Typography>
							{batch.failures.length > 0 && (
								<Alert severity='warning'>
									Не создано:{' '}
									{batch.failures.map(f => `${f.serial || `№${f.index + 1}`}: ${f.error}`).join('; ')}
								</Alert>
							)}
						</Stack>
					)}
				</Box>
			)}

			<Divider />

			<Box>
				<SectionLabel>Расположение</SectionLabel>
				<Field label='Место' required={!isEdit}>
					<Controller
						control={control}
						name='siteId'
						rules={isEdit ? undefined : { required: 'Укажите площадку или локацию' }}
						render={({ field: siteField, fieldState }) => (
							<Controller
								control={control}
								name='locationId'
								render={({ field: locationField }) => (
									<PlaceSelect
										hideLabel
										value={{
											siteId: siteField.value ?? null,
											locationId: locationField.value ?? null,
										}}
										onChange={place => {
											siteField.onChange(place.siteId)
											locationField.onChange(place.locationId)
										}}
										error={Boolean(fieldState.error)}
										helperText={fieldState.error?.message}
									/>
								)}
							/>
						)}
					/>
				</Field>
			</Box>

			<Divider />

			<Box>
				<SectionLabel>Дополнительно</SectionLabel>
				<Box sx={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
					<Box sx={gridSx}>
						<Field label='Магазин'>
							<Controller
								control={control}
								name='shop'
								render={({ field }) => (
									<Autocomplete
										freeSolo
										options={shops}
										value={field.value || ''}
										onChange={(_e, value) => field.onChange(value ?? '')}
										popupIcon={<ChevronDownIcon sx={{ fontSize: 18, color: 'text.secondary' }} />}
										renderInput={params => (
											<TextField
												{...params}
												{...inputProps}
												placeholder='Выберите или укажите магазин'
											/>
										)}
									/>
								)}
							/>
						</Field>

						<Field label='Номер заказа'>
							<Controller
								control={control}
								name='orderNumber'
								render={({ field }) => (
									<TextField {...field} {...inputProps} placeholder='Номер заказа/накладной' />
								)}
							/>
						</Field>
					</Box>

					{isQuantity && !isEdit && (
						<FormHelperText sx={{ mx: 0, color: '#6b7280' }}>
							Одинаковые позиции (тип, название, вендор, модель, место) объединяются: количество
							прибавится к существующей карточке, остальные поля новой формы будут проигнорированы.
						</FormHelperText>
					)}

					{!isQuantity && (
						<Box sx={gridSx}>
							<Field label='Дата покупки'>
								<Controller
									control={control}
									name='purchaseDate'
									render={({ field }) => (
										<DatePicker
											value={field.value ? dayjs(field.value) : null}
											onChange={date => field.onChange(date ? date.format('YYYY-MM-DD') : null)}
											slots={{ textField: DateTextField }}
											slotProps={{ textField: { fullWidth: true, size: 'small' } }}
										/>
									)}
								/>
							</Field>

							<Field
								label='Ввод в эксплуатацию'
								headerEnd={
									<Tooltip
										title='Снятие с места дату не убирает. Повторно разместить можно новой датой ввода или выдачей на место — с прежней датой сохранение не размещает.'
										placement='top'
										slotProps={{ tooltip: { sx: { maxWidth: 320 } } }}
									>
										<IconButton
											size='small'
											aria-label='Подробнее о дате ввода в эксплуатацию'
											sx={{ p: 0.25, color: '#6b7280' }}
											onClick={e => {
												e.preventDefault()
												e.stopPropagation()
											}}
										>
											<InfoIcon sx={{ fontSize: 16 }} />
										</IconButton>
									</Tooltip>
								}
							>
								<Controller
									control={control}
									name='commissionedAt'
									render={({ field }) => (
										<DatePicker
											value={field.value ? dayjs(field.value) : null}
											onChange={date => field.onChange(date ? date.format('YYYY-MM-DD') : null)}
											slots={{ textField: DateTextField }}
											slotProps={{ textField: { fullWidth: true, size: 'small' } }}
											// Будущая дата ввода размещение не создаёт (бэкенд молча
											// пропускает): не даём выбрать, чтобы сохранение не выглядело
											// успешным вводом.
											maxDate={dayjs()}
										/>
									)}
								/>
							</Field>

							<DurationField
								label='Гарантия'
								valueName='warrantyDurationValue'
								unitName='warrantyDurationUnit'
								baseName='purchaseDate'
								hint='Дата рассчитывается от даты покупки'
								presets={[
									{ label: '6 мес.', value: 6, unit: 'months' },
									{ label: '1 год', value: 1, unit: 'years' },
									{ label: '2 года', value: 2, unit: 'years' },
									{ label: '3 года', value: 3, unit: 'years' },
								]}
							/>

							<DurationField
								label='Срок эксплуатации'
								valueName='serviceLifeDurationValue'
								unitName='serviceLifeDurationUnit'
								baseName='commissionedAt'
								hint='Дата рассчитывается от даты ввода в эксплуатацию'
								presets={[
									{ label: '3 года', value: 3, unit: 'years' },
									{ label: '5 лет', value: 5, unit: 'years' },
									{ label: '7 лет', value: 7, unit: 'years' },
									{ label: '10 лет', value: 10, unit: 'years' },
								]}
							/>
						</Box>
					)}

					<Field label='Характеристики'>
						<SpecsEditor pairs={specsPairs} onChange={onSpecsChange} />
					</Field>

					<Field label='Примечание'>
						<Controller
							control={control}
							name='notes'
							render={({ field }) => (
								<TextField
									{...field}
									{...inputProps}
									multiline
									minRows={2}
									placeholder='Состояние, комплектация, особенности...'
								/>
							)}
						/>
					</Field>

					{/* Файлы — только при обычном создании одной единицы: в пакетном
					    режиме прикладывать их не к чему, при редактировании вложения
					    живут во вкладке карточки. */}
					{!isEdit && !batch?.enabled && (
						<Field label='Файлы'>
							<FileDropZone files={pendingFiles} onChange={onPendingFilesChange} />
						</Field>
					)}
				</Box>
			</Box>
		</Box>
	)
}
