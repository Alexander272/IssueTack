import type { FC } from 'react'
import { Alert, LinearProgress, Stack, Typography } from '@mui/material'
import { UsersIcon } from 'lucide-mui'

import type { IMattermostBroadcastJob } from '@/features/realms/types/mattermost'

interface BroadcastReportProps {
	job: IMattermostBroadcastJob
	all: boolean
}

// BroadcastReport показывает ход фоновой рассылки и её итог. Пока задача
// выполняется — прогресс, после завершения — отчёт с причинами неудач.
export const BroadcastReport: FC<BroadcastReportProps> = ({ job, all }) => {
	if (job.status === 'running') {
		const percent = job.total > 0 ? Math.round((job.processed / job.total) * 100) : 0
		return (
			<Stack spacing={1}>
				<Typography variant='body2'>
					Отправка сообщений: {job.processed} из {job.total}
				</Typography>
				<LinearProgress variant='determinate' value={percent} sx={{ borderRadius: 1 }} />
				<Typography variant='caption' color='text.secondary'>
					Рассылка идёт в фоне: страницу можно закрыть, сообщения продолжат отправляться.
				</Typography>
			</Stack>
		)
	}

	return (
		<Alert severity={job.failed === 0 ? 'success' : 'warning'} sx={{ borderRadius: '12px' }}>
			<Typography variant='body2'>
				Доставлено: {job.sent} из {job.total}
				{job.failed > 0 ? `, не удалось: ${job.failed}` : ''}
			</Typography>
			{job.failures.length > 0 && (
				<Stack component='ul' sx={{ m: 0, pl: 2 }}>
					{job.failures.map(failure => (
						<Typography component='li' variant='caption' key={failure.userId}>
							{failure.name || 'получатель'}: {failure.reason}
						</Typography>
					))}
				</Stack>
			)}
			{job.failed === 0 && all && (
				<Typography
					variant='caption'
					sx={{ display: 'flex', alignItems: 'center', gap: 0.5, mt: 0.5 }}
				>
					<UsersIcon sx={{ fontSize: 14 }} />
					Сообщение отправлено всем пользователям с учётной записью Mattermost.
				</Typography>
			)}
		</Alert>
	)
}
