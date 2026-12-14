import { type FC } from 'react'
import { Box, Button, Chip, Stack, Typography } from '@mui/material'
import { PlayCircle } from 'lucide-mui'
import { toast } from 'react-toastify'

import { Loader } from '@/components/Fallback/Loader'
import { solidButtonSx } from './detailConsts'
import { DetailCard } from './DetailCard'
import { AppRoutes } from '@/pages/router/routes'
import { useNavigate } from 'react-router'
import type { ILicense } from '../types/license'
import { useGetLicenseRenewalTasksQuery, useRunLicenseRenewalMutation } from '../licensesApiSlice'
import { getDate } from '@/utils/date'
import { isOpenRenewalTask } from '../utils/licenseStatus'

type Props = {
	license: ILicense
	canWrite: boolean
}

/**
 * Вкладка задач на продление. Кнопка ручного запуска видна, только когда у
 * лицензии есть срок, задача не отключена на самой лицензии и открытой
 * задачи на продление нет (как «Запустить сейчас» у оборудования; закрытая
 * авто-задача без продления кнопку возвращает — вариант A).
 */
export const LicenseRenewalTab: FC<Props> = ({ license, canWrite }) => {
	const navigate = useNavigate()
	const { data, isLoading } = useGetLicenseRenewalTasksQuery(license.id)
	const [runRenewal, { isLoading: running }] = useRunLicenseRenewalMutation()
	const tasks = data?.data ?? []
	const hasOpenTask = tasks.some(isOpenRenewalTask)
	const canRunManually = canWrite && Boolean(license.expiresAt) && license.renewalTaskEnabled && !hasOpenTask

	const handleRun = async () => {
		try {
			await runRenewal(license.id).unwrap()
			toast.success('Задача на продление создана')
		} catch {
			// Ошибку уже показал apiSlice (нет настроек, задача уже открыта).
		}
	}

	if (isLoading)
		return (
			<Box sx={{ py: 6, display: 'flex', justifyContent: 'center' }}>
				<Loader />
			</Box>
		)

	return (
		<DetailCard
			title={`Задачи на продление (${tasks.length})`}
			action={
				canRunManually ? (
					<Button
						size='small'
						startIcon={<PlayCircle sx={{ fontSize: 14 }} />}
						onClick={handleRun}
						disabled={running}
						sx={solidButtonSx}
					>
						Создать задачу сейчас
					</Button>
				) : undefined
			}
		>

			{!license.expiresAt && (
				<Typography variant='body2' sx={{ color: '#6b7280', mb: 2 }}>
					Бессрочная лицензия: задача на продление не нужна.
				</Typography>
			)}
			{license.expiresAt && !license.renewalTaskEnabled && (
				<Typography variant='body2' sx={{ color: '#6b7280', mb: 2 }}>
					Автоматическая задача для этой лицензии отключена в карточке.
				</Typography>
			)}
			{hasOpenTask && (
				<Typography variant='body2' sx={{ color: '#6b7280', mb: 2 }}>
					Есть открытая задача на продление — новая сейчас не нужна.
				</Typography>
			)}

			{tasks.length === 0 ? (
				<Typography variant='body2' sx={{ color: '#6b7280' }}>
					Задач на продление ещё не создавалось. Автоматическая задача появится за N дней до
					истечения (настройка реалма во вкладке «Напоминания»).
				</Typography>
			) : (
				<Stack spacing={1.5}>
					{tasks.map(task => (
						<Box
							key={task.id}
							sx={{
								display: 'flex',
								alignItems: 'center',
								gap: 2,
								px: 2,
								py: 1.5,
								border: '1px solid #e9eef5',
								borderRadius: '12px',
								flexWrap: 'wrap',
							}}
						>
							<Box sx={{ flexGrow: 1, minWidth: 200 }}>
								<Typography variant='subtitle2' sx={{ fontWeight: 600 }}>
									{task.ticketTitle || 'Задача на продление'}
								</Typography>
								<Typography variant='body2' sx={{ color: '#6b7280' }}>
									{task.source === 'auto' ? 'Автоматически' : 'Вручную'} · создана {getDate(task.createdAt)} ·
									срок лицензии до {getDate(task.expiresAt)}
								</Typography>
							</Box>
							<Chip
								label={task.ticketStatus || 'без заявки'}
								size='small'
								variant='outlined'
								color={isOpenRenewalTask(task) ? 'primary' : 'default'}
							/>
							{task.ticketId && (
								<Button
									size='small'
									variant='text'
									sx={{ textTransform: 'none' }}
									onClick={() => navigate(AppRoutes.TaskDetail.replace(':id', task.ticketId!))}
								>
									Открыть заявку{task.ticketNumber ? ` №${task.ticketNumber}` : ''}
								</Button>
							)}
						</Box>
					))}
				</Stack>
			)}
		</DetailCard>
	)
}
