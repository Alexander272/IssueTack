import type { FC } from 'react'
import { Box, FormControlLabel, InputAdornment, Radio, RadioGroup, TextField, Typography } from '@mui/material'
import { Controller, type Control } from 'react-hook-form'

import type { EquipmentOperation, IEquipmentOperationTaskDTO } from '../../../types/equipment'
import { OPERATION_GROUPS, OPERATION_OPTIONS, type OperationOption } from './types'

type Props = {
	value: EquipmentOperation
	onChange: (option: OperationOption | null) => void
	control: Control<IEquipmentOperationTaskDTO>
}

// Выбор события карточками по группам: событийные — сразу после операции,
// срочные — за указанное в карточке число дней. Карточки работают до ~8
// вариантов; дальше выбор стоит заменить на двухшаговый (группа → вариант)
// или Autocomplete с группировкой — данные опций (group/daysLabel) к этому
// готовы, компонент останется точкой замены.
export const OperationCards: FC<Props> = ({ value, onChange, control }) => (
	<RadioGroup
		value={value}
		onChange={e => onChange(OPERATION_OPTIONS.find(option => option.value === e.target.value) ?? null)}
	>
		{OPERATION_GROUPS.map(group => (
			<Box key={group.value} sx={{ mb: 1.5 }}>
				<Typography sx={{ fontSize: '12px', fontWeight: 600, color: '#6b7280', mb: 0.75 }}>
					{group.label}
				</Typography>
				<Box
					sx={{
						display: 'grid',
						gridTemplateColumns: { xs: '1fr', sm: '1fr 1fr' },
						gap: 1,
					}}
				>
					{OPERATION_OPTIONS.filter(option => option.group === group.value).map(option => {
						const Icon = option.Icon
						const selected = value === option.value
						return (
							<FormControlLabel
								key={option.value}
								value={option.value}
								control={<Radio size='small' sx={{ mt: '2px', alignSelf: 'flex-start', mr: 1 }} />}
								sx={{
									m: 0,
									alignItems: 'flex-start',
									borderRadius: '10px',
									border: '1px solid',
									borderColor: selected ? '#0432a5' : '#e5e7eb',
									bgcolor: selected ? '#e6edff' : '#fff',
									pr: 1.5,
									pl: 0.5,
									py: 1,
									'&:hover': { bgcolor: selected ? '#e6edff' : '#f9fafb' },
								}}
								label={
									<Box sx={{ display: 'flex', gap: 1, alignItems: 'center' }}>
										<Icon sx={{ fontSize: 18, color: '#6b7280', mt: '4px', flexShrink: 0 }} />
										<Box sx={{ minWidth: 0 }}>
											<Typography sx={{ fontWeight: 600, fontSize: '14px', color: '#111827' }}>
												{option.label}
											</Typography>
											<Typography sx={{ fontSize: '12px', color: '#6b7280', lineHeight: 1.4 }}>
												{option.description}
											</Typography>
											{selected && option.group === 'deadline' && (
												<Box
													sx={{
														display: 'flex',
														alignItems: 'center',
														gap: 0.75,
														mt: 1,
														flexWrap: 'wrap',
													}}
												>
													<Typography sx={{ fontSize: '12px', color: '#374151' }}>
														Создавать за
													</Typography>
													<Controller
														name='daysBefore'
														control={control}
														render={({ field: daysField }) => (
															<TextField
																{...daysField}
																size='small'
																type='number'
																value={daysField.value ?? 0}
																onChange={event =>
																	daysField.onChange(
																		Math.max(
																			0,
																			Math.trunc(Number(event.target.value || 0)),
																		),
																	)
																}
																sx={{ width: 84 }}
																slotProps={{
																	htmlInput: { min: 0 },
																	input: {
																		endAdornment: (
																			<InputAdornment position='end'>
																				<Typography
																					sx={{
																						fontSize: '12px',
																						color: '#6b7280',
																					}}
																				>
																					дн.
																				</Typography>
																			</InputAdornment>
																		),
																	},
																}}
															/>
														)}
													/>
													<Typography sx={{ fontSize: '12px', color: '#6b7280' }}>
														{option.daysLabel}
													</Typography>
												</Box>
											)}
										</Box>
									</Box>
								}
							/>
						)
					})}
				</Box>
			</Box>
		))}
	</RadioGroup>
)
