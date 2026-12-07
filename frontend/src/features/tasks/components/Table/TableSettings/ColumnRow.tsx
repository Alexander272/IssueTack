import { Box, Checkbox, FormControlLabel, Tooltip, Typography } from '@mui/material'
import { CheckIcon, LockIcon } from 'lucide-mui'

import { isColumnLocked, type TaskTableSettings } from '../tableSettings'
import type { ColumnWidthStep, TaskColumn, TaskColumnField } from '../taskView'
import { WidthStepper } from './WidthStepper'
import { BoxStyles } from './styles'

interface Props {
	column: TaskColumn
	settings: TaskTableSettings
	isHidden: boolean
	isLastVisible: boolean
	onToggle: (field: TaskColumnField, value: boolean) => void
	onWidthChange: (field: TaskColumnField, value: ColumnWidthStep) => void
}

export const ColumnRow = ({ column, settings, isHidden, isLastVisible, onToggle, onWidthChange }: Props) => {
	const locked = isColumnLocked(column.field)
	const isAuto = column.field === 'title'

	return (
		<Box sx={{ display: 'flex', alignItems: 'center', gap: 1, minWidth: 0 }}>
			<FormControlLabel
				disabled={locked}
				sx={{ flex: 1, minWidth: 0, m: 0 }}
				label={
					<Box sx={{ display: 'flex', alignItems: 'center', gap: 0.5 }}>
						<Typography sx={{ fontSize: 13 }}>{column.label}</Typography>
						{locked && (
							<Tooltip title='Колонку нельзя скрыть'>
								<LockIcon sx={{ fontSize: 13, color: '#9ca3af' }} />
							</Tooltip>
						)}
					</Box>
				}
				control={
					<Checkbox
						checked={!isHidden}
						disabled={locked || isLastVisible}
						onChange={e => onToggle(column.field, e.target.checked)}
						sx={{
							p: 0,
							mr: 2,
							ml: 1,
							'&:hover .custom-checkbox-box': {
								borderColor: 'primary.main',
							},
						}}
						icon={<Box className='custom-checkbox-box' sx={BoxStyles} />}
						checkedIcon={
							<Box className='custom-checkbox-box' sx={BoxStyles}>
								<CheckIcon sx={{ fontSize: 14 }} color={locked ? 'disabled' : 'primary'} />
							</Box>
						}
					/>
				}
			/>

			{isAuto ? (
				<Tooltip title='Занимает всё свободное место'>
					<Box
						sx={{
							width: 114,
							flexShrink: 0,
							textAlign: 'center',
							border: '1px dashed #d1d5db',
							borderRadius: '8px',
							py: 0.5,
							fontSize: 12.5,
							color: '#6b7280',
						}}
					>
						Авто
					</Box>
				</Tooltip>
			) : (
				<WidthStepper
					value={settings.widthSteps[column.field as keyof typeof settings.widthSteps] ?? 0}
					disabled={isHidden}
					onChange={value => onWidthChange(column.field, value)}
				/>
			)}
		</Box>
	)
}
