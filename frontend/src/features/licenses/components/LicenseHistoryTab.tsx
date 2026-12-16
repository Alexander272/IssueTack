import { type FC, useMemo, type ElementType } from 'react'
import { Box, Stack, Typography } from '@mui/material'
import { ArrowRightIcon, ArrowRightLeftIcon, ClockIcon, LinkIcon, ScissorsIcon, Undo2Icon, UserPlusIcon } from 'lucide-mui'
import dayjs from 'dayjs'

import { Loader } from '@/components/Fallback/Loader'
import { useGetActivityLogsQuery } from '@/features/tasks/modules/activity/activityApiSlice'
import type { IActivityLog } from '@/features/tasks/types/activity'
import { getDate, getDayLabel } from '@/utils/date'
import { pluralize } from '@/utils/plural'
import type { ILicenseAssignment } from '../types/license'
import { licenseHolderLabel } from '../utils/licenseStatus'

type Props = {
	licenseId: string
	assignments: ILicenseAssignment[]
}

// Визуальная грамматика — как HistoryTimeline оборудования/ActivityTimeline
// заявок: группировка по дням с липкими заголовками, рейл с иконкой события,
// актор жирным, время справа, значения — чипами «было → стало».
// Глаголы истории — от «закреплена за»: существительное «держатель» в интерфейсе
// не используем (для сервера/ноутбука звучит чужеродно), кто именно — видно по чипам.
const ACTION_META: Record<string, { phrase: string; Icon: ElementType; color: string }> = {
	assigned: { phrase: 'закрепил за', Icon: UserPlusIcon, color: '#16a34a' },
	returned: { phrase: 'открепил', Icon: Undo2Icon, color: '#64748b' },
	transferred: { phrase: 'перезакрепил за', Icon: ArrowRightLeftIcon, color: '#2563eb' },
	holder_linked: { phrase: 'уточнил, за кем закреплена', Icon: LinkIcon, color: '#8b5cf6' },
	split: { phrase: 'разделил выдачу', Icon: ScissorsIcon, color: '#8b5cf6' },
}

// Окончание «на две/три/четыре»: слова до четырёх, дальше цифрой — без существительного.
const splitCountLabel = (n: number): string => (n === 2 ? 'две' : n === 3 ? 'три' : n === 4 ? 'четыре' : `${n}`)

type Value = { label: string; color: string }
type Entry = {
	id: string
	date: string
	Icon: ElementType
	color: string
	actor?: string
	action: string
	from?: Value
	// Массив — сгруппированная пакетная операция (несколько держателей в одной строке).
	to?: Value | Value[]
	note?: string
	// Ключ группировки соседних записей: действие + актор + минута. Только у
	// assigned/returned — пакеты выдачи/импорта пишут по строке на держателя.
	groupKey?: string
}

