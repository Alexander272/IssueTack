import { useRef, type FC } from 'react'
import { Box, Button, Checkbox, FormControlLabel, MenuItem, TextField, Typography } from '@mui/material'
import { PauseIcon, PlayIcon, SaveIcon } from 'lucide-mui'
import { Controller, useFormContext, useWatch } from 'react-hook-form'

import { CategoryField } from '@/components/FormFields'
import { Switch } from '@/components/Switch/Switch'
import { DAY_PRESETS, TASK_DESCRIPTION_ID, TASK_TITLE_ID, TEMPLATE_VARIABLES, type FormValues } from './types'

interface Props {
	saving: boolean
	isDirty: boolean
	onSave: () => void
	onReset: () => void
}

export const RenewalSettingsForm: FC<Props> = ({ saving, isDirty, onSave, onReset }) => {
	const { control, register, setValue, getValues } = useFormContext<FormValues>()
	const [enabledValue, daysBeforeValue] = useWatch({ control, name: ['enabled', 'daysBefore'] })
	const lastFocusedFieldRef = useRef<'title' | 'description'>('description')

	// Вставка токена в поле, которое было последним в фокусе (курсор — на месте вставки).
	const insertVariable = (token: string) => {
		const fieldName = lastFocusedFieldRef.current
		const element = document.getElementById(fieldName === 'title' ? TASK_TITLE_ID : TASK_DESCRIPTION_ID) as
			| HTMLInputElement
			| HTMLTextAreaElement
			| null
		const current = getValues(fieldName) ?? ''
		const start = element?.selectionStart ?? current.length
		const end = element?.selectionEnd ?? current.length
		setValue(fieldName, current.slice(0, start) + token + current.slice(end), { shouldDirty: true })
		requestAnimationFrame(() => {
			element?.focus()
			element?.setSelectionRange(start + token.length, start + token.length)
		})
	}

	const dayPresetSx = (active: boolean) =>
		({
			textTransform: 'none',
			fontSize: 11,
			fontWeight: 500,
			height: 24,
			px: 1,
			minWidth: 0,
			borderRadius: '6px',
			border: '1px solid',
			borderColor: active ? '#93c5fd' : '#e2e8f0',
			bgcolor: active ? '#eff6ff' : '#fff',
			color: active ? '#2563eb' : '#475569',
			'&:hover': { bgcolor: active ? '#eff6ff' : '#f8fafc' },
		}) as const

	return (
		<Box sx={{ bgcolor: '#fff', border: '1px solid #e5e7eb', borderRadius: '12px', boxShadow: '0 1px 2px 0 rgba(0,0,0,0.05)', overflow: 'hidden' }}>
			<Box sx={{ px: 2, py: 1.5, bgcolor: '#f9fafb', borderBottom: '1px solid #e5e7eb', display: 'flex', alignItems: 'center', gap: 2 }}>
				<Box sx={{ width: 40, height: 40, borderRadius: '8px', bgcolor: enabledValue ? '#dbeafe' : '#f3f4f6', display: 'flex', alignItems: 'center', justifyContent: 'center', flexShrink: 0 }}>
					{enabledValue ? <PlayIcon sx={{ fontSize: 18, color: '#2563eb' }} /> : <PauseIcon sx={{ fontSize: 18, color: '#6b7280' }} />}
				</Box>
				<Box sx={{ flexGrow: 1, minWidth: 0 }}>
					<Typography variant='subtitle2' sx={{ fontWeight: 600, color: '#374151' }}>Задача на продление</Typography>
					<Typography variant='caption' sx={{ color: '#6b7280' }}>Автоматическое создание заявки до истечения срока лицензии</Typography>
				</Box>
				<Box component='span' sx={{ display: 'inline-flex', alignItems: 'center', px: 1.25, py: 0.375, borderRadius: '999px', bgcolor: enabledValue ? '#dcfce7' : '#e2e8f0', color: enabledValue ? '#15803d' : '#475569', fontSize: 12, fontWeight: 600, whiteSpace: 'nowrap', flexShrink: 0 }}>
					{enabledValue ? 'Включено' : 'Выключено'}
				</Box>
			</Box>

			<Box component='form' onSubmit={onSave} noValidate sx={{ display: 'flex', flexDirection: 'column' }}>
				<Box sx={{ p: 2.5, display: 'flex', flexDirection: 'column', gap: 2.25 }}>
					{/* Мастер-тумблер в затенённом блоке — как в мокапе. */}
					<Box sx={{ display: 'flex', alignItems: 'center', gap: 1.5, p: 1.5, borderRadius: '10px', bgcolor: '#f8fafc', border: '1px solid #e2e8f0' }}>
						<Controller name='enabled' control={control} render={({ field }) => <Switch checked={field.value} onChange={e => field.onChange(e.target.checked)} />} />
						<Box>
							<Typography sx={{ fontSize: 13, fontWeight: 600, color: '#111827' }}>Создавать задачи на продление автоматически</Typography>
							<Typography sx={{ fontSize: 12, color: '#64748b' }}>Срабатывает ежедневно по расписанию для лицензий с включённой задачей в карточке</Typography>
						</Box>
					</Box>

					{/* Поля недоступны при выключенном правиле (полупрозрачно, как в мокапе). */}
					<Box sx={{ display: 'flex', flexDirection: 'column', gap: 2, opacity: enabledValue ? 1 : 0.48, pointerEvents: enabledValue ? 'auto' : 'none', transition: 'opacity 0.2s ease' }}>
						<Box sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr', sm: '1fr 1fr 1fr' }, gap: 1.5 }}>
							<Box>
								<TextField type='number' fullWidth label='За сколько дней' {...register('daysBefore', { valueAsNumber: true })} />
								<Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 0.75, mt: 1 }}>
									{DAY_PRESETS.map(days => (
										<Button key={days} type='button' size='small' onClick={() => setValue('daysBefore', days, { shouldDirty: true })} sx={dayPresetSx(daysBeforeValue === days)}>
											{days} дн.
										</Button>
									))}
								</Box>
							</Box>
							<Controller name='priority' control={control} render={({ field }) => (
								<TextField select label='Приоритет задачи' value={field.value} onChange={e => field.onChange(e.target.value)}>
									<MenuItem value=''>По умолчанию категории</MenuItem>
									<MenuItem value='low'>Низкий</MenuItem>
									<MenuItem value='medium'>Средний</MenuItem>
									<MenuItem value='high'>Высокий</MenuItem>
									<MenuItem value='urgent'>Критичный</MenuItem>
								</TextField>
							)} />
							<Box><CategoryField name='categoryId' /></Box>
						</Box>

						<TextField id={TASK_TITLE_ID} label='Заголовок задачи' placeholder='Пусто — «Обновить лицензию: <название>»' onFocus={() => { lastFocusedFieldRef.current = 'title' }} {...register('title')} />

						<Box>
							<TextField id={TASK_DESCRIPTION_ID} label='Описание задачи' placeholder='Пусто — составной текст со сроком, площадкой, местами и закреплениями' multiline fullWidth minRows={4} onFocus={() => { lastFocusedFieldRef.current = 'description' }} {...register('description')} />
							<Box sx={{ display: 'flex', alignItems: 'center', flexWrap: 'wrap', gap: 0.75, mt: 1, p: '8px 10px', bgcolor: '#f8fafc', border: '1px dashed #cbd5e1', borderRadius: '8px' }}>
								<Typography sx={{ fontSize: 11, color: '#475569', mr: 0.25 }}>Вставить переменную:</Typography>
								{TEMPLATE_VARIABLES.map(token => (
									<Button key={token} type='button' size='small' onClick={() => insertVariable(token)} sx={{ textTransform: 'none', fontFamily: 'monospace', fontSize: 11, height: 24, px: 0.875, minWidth: 0, borderRadius: '5px', border: '1px solid #cbd5e1', bgcolor: '#fff', color: '#2563eb', '&:hover': { bgcolor: '#eff6ff', borderColor: '#93c5fd' } }}>
										{token}
									</Button>
								))}
							</Box>
						</Box>

						<Controller name='skipAutoRenew' control={control} render={({ field }) => (
							<FormControlLabel sx={{ m: 0 }} control={<Checkbox size='small' color='primary' checked={field.value} onChange={e => field.onChange(e.target.checked)} />} label={<Typography sx={{ fontSize: 13, color: '#475569' }}>Не создавать задачу, если у лицензии включено автопродление</Typography>} />
						)} />
					</Box>
				</Box>

				<Box sx={{ px: 2.5, py: 1.75, borderTop: '1px solid #e5e7eb', bgcolor: '#f8fafc', display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 1.5, flexWrap: 'wrap' }}>
					<Typography sx={{ fontSize: 12, color: isDirty ? '#b45309' : '#64748b' }}>
						{isDirty ? 'Есть несохранённые изменения' : 'Все изменения сохранены'}
					</Typography>
					<Box sx={{ display: 'flex', gap: 1 }}>
						<Button type='button' variant='outlined' color='inherit' disabled={!isDirty} onClick={onReset} sx={{ textTransform: 'none' }}>Отменить</Button>
						<Button type='submit' variant='contained' disabled={!isDirty || saving} startIcon={<SaveIcon sx={{ fontSize: 18 }} />} sx={{ textTransform: 'none', px: 2.5 }}>
							Сохранить изменения
						</Button>
					</Box>
				</Box>
			</Box>
		</Box>
	)
}
