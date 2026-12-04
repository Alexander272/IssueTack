import type { FC } from 'react'
import { Box, Typography } from '@mui/material'
import { CalendarClockIcon, InfoIcon } from 'lucide-mui'
import { useFormContext, useWatch } from 'react-hook-form'

import type { IEquipmentOperationTaskDTO } from '../../../types/equipment'
import { pluralize } from '@/utils/plural'
import { OPERATION_OPTIONS, isTimeBasedOperation } from './types'

// Живая сводка условия: когда именно появится заявка и что берётся у единицы.
// Повторяет по смыслу PeriodSummary периодических задач, но без расчёта дат:
// условие задаётся не периодом, а сроком в самой единице/выдаче.
export const OperationSummary: FC = () => {
	const { control } = useFormContext<IEquipmentOperationTaskDTO>()
	const [operation, days] = useWatch({ control, name: ['operation', 'daysBefore'] })

	const option = OPERATION_OPTIONS.find(item => item.value === operation)
	const d = Math.max(0, Number(days) || 0)
	const timeBased = isTimeBasedOperation(operation)

	let text = 'Заявка будет создаваться сразу после операции с оборудованием.'
	if (operation === 'assign') {
		text = 'Заявка будет создаваться сразу после выдачи оборудования сотруднику.'
	} else if (operation === 'unassign') {
		text = 'Заявка будет создаваться сразу после возврата оборудования на склад.'
	} else if (operation === 'service_life_expiring') {
		text = `Заявка появится за ${d} ${pluralize(d, ['день', 'дня', 'дней'])} до даты «Срок эксплуатации до».`
	} else if (operation === 'return_due_expiring') {
		text = `Заявка появится за ${d} ${pluralize(d, ['день', 'дня', 'дней'])} до срока возврата по открытой выдаче.`
	}

	const Icon = timeBased ? CalendarClockIcon : (option?.Icon ?? InfoIcon)

	return (
		<Box
			sx={{
				mt: 1,
				display: 'flex',
				alignItems: 'flex-start',
				gap: 1.5,
				borderRadius: '8px',
				px: 2,
				py: 1.5,
				border: '1px solid #bfdbfe',
				bgcolor: '#f0f7ff',
				color: 'text.primary',
			}}
		>
			<Icon sx={{ fontSize: 17, flexShrink: 0, mt: '2px', color: '#2563eb' }} />

			<Box sx={{ minWidth: 0, flex: 1 }}>
				<Typography sx={{ fontSize: '13px', lineHeight: 1.4 }}>{text}</Typography>
				<Box
					sx={{
						mt: 1,
						pt: 1,
						borderTop: '1px solid rgba(59, 130, 246, 0.2)',
						display: 'flex',
						flexDirection: 'column',
						gap: 0.35,
					}}
				>
					<Typography sx={{ color: '#6b7280', fontSize: '12px', lineHeight: 1.4 }}>
						• Площадка заявки берётся у оборудования
					</Typography>
					<Typography sx={{ color: '#6b7280', fontSize: '12px', lineHeight: 1.4 }}>
						• Правило срабатывает только для своего реалма и активных единиц
					</Typography>
				</Box>
			</Box>
		</Box>
	)
}
