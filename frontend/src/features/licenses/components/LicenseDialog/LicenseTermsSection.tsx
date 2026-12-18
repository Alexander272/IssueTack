import { useState, type FC, type ReactNode } from 'react'
import { Box, Button, Stack, TextField, Typography } from '@mui/material'
import { DatePicker } from '@mui/x-date-pickers/DatePicker'
import { BellIcon, CheckIcon } from 'lucide-mui'
import { Controller, useFormContext, useWatch } from 'react-hook-form'
import dayjs from 'dayjs'

import type { ILicense } from '../../types/license'
import type { LicenseFormValues } from './form'
import { useAppSelector } from '@/hooks/redux'
import { useGetLicenseTaskSettingsQuery } from '@/features/realms/realmsApiSlice'
import { getRealm } from '@/features/realms/realmSlice'
import { SegmentedToggleGroup } from '@/components/SegmentedToggleGroup/SegmentedToggleGroup'
import { DateTextField } from '@/components/DatePicker/DatePicker'
import { SwitchCard } from './SwitchCard'
import { Field } from '../Field'

const gridSx = { display: 'grid', gridTemplateColumns: { xs: '1fr', sm: '1fr 1fr' }, gap: 2 } as const
const dateValue = (value: string | null) => (value ? dayjs(value) : null)
const dateString = (value: dayjs.Dayjs | null): string | null =>
	value && value.isValid() ? value.format('YYYY-MM-DD') : null