// Вкладка «История» карточки лицензии: хронология выдач из журнала активности
// (кто · когда · кому). Записи пишет бэкенд в тех же транзакциях, что и сами
// операции; здесь только читаем и раскладываем снапшоты человеческим текстом.
// Рендерится под правом activity_log:read (гейт — в модалке).
export const LicenseHistoryTab: FC<Props> = ({ licenseId, assignments }) => {
	const { data, isLoading } = useGetActivityLogsQuery({ entityId: licenseId })

	const holderByAssignmentId = useMemo(() => {
		const map = new Map<string, string>()
		assignments.forEach(a => map.set(a.id, licenseHolderLabel(a)))
		return map
	}, [assignments])

	const entries = useMemo<Entry[]>(() => {
		const holderLabel = (log: IActivityLog): string | undefined => {
			const snap = log.newValues ?? {}
			const fromSnap = snap.holder && snap.holder !== 'none' ? snap.holder : undefined
			const assignmentId = snap.assignmentId ?? log.oldValues?.assignmentId
			return fromSnap ?? (assignmentId ? holderByAssignmentId.get(assignmentId) : undefined)
		}

		const noteOf = (log: IActivityLog): string | undefined => {
			const snap = log.newValues ?? {}
			const parts: string[] = []

			const seats = Number(snap.seats)
			if (Number.isFinite(seats) && seats > 1) {
				parts.push(`${seats} ${pluralize(seats, ['место', 'места', 'мест'])}`)
			}
			if (snap.site && snap.site !== 'none') parts.push(snap.site)

			// Импорт/форма могут датировать выдачу задним числом: момент записи
			// журнала — createdAt, дата выдачи из снапшота — отдельно, если разошлись.
			if (log.action === 'assigned' && snap.assignedAt) {
				const assignedDay = dayjs(snap.assignedAt).format('YYYY-MM-DD')
				const loggedDay = dayjs(log.createdAt).format('YYYY-MM-DD')
				if (assignedDay !== loggedDay) parts.push(`выдача датирована ${getDate(snap.assignedAt)}`)
			}
			if (snap.comment) parts.push(`«${snap.comment}»`)

			return parts.length > 0 ? parts.join(' · ') : undefined
		}

		const mapped = [...(data?.data ?? [])]
			.filter(log => log.action in ACTION_META)
			.sort((a, b) => b.createdAt.localeCompare(a.createdAt))
			.map(log => {
				const meta = ACTION_META[log.action]
				const snap = log.newValues ?? {}
				const holder = holderLabel(log) ?? '—'
				const entry: Entry = {
					id: log.id,
					date: log.createdAt,
					Icon: meta.Icon,
					color: meta.color,
					actor: log.changedByName || undefined,
					action: meta.phrase,
					note: noteOf(log),
					groupKey:
						log.action === 'assigned' || log.action === 'returned'
							? `${log.action}|${log.changedBy}|${dayjs(log.createdAt).format('YYYY-MM-DD HH:mm')}`
							: undefined,
				}
				switch (log.action) {
					case 'transferred':
						entry.from = { label: snap.fromHolder ?? holder, color: '#64748b' }
						entry.to = { label: snap.toHolder ?? '—', color: meta.color }
						break
					case 'holder_linked':
						entry.from = { label: log.oldValues?.holder ?? holder, color: '#94a3b8' }
						entry.to = { label: snap.holder ?? holder, color: meta.color }
						break
					case 'split': {
						entry.from = { label: log.oldValues?.holder ?? holder, color: '#94a3b8' }
						const parts = (snap.holders ?? holder)
							.split(',')
							.map(part => part.trim())
							.filter(Boolean)
						entry.to = parts.map(label => ({ label, color: meta.color }))
						entry.action = `разделил выдачу на ${splitCountLabel(parts.length)}`
						break
					}
					default:
						entry.to = { label: holder, color: meta.color }
				}
				return entry
			})

		// Пакетная выдача/импорт пишут по записи на держателя в одну минуту —
		// соседние записи одного актора и действия показываем одной строкой
		// с несколькими чипами держателей («выдал: A, B, C»), а не простынёй
		// одинаковых строк. Держатели внутри группы — в хронологическом порядке.
		const grouped: Entry[] = []
		mapped.forEach(entry => {
			const prev = grouped[grouped.length - 1]
			if (entry.groupKey && prev?.groupKey === entry.groupKey && prev.to && entry.to) {
				const prevTos = Array.isArray(prev.to) ? prev.to : [prev.to]
				const nextTos = Array.isArray(entry.to) ? entry.to : [entry.to]
				prev.to = [...prevTos, ...nextTos]
				if (entry.note && entry.note !== prev.note) {
					prev.note = prev.note ? `${prev.note} · ${entry.note}` : entry.note
				}
				return
			}
			grouped.push(entry)
		})
		grouped.forEach(entry => {
			if (Array.isArray(entry.to)) {
				entry.to.reverse()
				// Групповая выдача читается целиком: «закрепил за 9» + чипы имён ниже.
				if (entry.groupKey?.startsWith('assigned|')) {
					entry.action = `закрепил за ${entry.to.length}`
				}
			}
		})
		return grouped
	}, [data, holderByAssignmentId])

	const days = useMemo(() => {
		const groups: { day: string; items: Entry[] }[] = []
		entries.forEach(entry => {
			const day = dayjs(entry.date).format('YYYY-MM-DD')
			const last = groups[groups.length - 1]
			if (last && last.day === day) last.items.push(entry)
			else groups.push({ day, items: [entry] })
		})
		return groups
	}, [entries])

	if (isLoading) {
		return (
			<Box sx={{ py: 6, display: 'flex', justifyContent: 'center' }}>
				<Loader />
			</Box>
		)
	}

	if (entries.length === 0) {
		return (
			<Box sx={{ py: 8, textAlign: 'center', color: '#9ca3af' }}>
				<ClockIcon sx={{ fontSize: 40, mb: 1, opacity: 0.5 }} />
				<Typography variant='body2'>Истории выдач пока нет</Typography>
			</Box>
		)
	}

	return (
		<Stack spacing={2}>
			{days.map(group => (
				<Box key={group.day}>
					{/* Липкий заголовок дня — как в HistoryTimeline оборудования. */}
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
						<Typography sx={{ fontSize: 12, fontWeight: 700, color: '#64748b', whiteSpace: 'nowrap' }}>
							{getDayLabel(group.day)}
						</Typography>
						<Box sx={{ flex: 1, height: '1px', bgcolor: '#eef2f6' }} />
					</Box>
					<Stack>
						{group.items.map((entry, i) => (
							<TimelineRow key={entry.id} entry={entry} last={i === group.items.length - 1} />
						))}
					</Stack>
				</Box>
			))}
		</Stack>
	)
}

