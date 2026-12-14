import type { FC } from 'react'
import { Box, Paper, Skeleton, Typography } from '@mui/material'

import type { IStatisticsAgeBucket, IStatisticsFirstResponse } from '../types/statistics'

const paperSx = { p: 3, border: '1px solid #e5e7eb', borderRadius: '12px', height: '100%' } as const

const CardTitle: FC<{ title: string; subtitle: string }> = ({ title, subtitle }) => (
	<Box sx={{ mb: 2 }}>
		<Typography variant='h6' sx={{ fontWeight: 600, lineHeight: 1.25 }}>
			{title}
		</Typography>
		<Typography sx={{ fontSize: '0.8125rem', color: '#6b7280', mt: 0.5 }}>{subtitle}</Typography>
	</Box>
)

const AGE_BUCKET_COLORS = ['#16a34a', '#ca8a04', '#ea580c', '#dc2626']

type AgeBucketsCardProps = {
	buckets: IStatisticsAgeBucket[]
	isLoading: boolean
	// Клик по корзине — drill-down: список заявок, стоящих за корзиной.
	onBucketClick?: (bucket: IStatisticsAgeBucket) => void
}

// Возраст активных заявок корзинами: «где залежалось» одним взглядом.
// Снимок на сейчас (период фильтра не применяется — иначе старшая корзина
// обрезалась бы его длиной).
export const AgeBucketsCard: FC<AgeBucketsCardProps> = ({ buckets, isLoading, onBucketClick }) => {
	const max = Math.max(0, ...buckets.map(b => b.count))

	return (
		<Paper sx={paperSx} elevation={0}>
			<CardTitle title='Возраст активных заявок' subtitle='Сейчас · по дате создания' />
			{isLoading ? (
				<Skeleton variant='rectangular' height={120} />
			) : (
				<Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5 }}>
					{buckets.map((bucket, i) => (
						<Box
							key={bucket.label}
							onClick={onBucketClick ? () => onBucketClick(bucket) : undefined}
							sx={{
								display: 'flex',
								alignItems: 'center',
								gap: 1.5,
								borderRadius: 1,
								px: 0.5,
								...(onBucketClick
									? { cursor: 'pointer', '&:hover': { bgcolor: '#f9fafb' } }
									: {}),
							}}
						>
							<Typography sx={{ width: 72, flexShrink: 0, fontSize: '0.8125rem', color: '#374151' }}>
								{bucket.label}
							</Typography>
							<Box sx={{ flex: 1, height: 18, bgcolor: '#f3f4f6', borderRadius: '999px', overflow: 'hidden' }}>
								<Box
									sx={{
										height: '100%',
										bgcolor: AGE_BUCKET_COLORS[i] ?? '#6b7280',
										borderRadius: '999px',
										width: max > 0 ? `${Math.round((bucket.count / max) * 100)}%` : '0%',
										transition: 'width 0.3s ease',
									}}
								/>
							</Box>
							<Typography sx={{ width: 44, flexShrink: 0, textAlign: 'right', fontWeight: 600, fontSize: '0.875rem' }}>
								{bucket.count}
							</Typography>
						</Box>
					))}
				</Box>
			)}
		</Paper>
	)
}

const formatHours = (hours: number): string =>
	hours >= 48 ? `${(hours / 24).toFixed(1)} дн.` : `${Math.round(hours)} ч`

type FirstResponseCardProps = {
	firstResponse?: IStatisticsFirstResponse
	isLoading: boolean
}

// Время первой реакции: от создания до первого перехода из «Новой» в работу
// (in_progress/pending/on_hold/resolved) по журналу активности; заявки без
// такого перехода и в активном статусе — счётчик «без реакции».
export const FirstResponseCard: FC<FirstResponseCardProps> = ({ firstResponse, isLoading }) => {
	const metrics: { label: string; value: string; accent?: boolean }[] = [
		{ label: 'Медиана первой реакции', value: firstResponse ? formatHours(firstResponse.medianHours) : '—' },
		{ label: 'Средняя первая реакция', value: firstResponse ? formatHours(firstResponse.avgHours) : '—' },
		{ label: 'Отреагировано заявок', value: String(firstResponse?.responded ?? 0) },
		{
			label: 'Активных без реакции',
			value: String(firstResponse?.unrespondedActive ?? 0),
			accent: (firstResponse?.unrespondedActive ?? 0) > 0,
		},
	]

	return (
		<Paper sx={paperSx} elevation={0}>
			<CardTitle title='Первая реакция' subtitle='Первый уход из «Новой» в работу · по заявкам периода' />
			{isLoading ? (
				<Skeleton variant='rectangular' height={120} />
			) : (
				<Box sx={{ display: 'grid', gridTemplateColumns: 'repeat(2, 1fr)', gap: 2 }}>
					{metrics.map(metric => (
						<Box key={metric.label} sx={{ bgcolor: '#f9fafb', borderRadius: '8px', px: 2, py: 1.5 }}>
							<Typography variant='caption' sx={{ color: '#6b7280', display: 'block' }}>
								{metric.label}
							</Typography>
							<Typography
								variant='subtitle1'
								sx={{ fontWeight: 600, color: metric.accent ? '#dc2626' : '#111827' }}
							>
								{metric.value}
							</Typography>
						</Box>
					))}
				</Box>
			)}
		</Paper>
	)
}
