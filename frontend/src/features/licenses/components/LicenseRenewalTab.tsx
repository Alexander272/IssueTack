import { type FC } from 'react'
import { Box, Button, Chip, Stack, Typography } from '@mui/material'
import { ArrowRightIcon, PlayCircle } from 'lucide-mui'
import { toast } from 'react-toastify'

import { Loader } from '@/components/Fallback/Loader'
import { softButtonSx } from './detailConsts'
import { AppRoutes } from '@/pages/router/routes'
import { useNavigate } from 'react-router'
import { TaskStatusBadge } from '@/features/tasks/components/TaskStatusBadge'
import type { TicketStatus } from '@/features/tasks/types/task'
import type { ILicense, ILicenseRenewalTask } from '../types/license'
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
	// Активная задача — сверху, завершённые — отдельной группой ниже: история
	// продлений по лицензии не тонет в одном списке. Внутри групп порядок API
	// (сначала свежие) сохраняется.
	const activeTasks = tasks.filter(isOpenRenewalTask)
	const finishedTasks = tasks.filter(task => !isOpenRenewalTask(task))
	const canRunManually = canWrite && Boolean(license.expiresAt) && license.renewalTaskEnabled && !hasOpenTask
	const hasNotes = !license.expiresAt || !license.renewalTaskEnabled || hasOpenTask

	const handleRun = async () => {
		try {
			await runRenewal(license.id).unwrap()
			toast.success('Задача на продление создана')
		} catch {
			// Ошибку уже показал apiSlice (нет настроек, задача уже открыта).
		}
	}

	// Карточка задачи: заголовок + статус-бейдж, сетка пар «поле/значение»
	// (создана, срок, исполнитель/группа, способ) и ссылка в заявку снизу.
	// Срок показываем один: задачи (он по построению равен сроку лицензии),
	// а если заявку создали без срока — срок лицензии. Вся карточка кликабельна.
	const renderTask = (task: ILicenseRenewalTask, muted: boolean) => {
		const fields = [
			{ label: 'Создана', value: getDate(task.createdAt) },
			task.ticketDueDate
				? { label: 'Срок задачи', value: getDate(task.ticketDueDate) }
				: { label: 'Срок лицензии', value: getDate(task.expiresAt) },
			task.ticketAssigneeName
				? { label: 'Исполнитель', value: task.ticketAssigneeName }
				: { label: 'Группа', value: task.ticketGroupName || '—' },
			{ label: 'Способ', value: task.source === 'auto' ? 'Автоматически' : 'Вручную' },
		]
		return (
			<Box
				key={task.id}
				onClick={
					task.ticketId ? () => navigate(AppRoutes.TaskDetail.replace(':id', task.ticketId!)) : undefined
				}
				sx={{
					border: '1px solid #e9eef5',
					borderRadius: '12px',
					bgcolor: '#fff',
					px: { xs: 1.5, sm: 2 },
					py: { xs: 1.5, sm: 1.75 },
					cursor: task.ticketId ? 'pointer' : 'default',
					opacity: muted ? 0.75 : 1,
					...(task.ticketId && { '&:hover': { bgcolor: '#f8fafc' } }),
				}}
			>
				{/* На мобильном шапка в колонку: название на всю ширину, бейдж под ним —
				    иначе длинный заголовок жмётся в узкую колонку рядом с бейджем. */}
				<Box sx={{ display: 'flex', flexDirection: { xs: 'column', sm: 'row' }, alignItems: 'flex-start', gap: { xs: 1, sm: 2 } }}>
					<Typography sx={{ flexGrow: 1, minWidth: 0, fontSize: 15, fontWeight: 600, color: '#0f172a' }}>
						{task.ticketTitle || 'Задача на продление'}
					</Typography>
					{/* На мобильном статус — плашкой на всю ширину под заголовком. */}
					<Box
						sx={{
							display: 'flex',
							flexDirection: 'column',
							alignItems: { xs: 'stretch', sm: 'flex-end' },
							gap: 0.75,
							flexShrink: 0,
							width: { xs: '100%', sm: 'auto' },
						}}
					>
						{task.ticketStatus ? (
							<TaskStatusBadge
								status={task.ticketStatus as TicketStatus}
								sx={{ width: { xs: '100%', sm: 'auto' }, justifyContent: 'center' }}
							/>
						) : (
							<Chip label='без заявки' size='small' variant='outlined' sx={{ width: { xs: '100%', sm: 'auto' } }} />
						)}
					</Box>
				</Box>
				<Box
					sx={{
						display: 'grid',
						gridTemplateColumns: { xs: '1fr 1fr', sm: 'repeat(5, 1fr)' },
						gap: { xs: 1.5, sm: 2 },
						mt: 0.5,
					}}
				>
					{fields.map(field => (
						<Box key={field.label} sx={{ minWidth: 0 }}>
							<Typography sx={{ fontSize: 12, color: '#64748b' }}>{field.label}</Typography>
							<Typography sx={{ fontSize: 14, fontWeight: 500, color: '#111827', overflowWrap: 'anywhere', fontVariantNumeric: 'tabular-nums' }}>
								{field.value}
							</Typography>
						</Box>
					))}

					{task.ticketId && (
						<Button
							size='small'
							variant='text'
							endIcon={<ArrowRightIcon sx={{ fontSize: 14 }} />}
							onClick={() => navigate(AppRoutes.TaskDetail.replace(':id', task.ticketId!))}
							sx={{
								textTransform: 'none',
								px: 0.5,
								py: 0,
								minHeight: 0,
								// На мобильном ссылка — кнопкой на всю ширину строки сетки.
								gridColumn: { xs: '1 / -1', sm: 'auto' },
								justifySelf: { xs: 'stretch', sm: 'start' },
								width: { xs: '100%', sm: 'auto' },
								justifyContent: 'center',
							}}
						>
							Открыть заявку{task.ticketNumber ? ` №${task.ticketNumber}` : ''}
						</Button>
					)}
				</Box>
			</Box>
		)
	}

	const sectionHeading = (text: string) => (
		<Typography
			variant='caption'
			sx={{
				display: 'block',
				fontWeight: 600,
				color: 'text.secondary',
				textTransform: 'uppercase',
				letterSpacing: 0.4,
				mb: 1,
			}}
		>
			{text}
		</Typography>
	)

	if (isLoading)
		return (
			<Box sx={{ py: 6, display: 'flex', justifyContent: 'center' }}>
				<Loader />
			</Box>
		)

	// Без внешней DetailCard-рамки и внутреннего заголовка секции: подпись
	// вкладки уже называет раздел, задачи — карточки-сущности в плоском списке.
	return (
		<Box>
			{(hasNotes || canRunManually) && (
				<Stack
					direction={'row'}
					sx={{ alignItems: 'flex-start', justifyContent: 'space-between', gap: 2, flexWrap: 'wrap', mb: 2 }}
				>
					<Box sx={{ flexGrow: 1, minWidth: 0 }}>
						{!license.expiresAt && (
							<Typography variant='body2' sx={{ color: '#6b7280' }}>
								Бессрочная лицензия: задача на продление не нужна.
							</Typography>
						)}
						{license.expiresAt && !license.renewalTaskEnabled && (
							<Typography variant='body2' sx={{ color: '#6b7280' }}>
								Автоматическая задача для этой лицензии отключена в карточке.
							</Typography>
						)}
						{hasOpenTask && (
							<Typography variant='body2' sx={{ color: '#6b7280' }}>
								По этой лицензии уже есть открытая задача на продление.
							</Typography>
						)}
					</Box>

					{canRunManually && (
						<Button
							size='small'
							startIcon={<PlayCircle sx={{ fontSize: 14 }} />}
							onClick={handleRun}
							disabled={running}
							sx={{ ...softButtonSx, width: { xs: '100%', sm: 'auto' } }}
						>
							Создать задачу сейчас
						</Button>
					)}
				</Stack>
			)}

			{tasks.length === 0 ? (
				<Typography variant='body2' sx={{ color: '#6b7280' }}>
					Задач на продление ещё не создавалось. Автоматическая задача появится за N дней до истечения
					(настройка реалма во вкладке «Напоминания»).
				</Typography>
			) : (
				<Stack spacing={2.5}>
					{activeTasks.length > 0 && (
						<Box>
							{finishedTasks.length > 0 && sectionHeading('Активная задача')}
							<Stack spacing={1.5}>{activeTasks.map(task => renderTask(task, false))}</Stack>
						</Box>
					)}
					{finishedTasks.length > 0 && (
						<Box>
							{sectionHeading('Завершённые')}
							<Stack spacing={1.5}>{finishedTasks.map(task => renderTask(task, true))}</Stack>
						</Box>
					)}
				</Stack>
			)}
		</Box>
	)
}