const TimelineRow: FC<{ entry: Entry; last: boolean }> = ({ entry, last }) => (
	<Box sx={{ display: 'flex', gap: 1.5 }}>
		<Box sx={{ display: 'flex', flexDirection: 'column', alignItems: 'center', width: 32, flexShrink: 0 }}>
			<Box
				sx={{
					width: 32,
					height: 32,
					borderRadius: '50%',
					bgcolor: `${entry.color}1a`,
					color: entry.color,
					display: 'flex',
					alignItems: 'center',
					justifyContent: 'center',
					flexShrink: 0,
				}}
			>
				<entry.Icon sx={{ fontSize: 15 }} />
			</Box>
			{!last && <Box sx={{ flex: 1, width: '1px', bgcolor: '#e5e7eb', my: 0.5 }} />}
		</Box>

		<Box sx={{ flex: 1, minWidth: 0, pb: last ? 1.5 : 2.5 }}>
			<Box sx={{ display: 'flex', alignItems: 'baseline', justifyContent: 'space-between', gap: 1 }}>
				<Typography sx={{ fontSize: 14, color: '#374151' }}>
					{entry.actor && (
						<Box component='span' sx={{ fontWeight: 600, color: '#1f2937' }}>
							{entry.actor}{' '}
						</Box>
					)}
					{entry.action}
				</Typography>
				<Typography sx={{ fontSize: 12, color: '#9ca3af', whiteSpace: 'nowrap', fontVariantNumeric: 'tabular-nums' }}>
					{dayjs(entry.date).format('HH:mm')}
				</Typography>
			</Box>

			{(entry.from || entry.to) && (
				<Box sx={{ display: 'flex', alignItems: 'center', gap: 0.75, mt: 0.75, flexWrap: 'wrap' }}>
					{entry.from && <ValueChip value={entry.from} strike />}
					{entry.from && entry.to && <ArrowRightIcon sx={{ fontSize: 14, color: '#9ca3af' }} />}
					{Array.isArray(entry.to)
						? entry.to.map((value, i) => <ValueChip key={`${value.label}-${i}`} value={value} />)
						: entry.to && <ValueChip value={entry.to} />}
				</Box>
			)}

			{entry.note && <Typography sx={{ fontSize: 12, color: '#6b7280', mt: 0.5 }}>{entry.note}</Typography>}
		</Box>
	</Box>
)

const ValueChip: FC<{ value: Value; strike?: boolean }> = ({ value, strike }) => (
	<Box
		component='span'
		sx={{
			display: 'inline-flex',
			alignItems: 'center',
			px: 1,
			py: 0.25,
			borderRadius: '999px',
			fontSize: 12,
			fontWeight: 500,
			bgcolor: `${value.color}1a`,
			color: value.color,
			border: '1px solid',
			borderColor: `${value.color}33`,
			textDecoration: strike ? 'line-through' : 'none',
			overflowWrap: 'anywhere',
		}}
	>
		{value.label}
	</Box>
)
