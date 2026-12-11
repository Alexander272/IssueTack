import { useCallback, useEffect, useMemo, useRef, useState, type ChangeEvent, type FC } from 'react'
import {
	Box,
	Button,
	CircularProgress,
	FormControlLabel,
	IconButton,
	Radio,
	RadioGroup,
	Stack,
	Typography,
} from '@mui/material'
import { PaperclipIcon, SendIcon, XIcon } from 'lucide-mui'
import { toast } from 'react-toastify'

import type { IFetchError } from '@/app/types/error'
import { SelectWithFilter, type Option } from '@/components/SelectWithFilter/SelectWithFilter'
import type { IMattermostBroadcastJob } from '@/features/realms/types/mattermost'
import {
	useGetMattermostRecipientsQuery,
	useLazyGetMattermostMessageQuery,
	useSendMattermostMessageMutation,
} from '@/features/realms/realmsApiSlice'
import { clipboardFiles } from '@/utils/clipboardFiles'
import { NotificationSectionCard } from '../shared/NotificationSectionCard'
import { MarkdownField } from './MarkdownField'
import { BroadcastReport } from './BroadcastReport'

// Ограничения совпадают с бэкендом (BroadcastMaxFiles): больше пяти вложений
// сервис всё равно отклонит, поэтому не даём выбрать лишние в интерфейсе.
const MAX_FILES = 5

const formatSize = (bytes: number) => {
	if (bytes < 1024) return `${bytes} Б`
	if (bytes < 1024 * 1024) return `${Math.round(bytes / 1024)} КБ`
	return `${(bytes / (1024 * 1024)).toFixed(1)} МБ`
}

interface BroadcastTabProps {
	realmId: string
}

