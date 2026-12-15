import { type FC, type ReactNode, useState } from 'react'
import { Autocomplete, Box, Button, Divider, Stack, TextField, Typography } from '@mui/material'
import { KeyRoundIcon } from 'lucide-mui'
import dayjs from 'dayjs'

import { Loader } from '@/components/Fallback/Loader'
import { getDate } from '@/utils/date'
import { useGetLicenseKeyHistoryQuery, useLogLicenseKeyRevealMutation } from '../licensesApiSlice'
import { useGetActivityLogsQuery } from '@/features/tasks/modules/activity/activityApiSlice'
import { useAppSelector } from '@/hooks/redux'
import { getIsManager, getUserId } from '@/features/user/userSlice'
import { softButtonSx } from './detailConsts'
import { DetailCard } from './DetailCard'
import { SecretValue } from './SecretValue'

// Бэкенд без license:write отдаёт оба ключа маской из восьми точек.
const isMaskedKey = (value: string) => value === '••••••••'
const COMPROMISED_REASON = 'Компрометация предыдущего ключа'

type Props = {
	licenseId: string
	// Текущий ключ лицензии — первый элемент таймлайна: история смен читается
	// от актуального значения вниз.
	currentKey?: string
	currentKeyMasked?: boolean
	// Дата создания лицензии — запасная дата установки текущего ключа, когда
	// смен ещё не было (при сменах дата берётся из свежей записи истории).
	currentKeySince?: string
	// Дата окончания лицензии — правый край периода текущего ключа.
	currentKeyUntil?: string | null
	canWrite?: boolean
	// «Заменить ключ» открывает форму редактирования лицензии (поле ключа там).
	onReplaceKey?: () => void
}

const minusDay = (iso: string) => {
	const d = new Date(iso)
	d.setDate(d.getDate() - 1)
	return d.toISOString()
}

