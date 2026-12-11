import { useState, type FC } from 'react'
import { Box, Collapse, InputAdornment, MenuItem, TextField, Typography } from '@mui/material'
import { ChevronDownIcon } from 'lucide-mui'
import { Controller, useFormContext, useWatch } from 'react-hook-form'

import type { IEquipmentOperationTaskDTO } from '../../../types/equipment'
import type { Priority } from '@/features/tasks/types/task'
import { PRIORITY_MAP } from '@/features/tasks/constants/taskMaps'
import { Field } from '../PeriodicTaskDialog/Field'

// Секция «Дополнительно» правила автоматической задачи: приоритет и срок
// создаваемой заявки. В свёрнутом виде заголовок показывает текущие значения.
export const ExtraSection: FC = () => {
	const [open, setOpen] = useState(false)
	const { control } = useFormContext<IEquipmentOperationTaskDTO>()

	const priority = useWatch({ control, name: 'priority' })
	const dueDays = useWatch({ control, name: 'dueDays' })

	const due = Number(dueDays) || 0
	const summary = [
		priority ? PRIORITY_MAP[priority as Priority].label : 'приоритет из категории',
		due > 0 ? `срок ${due} дн.` : 'срок из категории',
	]
		.filter(Boolean)
		.join(', ')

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
				{!open && summary && (
					<Typography sx={{ ml: 'auto', fontSize: '12px', color: '#6b7280', whiteSpace: 'nowrap' }}>
						{summary}
					</Typography>
				)}
			</Box>

			<Collapse in={open}>
				<Box
					sx={{
						pt: 1,
						pb: 0.5,
						display: 'flex',
						flexDirection: { xs: 'column', sm: 'row' },
						gap: 1.5,
					}}
				>
					<Field label='Приоритет' sx={{ flex: 1 }}>
						<Controller
							name='priority'
							control={control}
							render={({ field }) => (
								<TextField
									{...field}
									select
									fullWidth
									value={field.value ?? ''}
									onChange={e => field.onChange(e.target.value)}
								>
									<MenuItem value=''>Из категории</MenuItem>
									{(Object.keys(PRIORITY_MAP) as Priority[]).map(value => (
										<MenuItem key={value} value={value}>
											{PRIORITY_MAP[value].label}
										</MenuItem>
									))}
								</TextField>
							)}
						/>
					</Field>

					<Field
						label='Срок выполнения, дней'
						sx={{ flex: 1 }}
						hint='От даты создания заявки; 0 — срок из категории'
					>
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
					</Field>
				</Box>
			</Collapse>
		</Box>
	)
}