// Вкладка «Рассылка»: произвольное сообщение от бота Mattermost в личные диалоги.
// Получателю нужна учётная запись Mattermost — остальные попадают в отчёт о неудаче.
export const BroadcastTab: FC<BroadcastTabProps> = ({ realmId }) => {
	const { data } = useGetMattermostRecipientsQuery(realmId, { skip: !realmId })
	const [send, { isLoading }] = useSendMattermostMessageMutation()
	const [fetchJob] = useLazyGetMattermostMessageQuery()

	const fileInput = useRef<HTMLInputElement>(null)
	// Черновик на момент запуска: если за время рассылки автор начал править
	// новое сообщение, завершение старой задачи не должно его стереть.
	const sentDraft = useRef<{ text: string; files: File[]; recipients: Option[] } | null>(null)
	const [text, setText] = useState('')
	const [all, setAll] = useState(true)
	const [recipients, setRecipients] = useState<Option[]>([])
	const [files, setFiles] = useState<File[]>([])
	const [jobId, setJobId] = useState<string | null>(null)
	const [job, setJob] = useState<IMattermostBroadcastJob | null>(null)

	const isRunning = job?.status === 'running'

	const options = useMemo(
		() => (data?.data ?? []).map(user => ({ id: user.id, label: `${user.name} (${user.username})` })),
		[data],
	)
	const canSend =
		!isLoading && !isRunning && text.trim().length > 0 && (all || recipients.length > 0)

	// Прогресс фоновой рассылки: опрашиваем задачу, пока она не завершится.
	// Черновик очищаем только при полном успехе: при частичном сбое автор видит
	// отчёт и может повторить отправку тем же составом.
	useEffect(() => {
		if (!jobId) return

		let cancelled = false
		let timer: ReturnType<typeof setTimeout> | undefined

		const poll = async () => {
			try {
				const response = await fetchJob({ realmId, jobId }, false).unwrap()
				if (cancelled) return
				setJob(response.data)
				if (response.data.status === 'running') {
					timer = setTimeout(poll, 1000)
					return
				}
				if (response.data.failed === 0) {
					const draft = sentDraft.current
					setText(current => (draft && current === draft.text ? '' : current))
					setFiles(current => (draft && current === draft.files ? [] : current))
					setRecipients(current => (draft && current === draft.recipients ? [] : current))
				}
			} catch (error) {
				if (cancelled) return
				const fetchError = error as IFetchError
				toast.error(fetchError.data?.message ?? 'Не удалось получить отчёт о рассылке')
				setJob(null)
				setJobId(null)
			}
		}

		poll()
		return () => {
			cancelled = true
			if (timer) clearTimeout(timer)
		}
	}, [jobId, realmId, fetchJob])

	const addFiles = useCallback((picked: File[]) => {
		setFiles(prev => {
			const merged = [...prev]
			for (const file of picked) {
				if (merged.length >= MAX_FILES) break
				// Один и тот же файл, выбранный дважды, — это дубль в сообщении.
				// lastModified различает два скриншота с одинаковыми именем и
				// размером: у них он разный, а у одного файла — совпадает.
				if (
					merged.some(
						item =>
							item.name === file.name &&
							item.size === file.size &&
							item.lastModified === file.lastModified,
					)
				) {
					continue
				}
				merged.push(file)
			}
			return merged
		})
	}, [])

	const selectFiles = (event: ChangeEvent<HTMLInputElement>) => {
		addFiles(Array.from(event.target.files ?? []))
		// Сбрасываем input, иначе выбор того же файла повторно не вызовет событие.
		event.target.value = ''
	}

	// Ctrl+V с картинкой/файлом из буфера: вложения кладутся в тот же список, что
	// и выбранные с диска. Текстовую вставку не трогаем (файлов в буфере нет).
	useEffect(() => {
		const onPaste = (event: ClipboardEvent) => {
			const pasted = clipboardFiles(event)
			if (!pasted) return
			event.preventDefault()
			addFiles(pasted)
		}

		window.addEventListener('paste', onPaste)
		return () => window.removeEventListener('paste', onPaste)
	}, [addFiles])

	// Удаляем по самому объекту, а не по имени: два скриншота могут называться
	// одинаково (image.png), и удаление по имени убрало бы оба.
	const removeFile = (target: File) => setFiles(prev => prev.filter(file => file !== target))

	const onSend = async () => {
		setJob(null)
		setJobId(null)
		sentDraft.current = { text, files, recipients }
		try {
			const response = await send({
				realmId,
				dto: { text, all, recipients: recipients.map(option => option.id), files },
			}).unwrap()
			// Сервер вернул задачу: пока рассылка идёт, интерфейс показывает
			// прогресс, а отчёт подтягивает опрос по её id.
			setJob(response.data)
			setJobId(response.data.id)
		} catch (error) {
			const fetchError = error as IFetchError
			toast.error(fetchError.data?.message ?? 'Не удалось отправить сообщение')
		}
	}

	return (
		<NotificationSectionCard
			title='Рассылка в Mattermost'
			subtitle='Произвольное сообщение от имени бота в личные диалоги пользователей области'
			icon={SendIcon}
		>
			<Box sx={{ p: 3 }}>
				<Stack spacing={2}>
					<MarkdownField value={text} onChange={setText} />

					<RadioGroup row value={all ? 'all' : 'selected'} onChange={e => setAll(e.target.value === 'all')}>
						<FormControlLabel
							value='all'
							control={<Radio size='small' />}
							label='Все пользователи области'
						/>
						<FormControlLabel
							value='selected'
							control={<Radio size='small' />}
							label='Выбранные пользователи'
						/>
					</RadioGroup>

					{!all && (
						<SelectWithFilter
							placeholder='Выберите пользователей'
							values={recipients}
							options={options}
							onChange={setRecipients}
						/>
					)}

					<Stack direction='row' spacing={1} sx={{ alignItems: 'center', flexWrap: 'wrap' }}>
						<Button
							onClick={() => fileInput.current?.click()}
							variant='outlined'
							disabled={files.length >= MAX_FILES}
							sx={{ textTransform: 'none', borderRadius: '8px' }}
							startIcon={<PaperclipIcon sx={{ fontSize: 16 }} />}
						>
							Прикрепить файлы
						</Button>
						<Typography variant='caption' color='text.secondary'>
							до {MAX_FILES} файлов · или вставьте из буфера (Ctrl+V)
						</Typography>
						<input ref={fileInput} type='file' multiple hidden onChange={selectFiles} />
					</Stack>

					{files.length > 0 && (
						<Stack spacing={0.5}>
							{files.map(file => (
								<Stack
									key={`${file.name}-${file.size}-${file.lastModified}`}
									direction='row'
									spacing={1}
									sx={{
										alignItems: 'center',
										bgcolor: 'action.hover',
										borderRadius: '8px',
										px: 1,
										py: 0.5,
									}}
								>
									<Typography variant='body2' sx={{ flex: 1, wordBreak: 'break-all' }}>
										{file.name}
									</Typography>
									<Typography variant='caption' color='text.secondary'>
										{formatSize(file.size)}
									</Typography>
									<IconButton
										size='small'
										onClick={() => removeFile(file)}
										aria-label='Убрать файл'
									>
										<XIcon sx={{ fontSize: 16 }} />
									</IconButton>
								</Stack>
							))}
						</Stack>
					)}

					<Button
						onClick={onSend}
						variant='contained'
						disabled={!canSend}
						sx={{ alignSelf: 'flex-start', textTransform: 'none', px: 3 }}
						startIcon={
							isLoading || isRunning ? (
								<CircularProgress size={16} />
							) : (
								<SendIcon sx={{ fontSize: 16 }} />
							)
						}
					>
						{isRunning ? 'Отправка…' : all ? 'Отправить всем' : 'Отправить выбранным'}
					</Button>

					{job && <BroadcastReport job={job} all={all} />}
				</Stack>
			</Box>
		</NotificationSectionCard>
	)
}