// Вкладка истории ключей — таймлайн смен при продлении: текущий ключ первым
// (с периодом действия), ниже прежние пары «старый → новый» с причиной,
// автором и периодом. Смена фиксируется при правке лицензии (сервис пишет
// строку в той же транзакции). Без license:write бэкенд отдаёт ключи маской.
// Внизу — журнал просмотров/копирований из аудита (key_revealed/key_copied).
export const LicenseKeyHistoryTab: FC<Props> = ({
	licenseId,
	currentKey,
	currentKeyMasked,
	currentKeySince,
	currentKeyUntil,
	canWrite,
	onReplaceKey,
}) => {
	const { data, isLoading } = useGetLicenseKeyHistoryQuery(licenseId)
	const history = data?.data ?? []
	const [logKeyReveal] = useLogLicenseKeyRevealMutation()
	const [reasonFilter, setReasonFilter] = useState('all')
	const userId = useAppSelector(getUserId)
	// Журнал просмотров — только менеджеру реалма и выше: метаданные доступа
	// к секретам не нужны рядовым holder'ам license:write.
	const isManager = useAppSelector(getIsManager)
	const { data: logsData } = useGetActivityLogsQuery({ entityId: licenseId }, { skip: !isManager })

	const logSecret = (action: 'revealed' | 'copied') => logKeyReveal({ id: licenseId, field: 'licenseKey', action })

	const reasons = Array.from(new Set(history.map(e => e.reason).filter((r): r is string => Boolean(r))))
	const reasonOptions = [
		{ id: 'all', name: 'Все причины' },
		...reasons.map(reason => ({ id: reason, name: reason })),
	]
	const visibleEntries = history
		.map((entry, index) => ({ entry, index }))
		.filter(({ entry }) => reasonFilter === 'all' || entry.reason === reasonFilter)

	const rangeText = (start: string | null | undefined, end: string | null | undefined, isCurrent = false) => {
		if (start && end) return isCurrent ? `с ${getDate(start)} · до ${getDate(end)}` : `${getDate(start)} – ${getDate(end)}`
		if (start) return isCurrent ? `с ${getDate(start)}` : getDate(start)
		if (end) return `до ${getDate(end)}`
		return ''
	}
	const currentRange = rangeText(history[0]?.createdAt ?? currentKeySince, currentKeyUntil, true)
	const entryRange = (index: number) =>
		rangeText(history[index + 1]?.createdAt ?? currentKeySince, minusDay(history[index].createdAt))

	const revealLogs = [...(logsData?.data ?? [])]
		.filter(l => l.action === 'key_revealed' || l.action === 'key_copied')
		.sort((a, b) => b.createdAt.localeCompare(a.createdAt))

	if (isLoading) {
		return (
			<Box sx={{ py: 6, display: 'flex', justifyContent: 'center' }}>
				<Loader />
			</Box>
		)
	}

	const timelineItem = (key: string, content: ReactNode, isCurrent: boolean, showLine: boolean) => (
		<Box key={key} sx={{ display: 'flex', gap: 1.5 }}>
			<Box sx={{ display: 'flex', flexDirection: 'column', alignItems: 'center', pt: 1.75 }}>
				<Box
					sx={{
						width: 10,
						height: 10,
						borderRadius: '50%',
						flexShrink: 0,
						bgcolor: isCurrent ? '#6366f1' : '#cbd5e1',
						border: '2px solid #fff',
						boxShadow: '0 0 0 1px #e2e8f0',
					}}
				/>
				{showLine && <Box sx={{ width: 2, flexGrow: 1, bgcolor: '#e2e8f0', mt: 0.5 }} />}
			</Box>
			<Box sx={{ flexGrow: 1, minWidth: 0 }}>{content}</Box>
		</Box>
	)

	const cardSx = {
		display: 'flex',
		alignItems: 'center',
		gap: 1.5,
		px: 2,
		py: 1.5,
		border: '1px solid #e9eef5',
		borderRadius: '12px',
		flexWrap: 'wrap',
	} as const

	const badgeSx = (kind: 'inactive' | 'compromised') =>
		({
			display: 'inline-flex',
			alignItems: 'center',
			px: 1,
			py: 0.25,
			borderRadius: '999px',
			fontSize: 11,
			fontWeight: 600,
			whiteSpace: 'nowrap',
			bgcolor: kind === 'compromised' ? '#fee2e2' : '#f1f5f9',
			color: kind === 'compromised' ? '#b91c1c' : '#64748b',
		}) as const

	return (
		<Stack spacing={2}>
			<DetailCard
				title='История ключей'
			action={
				canWrite && onReplaceKey ? (
					<Button
						size='small'
						startIcon={<KeyRoundIcon sx={{ fontSize: 14 }} />}
						onClick={onReplaceKey}
						sx={softButtonSx}
					>
						{currentKey ? 'Заменить ключ' : 'Указать ключ'}
					</Button>
				) : undefined
			}
		>
			{currentKey || history.length > 0 ? (
				<>
					<Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 2, flexWrap: 'wrap', mb: 2 }}>
						<Typography
							variant='caption'
							sx={{ fontWeight: 600, color: 'text.secondary', textTransform: 'uppercase', letterSpacing: 0.4 }}
						>
							Хронология
						</Typography>
						{reasons.length > 1 && (
							<Autocomplete
								options={reasonOptions}
								getOptionLabel={option => option.name}
								getOptionKey={option => option.id}
								isOptionEqualToValue={(o, v) => o.id === v.id}
								value={reasonOptions.find(o => o.id === reasonFilter) ?? reasonOptions[0]}
								onChange={(_e, value) => setReasonFilter(value?.id ?? 'all')}
								sx={{ width: 220 }}
								renderInput={params => <TextField {...params} placeholder='Все причины' />}
							/>
						)}
					</Box>

					<Stack spacing={1.25}>
						{currentKey &&
							timelineItem(
								'current',
								<Box sx={{ ...cardSx, bgcolor: '#f8fafc' }}>
									<Box sx={{ flexGrow: 1, minWidth: 220 }}>
										<Typography sx={{ fontSize: 14, fontWeight: 600 }}>Текущий ключ</Typography>
										<SecretValue
											value={currentKey}
											masked={currentKeyMasked}
											maskTail
											withLabels
											onReveal={() => logSecret('revealed')}
											onCopy={() => logSecret('copied')}
										/>
										{history[0] && (
											<Typography sx={{ fontSize: 12, color: '#64748b', mt: 0.5 }}>
												{[
													history[0].reason && `Причина: ${history[0].reason}`,
													history[0].changedByName && `Сменил: ${history[0].changedByName}`,
												]
													.filter(Boolean)
													.join(' · ')}
											</Typography>
										)}
									</Box>
									{currentRange && (
										<Typography variant='body2' sx={{ color: '#6b7280', whiteSpace: 'nowrap' }}>
											{currentRange}
										</Typography>
									)}
								</Box>,
								true,
								visibleEntries.length > 0,
							)}
						{visibleEntries.map(({ entry, index }, i) =>
							timelineItem(
								entry.id,
								<Box sx={cardSx}>
									<Box sx={{ flexGrow: 1, minWidth: 220 }}>
										<Box sx={{ display: 'flex', alignItems: 'center', gap: 1, flexWrap: 'wrap' }}>
											<Typography sx={{ fontSize: 14, fontWeight: 600 }}>Прежний ключ</Typography>
											<Box component='span' sx={badgeSx(entry.reason === COMPROMISED_REASON ? 'compromised' : 'inactive')}>
												{entry.reason === COMPROMISED_REASON ? 'Скомпрометирован' : 'не действует'}
											</Box>
										</Box>
										{/* Прежний ключ один: пара «старый → новый» дублировала бы
										    его же как текущий/следующий элемент таймлайна. */}
										<Box sx={{ mt: 0.5 }}>
											<SecretValue
												value={entry.oldKey}
												masked={isMaskedKey(entry.oldKey)}
												maskTail
												withLabels
												onReveal={() => logSecret('revealed')}
												onCopy={() => logSecret('copied')}
											/>
										</Box>
										{(entry.reason || entry.changedByName) && (
											<Typography sx={{ fontSize: 12, color: '#64748b', mt: 0.5 }}>
												{[
													entry.reason && `Причина: ${entry.reason}`,
													entry.changedByName && `Сменил: ${entry.changedByName}`,
												]
													.filter(Boolean)
													.join(' · ')}
											</Typography>
										)}
									</Box>
									<Typography variant='body2' sx={{ color: '#6b7280', whiteSpace: 'nowrap' }}>
										{entryRange(index)}
									</Typography>
								</Box>,
								false,
								i < visibleEntries.length - 1,
							),
						)}
					</Stack>

					{visibleEntries.length === 0 && history.length > 0 && (
						<Typography variant='body2' sx={{ color: '#6b7280', mt: 2 }}>
							По этой причине смен не было.
						</Typography>
					)}
					{currentKey && history.length === 0 && (
						<Typography variant='body2' sx={{ color: '#6b7280', mt: 2 }}>
							Ключ ещё ни разу не менялся. Смена при продлении запишется сюда автоматически.
						</Typography>
					)}
				</>
			) : (
				<Typography variant='body2' sx={{ color: '#6b7280' }}>
					Ключ ещё не указан. Смена при продлении запишется сюда автоматически.
				</Typography>
			)}

			</DetailCard>

			{/* Журнал просмотров — отдельной карточкой ниже истории: это про
			    доступ к секретам, а не про сами ключи. Только менеджер реалма+. */}
			{isManager && revealLogs.length > 0 && (
				<DetailCard title={`Журнал просмотров (${revealLogs.length})`}>
					<Stack divider={<Divider />}>
						{revealLogs.slice(0, 10).map(log => (
							<Typography key={log.id} sx={{ py: 1, fontSize: 13, color: '#374151' }}>
								{`${dayjs(log.createdAt).format('DD.MM.YYYY HH:mm')} · ${
									log.changedBy === userId ? 'Вы' : log.changedByName || '—'
								} — ${log.action === 'key_copied' ? 'скопирован' : 'показан'} ${
									log.newValues?.field === 'password' ? 'пароль' : 'ключ'
								}`}
							</Typography>
						))}
					</Stack>
					{revealLogs.length > 10 && (
						<Typography variant='caption' sx={{ color: '#6b7280', display: 'block', mt: 1 }}>
							Показаны последние 10 из {revealLogs.length}
						</Typography>
					)}
				</DetailCard>
			)}
		</Stack>
	)
}
