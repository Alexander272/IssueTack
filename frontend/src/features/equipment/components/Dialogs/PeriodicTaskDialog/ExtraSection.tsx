import {
	Box,
	Typography,
	RadioGroup,
	Radio,
	FormControlLabel,
	MenuItem,
	TextField,
	Collapse,
	InputAdornment,
} from '@mui/material'
import { ChevronDownIcon } from 'lucide-mui'
import { useState, type FC } from 'react'
import { Controller, useFormContext, useWatch } from 'react-hook-form'
import type { IEquipmentTypePeriodicTaskDTO } from '../../../types/equipment'
import type { Priority } from '@/features/tasks/types/task'
import { PRIORITY_MAP } from '@/features/tasks/constants/taskMaps'
import { baseModeLabel, createAheadLabel } from '../../../utils/period'
import { minPeriodDays, FIELD_LABEL_SX } from './types'
import { ToggleField } from './ToggleField'

// Секция «Дополнительно»: базовая дата отсчёта следующего запуска
// (plan/completion) и аванс — за сколько дней до срока появляется заявка.
// maxAhead ограничен: аванс должен быть меньше периода, иначе следующая
// заявка попадала бы в окно создания сразу после текущей.
export const ExtraSection: FC = () => {
	const [open, setOpen] = useState(false)
	const { control } = useFormContext<IEquipmentTypePeriodicTaskDTO>()

	const baseMode = useWatch({ control, name: 'baseMode' })
	const ahead = useWatch({ control, name: 'createAheadDays' })
	const priority = useWatch({ control, name: 'priority' })
	const dueDays = useWatch({ control, name: 'dueDays' })
	const sumAheadAndDue = useWatch({ control, name: 'sumAheadAndDue' })
	const years = useWatch({ control, name: 'periodYears' })
	const months = useWatch({ control, name: 'periodMonths' })
	const days = useWatch({ control, name: 'periodDays' })

	const mode = baseMode || 'plan'
	const aheadDays = Number(ahead) || 0
	const periodDaysMin = minPeriodDays(Number(years) || 0, Number(months) || 0, Number(days) || 0)
	const maxAhead = Math.max(0, periodDaysMin - 1)

	const due = Number(dueDays) || 0
	const summary = [
		baseModeLabel({ baseMode: mode }),
		createAheadLabel({ createAheadDays: aheadDays }),
		priority ? PRIORITY_MAP[priority as Priority].label : '',
		due > 0 && sumAheadAndDue && aheadDays > 0 ? `срок ${aheadDays + due} дн.` : due > 0 ? `срок ${due} дн.` : '',
	]
		.filter(Boolean)
		.join(', ')

	let aheadHelperText =
		'За сколько дней до планового срока появляется заявка. Укажите 0, чтобы создавать её в день срока.'

	if (periodDaysMin <= 0) {
		aheadHelperText = 'Сначала укажите период — от него считается предельный аванс.'
	} else if (maxAhead === 0) {
		aheadHelperText = 'Период равен 1 дню, поэтому заявка всегда создаётся в день срока.'
	}

	const optionSx = (selected: boolean) => ({
		m: 0,
		alignItems: 'flex-start',
		gap: 0.5,
		px: 1.5,
		py: 1,
		border: '1px solid',
		borderColor: selected ? '#c3ddfd' : '#e5e7eb',
		bgcolor: selected ? '#fafcff' : '#fff',
		borderRadius: '8px',
		transition: 'background-color 0.15s, border-color 0.15s',
		'&:hover': { bgcolor: selected ? '#eff6ff' : '#f9fafb' },
	})

	return (
		<Box sx={{ borderTop: '1px dashed #d1d5db', pt: 0.5 }}>
			<Box
				component='button'
				type='button'
				onClick={() => setOpen(value => !value)}
				sx={{
					width: '100%',
					display: 'flex',
					alignItems: 'center',
					gap: 1,
					py: 1,
					px: 1,
					bgcolor: 'transparent',
					border: 0,
					borderRadius: '6px',
					cursor: 'pointer',
					textAlign: 'left',
					transition: 'background-color 0.15s',
					'&:hover': { bgcolor: 'rgba(0, 0, 0, 0.03)' },
				}}
			>
				<ChevronDownIcon
					sx={{
						fontSize: 16,
						color: '#6b7280',
						transition: 'transform 0.2s',
						transform: open ? 'rotate(180deg)' : 'none',
					}}
				/>
				<Typography sx={{ fontWeight: 600, fontSize: '13px', color: '#374151' }}>Дополнительно</Typography>
				{!open && (
					<Typography sx={{ ml: 'auto', fontSize: '12px', color: '#6b7280', whiteSpace: 'nowrap' }}>
						{summary}
					</Typography>
				)}
			</Box>

			<Collapse in={open}>
				<Box sx={{ pt: 1, pb: 0.5, display: 'flex', flexDirection: 'column', gap: 2.5 }}>
					<Box>
						<Typography variant='caption' sx={FIELD_LABEL_SX}>
							От чего считать следующий запуск
						</Typography>
						<Controller
							name='baseMode'
							control={control}
							render={({ field }) => (
								<RadioGroup
									value={field.value || 'plan'}
									onChange={event => field.onChange(event.target.value)}
									sx={{ gap: 1, mt: 0.75 }}
								>
									<FormControlLabel
										value='plan'
										control={<Radio size='small' sx={{ pt: 0.25 }} />}
										sx={optionSx(field.value !== 'completion')}
										label={
											<Box>
												<Typography
													sx={{ fontWeight: 600, fontSize: '13px', color: '#111827' }}
												>
													От планового срока
												</Typography>
												<Typography
													sx={{ fontSize: '12px', color: '#6b7280', lineHeight: 1.4 }}
												>
													Следующий запуск — от предыдущего плана, даже если заявку выполнили
													раньше или позже.
												</Typography>
											</Box>
										}
									/>
									<FormControlLabel
										value='completion'
										control={<Radio size='small' sx={{ pt: 0.25 }} />}
										sx={optionSx(field.value === 'completion')}
										label={
											<Box>
												<Typography
													sx={{ fontWeight: 600, fontSize: '13px', color: '#111827' }}
												>
													От даты выполнения
												</Typography>
												<Typography
													sx={{ fontSize: '12px', color: '#6b7280', lineHeight: 1.4 }}
												>
													Следующий запуск — через период после выполнения заявки. Пока
													текущая не выполнена, новые не создаются.
												</Typography>
											</Box>
										}
									/>
								</RadioGroup>
							)}
						/>
					</Box>

					<Box>
						<Typography variant='caption' sx={FIELD_LABEL_SX}>
							Создавать заявку заранее
						</Typography>
						<Controller
							name='createAheadDays'
							control={control}
							render={({ field }) => (
								<Box sx={{ mt: 0.75 }}>
									<Box sx={{ display: 'flex', alignItems: 'center', gap: 1.5, flexWrap: 'wrap' }}>
										<TextField
											{...field}
											value={field.value ?? 0}
											type='number'
											size='small'
											disabled={periodDaysMin <= 1}
											sx={{ width: 240 }}
											slotProps={{
												htmlInput: { min: 0, max: maxAhead },
												input: {
													endAdornment: (
														<InputAdornment position='end'>
															<Typography sx={{ fontSize: '12px', color: '#6b7280' }}>
																дн.
															</Typography>
														</InputAdornment>
													),
												},
											}}
										/>
										{maxAhead > 0 && (
											<Typography sx={{ fontSize: '12px', color: '#6b7280' }}>
												Доступно: от 0 до{' '}
												<Box component='span' sx={{ fontWeight: 600, color: '#374151' }}>
													{maxAhead}
												</Box>{' '}
												дн.
											</Typography>
										)}
									</Box>

									<Typography sx={{ mt: 0.75, fontSize: '12px', color: '#6b7280', lineHeight: 1.45 }}>
										{aheadHelperText}
									</Typography>
								</Box>
							)}
						/>
					</Box>

					<Box sx={{ display: 'flex', flexDirection: { xs: 'column', sm: 'row' }, gap: 1.5 }}>
						<Box sx={{ flex: 1 }}>
							<Typography variant='caption' sx={FIELD_LABEL_SX}>
								Приоритет создаваемой заявки
							</Typography>
							<Controller
								name='priority'
								control={control}
								render={({ field }) => (
									<TextField
										{...field}
										select
										fullWidth
										value={field.value || 'medium'}
										onChange={e => field.onChange(e.target.value)}
									>
										{(Object.keys(PRIORITY_MAP) as Priority[]).map(value => (
											<MenuItem key={value} value={value}>
												{PRIORITY_MAP[value].label}
											</MenuItem>
										))}
									</TextField>
								)}
							/>
						</Box>

						<Box sx={{ flex: 1 }}>
							<Typography variant='caption' sx={FIELD_LABEL_SX}>
								Срок выполнения, дней
							</Typography>
							<Controller
								name='dueDays'
								control={control}
								render={({ field }) => (
									<TextField
										{...field}
										fullWidth
										type='number'
										placeholder='Из категории'
										value={Number(field.value) === 0 ? '' : field.value}
										onChange={event =>
											field.onChange(Math.max(0, Math.trunc(Number(event.target.value || 0))))
										}
										slotProps={{
											htmlInput: { min: 0 },
											input: {
												endAdornment: (
													<InputAdornment position='end'>
														<Typography sx={{ fontSize: '12px', color: '#6b7280' }}>
															дн.
														</Typography>
													</InputAdornment>
												),
											},
										}}
									/>
								)}
							/>
						</Box>
					</Box>

					<ToggleField<IEquipmentTypePeriodicTaskDTO>
						name='sumAheadAndDue'
						title='Суммировать аванс и срок'
						description={checked => {
							if (checked) {
								return aheadDays > 0 && due > 0
									? `Включено. Заявка создаётся за ${aheadDays} дн. до плана и получает срок ${due} дн. сверх этого, итого ${aheadDays + due} дн. от создания.`
									: 'Срок = плановая дата + срок выше: окно от создания заявки равно аванс + срок.'
							}
							return aheadDays > 0 && due > 0
								? `Сейчас срок заявки — плановая дата, срок ${due} дн. не применяется. Включите, чтобы срок отсчитывался после аванса.`
								: 'Если заявка создаётся заранее, срок выполнения будет плановой датой, а не «создание + срок»'
						}}
					/>
				</Box>
			</Collapse>
		</Box>
	)
}
