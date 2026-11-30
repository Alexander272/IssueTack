import { type FC, useMemo, useState } from 'react'
import { Box, Stack, Typography } from '@mui/material'
import { ClockIcon } from 'lucide-mui'

import type { IEquipment } from '../../../types/equipment'
import {
	useGetEquipmentAssignmentsQuery,
	useGetEquipmentCompositionHistoryQuery,
	useGetEquipmentEventsQuery,
} from '../../../equipmentApiSlice'
import { getDayLabel } from '@/utils/date'

import { buildEntries, groupByDay } from './historyBuilder'
import { HistoryFilter } from './HistoryFilter'
import { TimelineRow } from './TimelineRow'
import type { Group } from './historyTypes'

type Props = {
	unit: IEquipment
}

// Лента истории единицы: события журнала плюс легаси-записи выдач и состава.
// Сборка записей вынесена в historyEntries (чистая функция над загруженными
// данными), здесь остаются только запросы, фильтр и группировка по дням.
export const HistoryTimeline: FC<Props> = ({ unit }) => {
	const [group, setGroup] = useState<Group | 'all'>('all')

	const { data: assignmentsData } = useGetEquipmentAssignmentsQuery(unit.id)
	// Журнал берём с запасом: обрезанный журнал не ломает ленту (не хватающая
	// операция покажется записью строки выдачи), но лишние записи лучше не
	// терять.
	const { data: eventsData } = useGetEquipmentEventsQuery({ id: unit.id, limit: 500 })
	const { data: compositionData } = useGetEquipmentCompositionHistoryQuery(unit.id, { skip: !unit.isKit })

	const entries = useMemo(
		() =>
			buildEntries({
				events: eventsData?.data ?? [],
				rows: assignmentsData?.data ?? [],
				composition: compositionData?.data ?? [],
				group,
			}),
		[assignmentsData, eventsData, compositionData, group],
	)

	const days = useMemo(() => groupByDay(entries), [entries])

	return (
		<Stack spacing={2}>
			<HistoryFilter value={group} onChange={setGroup} />

			{entries.length === 0 ? (
				<Box sx={{ py: 8, textAlign: 'center', color: '#9ca3af' }}>
					<ClockIcon sx={{ fontSize: 40, mb: 1, opacity: 0.5 }} />
					<Typography variant='body2'>Событий пока нет</Typography>
				</Box>
			) : (
				<Box>
					{days.map(([key, dayEntries]) => (
						<Box key={key}>
							{/* Липкий заголовок дня: при прокрутке видно, к какому дню
							    относится очередная запись. */}
							<Box
								sx={{
									position: 'sticky',
									top: 0,
									zIndex: 2,
									bgcolor: '#fff',
									py: 1,
									display: 'flex',
									alignItems: 'center',
									gap: 1.5,
								}}
							>
								<Typography
									sx={{ fontSize: 12, fontWeight: 700, color: '#64748b', whiteSpace: 'nowrap' }}
								>
									{getDayLabel(key)}
								</Typography>
								<Box sx={{ flex: 1, height: '1px', bgcolor: '#eef2f6' }} />
							</Box>
							<Stack>
								{dayEntries.map((e, i) => (
									<TimelineRow key={e.id} entry={e} last={i === dayEntries.length - 1} />
								))}
							</Stack>
						</Box>
					))}
				</Box>
			)}
		</Stack>
	)
}