export const LicenseTermsSection: FC<{ license: ILicense | null }> = ({ license }) => {
	const { control, setValue } = useFormContext<LicenseFormValues>()
	const realm = useAppSelector(getRealm)
	const { data: taskSettingsData } = useGetLicenseTaskSettingsQuery(realm?.id ?? '', { skip: !realm?.id })
	const taskSettings = taskSettingsData?.data

	const [
		perpetual,
		expiresAtValue,
		renewalTaskEnabledValue,
		purchaseDateValue,
		activationDateValue,
		termMonthsValue,
	] = useWatch({
		control,
		name: ['perpetual', 'expiresAt', 'renewalTaskEnabled', 'purchaseDate', 'activationDate', 'termMonths'],
	})

	const [activationMode, setActivationMode] = useState<'activated' | 'unactivated'>(() =>
		license?.id && !license.activationDate && !license.expiresAt && license.termMonths
			? 'unactivated'
			: 'activated',
	)

	const switchActivationMode = (mode: 'activated' | 'unactivated') => {
		setActivationMode(mode)
		if (mode === 'unactivated') {
			setValue('activationDate', null)
			setValue('expiresAt', null)
			setValue('perpetual', false)
		} else {
			setValue('termMonths', 0)
		}
	}

	const presetBase = activationDateValue
		? dayjs(activationDateValue)
		: purchaseDateValue
			? dayjs(purchaseDateValue)
			: dayjs()
	const presetDate = (months: number) => presetBase.add(months, 'month').format('YYYY-MM-DD')
	const presetButtonSx = (active: boolean, perpetualButton = false) =>
		({
			textTransform: 'none',
			fontSize: 11,
			fontWeight: 500,
			height: 28,
			px: 1.25,
			borderRadius: '8px',
			border: '1px solid',
			borderColor: active ? (perpetualButton ? '#c7d2fe' : '#bfdbfe') : '#e5e7eb',
			bgcolor: active ? (perpetualButton ? '#e0e7ff' : '#eff6ff') : '#f9fafb',
			color: active ? (perpetualButton ? '#3730a3' : '#1e40af') : '#475467',
			'&:hover': {
				bgcolor: perpetualButton ? '#e0e7ff' : '#eff6ff',
				borderColor: perpetualButton ? '#c7d2fe' : '#bfdbfe',
				color: perpetualButton ? '#3730a3' : '#1e40af',
			},
		}) as const

	const applyPreset = (months: number) => {
		setValue('perpetual', false)
		setValue('termMonths', 0)
		setValue('expiresAt', presetDate(months))
	}
	const applyTermPreset = (months: number) => {
		setValue('perpetual', false)
		setValue('termMonths', months)
		setValue(
			'expiresAt',
			activationDateValue ? dayjs(activationDateValue).add(months, 'month').format('YYYY-MM-DD') : null,
		)
	}

	const renewLine: ReactNode = (() => {
		if (!renewalTaskEnabledValue || perpetual || !expiresAtValue || !taskSettings?.enabled) return null
		const taskDate = dayjs(expiresAtValue).subtract(taskSettings.daysBefore, 'day')
		const inPast = taskDate.isBefore(dayjs(), 'day')
		return (
			<Box
				sx={{
					display: 'flex',
					alignItems: 'center',
					gap: 1,
					px: 1.5,
					py: 1,
					borderRadius: '10px',
					border: '1px solid #bfdbfe',
					bgcolor: '#eff6ff',
					color: '#1e40af',
					fontSize: 11.5,
				}}
			>
				<BellIcon sx={{ fontSize: 12, flexShrink: 0 }} />
				<Box component='span'>
					{inPast ? (
						<>
							Задача на продление будет создана при следующем запуске после сохранения (срок{' '}
							<b>{dayjs(expiresAtValue).format('DD.MM.YYYY')}</b> уже в окне за {taskSettings.daysBefore}{' '}
							дн.)
						</>
					) : (
						<>
							Задача на продление будет создана <b>{taskDate.format('DD.MM.YYYY')}</b> — за{' '}
							{taskSettings.daysBefore} дн. до {dayjs(expiresAtValue).format('DD.MM.YYYY')}
						</>
					)}
				</Box>
			</Box>
		)
	})()

	return (
		<Box>
			<Box
				sx={{
					display: 'flex',
					alignItems: 'center',
					justifyContent: 'space-between',
					gap: 2,
					flexWrap: 'wrap',
					mb: 1.5,
				}}
			>
				<Typography
					variant='caption'
					sx={{
						color: 'text.secondary',
						fontWeight: 600,
						textTransform: 'uppercase',
						letterSpacing: '0.04em',
					}}
				>
					Сроки и продление
				</Typography>
				<SegmentedToggleGroup
					value={activationMode}
					onChange={switchActivationMode}
					ariaLabel='Статус активации'
					options={[
						{ value: 'activated', label: 'Активирована' },
						{ value: 'unactivated', label: 'Ещё не активирована' },
					]}
				/>
			</Box>

			{activationMode === 'activated' && (
				<Box sx={gridSx}>
					<Field label='Дата активации'>
						<Controller
							name='activationDate'
							control={control}
							render={({ field }) => (
								<DatePicker
									value={dateValue(field.value)}
									onChange={value => field.onChange(dateString(value as dayjs.Dayjs | null))}
									slots={{ textField: DateTextField }}
									slotProps={{ textField: { fullWidth: true } }}
								/>
							)}
						/>
					</Field>
					<Box>
						<Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', mb: 0.5 }}>
							<Typography variant='caption' sx={{ fontWeight: 600 }}>
								Действует до
							</Typography>
							{perpetual && (
								<Box
									component='span'
									sx={{
										display: 'inline-flex',
										alignItems: 'center',
										gap: 0.5,
										px: 1,
										py: 0.25,
										borderRadius: '6px',
										bgcolor: '#eef2ff',
										border: '1px solid #e0e7ff',
										color: '#4338ca',
										fontSize: 11,
										fontWeight: 600,
										whiteSpace: 'nowrap',
										mt: '-2px',
										mb: '-1px',
									}}
								>
									<CheckIcon sx={{ fontSize: 12 }} />
									Бессрочная лицензия
								</Box>
							)}
						</Box>
						<Controller
							name='expiresAt'
							control={control}
							render={({ field }) => (
								<DatePicker
									disabled={perpetual || termMonthsValue > 0}
									value={dateValue(field.value)}
									onChange={value => field.onChange(dateString(value as dayjs.Dayjs | null))}
									slots={{ textField: DateTextField }}
									slotProps={{ textField: { fullWidth: true } }}
								/>
							)}
						/>
						<Box
							sx={{ display: 'flex', flexWrap: 'wrap', gap: 0.75, mt: 1 }}
							role='group'
							aria-label='Быстрый выбор срока действия'
						>
							{[
								{ label: '+1 мес.', months: 1 },
								{ label: '+6 мес.', months: 6 },
								{ label: '+1 год', months: 12 },
							].map(preset => (
								<Button
									key={preset.label}
									size='small'
									onClick={() => applyPreset(preset.months)}
									sx={presetButtonSx(!perpetual && expiresAtValue === presetDate(preset.months))}
								>
									{preset.label}
								</Button>
							))}
							<Button
								size='small'
								onClick={() => {
									setValue('perpetual', !perpetual)
									if (!perpetual) setValue('termMonths', 0)
								}}
								sx={presetButtonSx(perpetual, true)}
							>
								Бессрочно
							</Button>
						</Box>
					</Box>
				</Box>
			)}

			{activationMode === 'unactivated' && (
				<Stack spacing={1.5}>
					<Box
						sx={{
							px: 1.5,
							py: 1.25,
							borderRadius: '8px',
							bgcolor: '#f0f9ff',
							border: '1px solid #bae6fd',
							color: '#0369a1',
							fontSize: 13,
						}}
					>
						Отсчёт срока действия начнётся автоматически с момента активации.
					</Box>
					<Field label='Срок действия после активации'>
						<Box
							sx={{ display: 'flex', flexWrap: 'wrap', gap: 0.75 }}
							role='group'
							aria-label='Срок действия после активации'
						>
							{[
								{ label: '6 мес.', months: 6 },
								{ label: '1 год', months: 12 },
								{ label: '2 года', months: 24 },
								{ label: '3 года', months: 36 },
							].map(preset => (
								<Button
									key={preset.months}
									size='small'
									onClick={() => applyTermPreset(preset.months)}
									sx={presetButtonSx(!perpetual && termMonthsValue === preset.months)}
								>
									{preset.label}
								</Button>
							))}
							<Button
								size='small'
								onClick={() => {
									setValue('perpetual', true)
									setValue('termMonths', 0)
								}}
								sx={presetButtonSx(perpetual, true)}
							>
								Бессрочно
							</Button>
						</Box>
						{!perpetual && (
							<Box sx={{ display: 'flex', alignItems: 'center', gap: 1, mt: 1 }}>
								<TextField
									type='number'
									value={termMonthsValue || ''}
									onChange={e => {
										const v = parseInt(e.target.value, 10)
										setValue('termMonths', Number.isNaN(v) ? 0 : v)
									}}
									slotProps={{
										input: {
											endAdornment: (
												<Typography sx={{ fontSize: 12, color: 'text.secondary' }}>
													мес.
												</Typography>
											),
										},
									}}
									sx={{ width: 140 }}
								/>
								<Typography variant='caption' sx={{ color: 'text.secondary' }}>
									или своё значение
								</Typography>
							</Box>
						)}
					</Field>
				</Stack>
			)}

			<Stack spacing={1.5} sx={{ mt: 2 }}>
				<Controller
					name='autoRenew'
					control={control}
					render={({ field }) => (
						<SwitchCard
							title='Автопродление'
							description='Подписка продлевается сама, задачу создавать не нужно'
							checked={field.value}
							onChange={field.onChange}
						/>
					)}
				/>
				<Controller
					name='renewalTaskEnabled'
					control={control}
					render={({ field }) => (
						<SwitchCard
							title='Задача на продление'
							description='Заявка-напоминание ответственной группе до истечения срока'
							checked={field.value}
							onChange={field.onChange}
						/>
					)}
				/>
				<Controller
					name='isDefective'
					control={control}
					render={({ field }) => (
						<SwitchCard
							title='Бракованная лицензия'
							description='Не активируется у вендора: исключается из статистики мест и прогноза'
							checked={field.value}
							onChange={field.onChange}
						/>
					)}
				/>
				{renewLine}
			</Stack>
		</Box>
	)
}
