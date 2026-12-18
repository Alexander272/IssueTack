import { type ChangeEvent, type FC, useRef, useState } from 'react'
import {
	Alert,
	Box,
	Button,
	Chip,
	Dialog,
	DialogActions,
	DialogContent,
	DialogTitle,
	IconButton,
	Stack,
	Typography,
	useMediaQuery,
	useTheme,
} from '@mui/material'
import { AlertTriangleIcon, CheckIcon, FileUpIcon, InfoIcon, UploadIcon, XIcon } from 'lucide-mui'
import { toast } from 'react-toastify'

import type { IUserDepartmentImportResult, IUserDepartmentSkipRow } from '../types/department'
import { useImportUserDepartmentsMutation, useLazyGetUserDepartmentImportTemplateQuery } from '@/features/user/usersApiSlice'

type Props = {
	open: boolean
	onClose: () => void
}

// accept — форматы, которые понимает импорт: книга Excel и csv (.xls не поддерживается).
const accept = '.xlsx,.xlsm,.csv'

// Диалог импорта отделов из файла — как у лицензий: загрузка и разбор на
// сервере, после загрузки показываются итоги и причины пропуска по строкам,
// файл можно поправить и загрузить заново.
export const DepartmentImportDialog: FC<Props> = ({ open, onClose }) => {
	const theme = useTheme()
	const isMobile = useMediaQuery(theme.breakpoints.down('sm'))

	const [file, setFile] = useState<File | null>(null)
	const [result, setResult] = useState<IUserDepartmentImportResult | null>(null)
	const inputRef = useRef<HTMLInputElement>(null)

	const [importDepartments, { isLoading }] = useImportUserDepartmentsMutation()
	const [getTemplate, { isFetching: isTemplateLoading }] = useLazyGetUserDepartmentImportTemplateQuery()

	const selectFile = (event: ChangeEvent<HTMLInputElement>) => {
		const selected = event.target.files?.[0] ?? null
		// Сброс значения позволяет выбрать тот же файл повторно (после правки).
		event.target.value = ''
		if (!selected) return
		setFile(selected)
		setResult(null)
	}

	const closeHandler = () => {
		setFile(null)
		setResult(null)
		onClose()
	}

	const submitHandler = async () => {
		if (!file) return
		const formData = new FormData()
		formData.append('file', file)
		try {
			const response = await importDepartments(formData).unwrap()
			setResult(response.data)
			if (response.data.skipped.length === 0) {
				toast.success(`Назначено сотрудников в отделы: ${response.data.assigned}`)
			}
		} catch {
			// Текст ошибки уже показан тостом из слайса; диалог не закрываем.
		}
	}

	const processed = result ? result.assigned + result.skipped.length : 0

	return (
		<Dialog
			open={open}
			onClose={closeHandler}
			fullWidth
			fullScreen={isMobile}
			maxWidth='md'
			slotProps={{
				paper: {
					sx: {
						borderRadius: { xs: 0, sm: '16px' },
						maxHeight: { xs: 'none', sm: '90vh' },
					},
				},
			}}
		>
			<DialogTitle
				component='div'
				sx={{
					m: 0,
					px: { xs: 1.5, sm: 2 },
					py: 2,
					display: 'flex',
					justifyContent: 'space-between',
					alignItems: 'flex-start',
				}}
			>
				<Stack>
					<Typography variant='h6' sx={{ fontWeight: 'bold' }}>
						Импорт отделов
					</Typography>
					<Typography variant='caption' component='p' sx={{ color: 'text.secondary' }}>
						Назначение отделов сотрудникам из файла Excel или CSV
					</Typography>
				</Stack>
				<IconButton onClick={closeHandler} sx={{ color: 'text.secondary' }}>
					<XIcon sx={{ fontSize: 18 }} />
				</IconButton>
			</DialogTitle>

			<DialogContent dividers sx={{ px: { xs: 1.5, sm: 3 }, py: 2 }}>
				<Stack spacing={2}>
					<Alert
						severity='info'
						icon={<InfoIcon sx={{ fontSize: 20 }} />}
						sx={{ alignItems: 'center', '& .MuiAlert-message': { width: '100%' } }}
					>
						<Stack
							direction={{ xs: 'column', sm: 'row' }}
							spacing={1}
							sx={{ alignItems: { sm: 'center' }, justifyContent: 'space-between' }}
						>
							<Typography variant='body2'>
								Обязательные колонки: сотрудник (Email, Логин или ФИО) и Отдел. Площадка необязательна:
								без неё отдел создастся с площадкой сотрудника. Отделы, которых ещё нет, будут созданы
								автоматически.
							</Typography>
							<Button
								size='small'
								onClick={() => getTemplate()}
								disabled={isTemplateLoading}
								sx={{ textTransform: 'none', flexShrink: 0 }}
							>
								<FileUpIcon sx={{ fontSize: 16, mr: 1 }} />
								Скачать шаблон
							</Button>
						</Stack>
					</Alert>

					{!result && (
						<Box
							sx={{
								display: 'flex',
								flexDirection: { xs: 'column', sm: 'row' },
								alignItems: { sm: 'center' },
								gap: 1.5,
								p: 2,
								borderRadius: '10px',
								border: '1px dashed',
								borderColor: 'grey.400',
								bgcolor: 'grey.50',
							}}
						>
							<Box sx={{ minWidth: 0, flex: 1 }}>
								<Typography sx={{ fontSize: '0.875rem', fontWeight: 600 }}>
									{file ? file.name : 'Файл не выбран'}
								</Typography>
								<Typography variant='caption' sx={{ color: 'text.secondary' }}>
									{file ? `${(file.size / 1024).toFixed(0)} КБ · ${accept}` : 'Поддерживаются .xlsx, .xlsm и .csv'}
								</Typography>
							</Box>
							<input ref={inputRef} type='file' accept={accept} hidden onChange={selectFile} />
							<Button
								variant='outlined'
								color='inherit'
								onClick={() => inputRef.current?.click()}
								sx={{ textTransform: 'none', background: '#fff', borderColor: 'grey.400', flexShrink: 0 }}
							>
								<UploadIcon sx={{ fontSize: 16, mr: 1 }} />
								{file ? 'Заменить файл' : 'Выбрать файл'}
							</Button>
						</Box>
					)}

					{result && (
						<>
							<Stack direction='row' spacing={1} sx={{ flexWrap: 'wrap', gap: 1 }}>
								<Chip label={`Строк обработано: ${processed}`} variant='outlined' />
								<Chip
									icon={<CheckIcon sx={{ fontSize: 14 }} />}
									label={`Назначено: ${result.assigned}`}
									color='success'
									variant='outlined'
								/>
								<Chip label={`Создано отделов: ${result.createdDepartments}`} variant='outlined' />
								<Chip
									icon={<AlertTriangleIcon sx={{ fontSize: 14 }} />}
									label={`С ошибкой: ${result.skipped.length}`}
									color={result.skipped.length > 0 ? 'error' : 'default'}
									variant='outlined'
								/>
							</Stack>

							{result.skipped.length === 0 ? (
								<Alert severity='success'>Все строки импортированы.</Alert>
							) : (
								<Alert severity='warning'>
									Строки с ошибкой пропущены — остальные назначены. Исправьте их в файле и загрузите заново.
								</Alert>
							)}

							<Box
								sx={{
									maxHeight: 320,
									overflowY: 'auto',
									border: '1px solid',
									borderColor: 'grey.200',
									borderRadius: '8px',
								}}
							>
								{result.skipped.length === 0 && (
									<Typography variant='body2' sx={{ p: 2, color: 'text.secondary' }}>
										Строк с ошибками нет.
									</Typography>
								)}
								{result.skipped.map(row => (
									<ImportSkipRow key={row.row} row={row} />
								))}
							</Box>

							<Box sx={{ display: 'flex', gap: 1, flexWrap: 'wrap' }}>
								<Button
									variant='outlined'
									color='inherit'
									disabled={isLoading}
									onClick={() => {
										setFile(null)
										setResult(null)
									}}
									sx={{ textTransform: 'none', background: '#fff', borderColor: 'grey.400' }}
								>
									Загрузить ещё файл
								</Button>
								{result.skipped.length > 0 && (
									<Button
										variant='text'
										onClick={() => getTemplate()}
										disabled={isTemplateLoading}
										sx={{ textTransform: 'none' }}
									>
										<FileUpIcon sx={{ fontSize: 16, mr: 1 }} />
										Скачать шаблон
									</Button>
								)}
							</Box>
						</>
					)}
				</Stack>
			</DialogContent>

			<DialogActions
				sx={{
					justifyContent: 'space-between',
					bgcolor: 'grey.50',
					px: { xs: 1.5, sm: 2 },
					py: 2,
					flexDirection: { xs: 'column', sm: 'row' },
					alignItems: { xs: 'stretch', sm: 'center' },
					gap: { xs: 1.5, sm: 0 },
				}}
			>
				<Box sx={{ display: 'flex', alignItems: 'center', gap: 0.75, color: 'text.secondary' }}>
					<InfoIcon sx={{ fontSize: 16 }} />
					<Typography variant='body2'>У сотрудника один отдел: назначение из импорта перезаписывает предыдущее</Typography>
				</Box>

				<Box sx={{ display: 'flex', gap: 1, width: { xs: '100%', sm: 'auto' } }}>
					<Button
						type='button'
						onClick={closeHandler}
						variant='outlined'
						sx={{
							textTransform: 'none',
							color: 'text.primary',
							borderColor: 'grey.300',
							backgroundColor: 'white',
							flex: { xs: 1, sm: 'none' },
						}}
					>
						Закрыть
					</Button>
					{!result && (
						<Button
							type='button'
							variant='contained'
							disabled={!file || isLoading}
							onClick={() => void submitHandler()}
							sx={{ textTransform: 'none', px: 3, flex: { xs: 1, sm: 'none' } }}
						>
							<UploadIcon sx={{ fontSize: 18, mr: 1 }} />
							{isLoading ? 'Импортируем…' : 'Импортировать'}
						</Button>
					)}
				</Box>
			</DialogActions>
		</Dialog>
	)
}

// ImportSkipRow — одна пропущенная строка отчёта: номер строки в файле и причина.
const ImportSkipRow: FC<{ row: IUserDepartmentSkipRow }> = ({ row }) => {
	return (
		<Box
			sx={{
				display: 'flex',
				alignItems: 'flex-start',
				gap: 1.5,
				px: 1.5,
				py: 1,
				borderBottom: '1px solid',
				borderColor: 'grey.100',
				'&:last-of-type': { borderBottom: 'none' },
			}}
		>
			<Chip
				size='small'
				label={row.row}
				sx={{ minWidth: 44, flexShrink: 0, fontVariantNumeric: 'tabular-nums' }}
			/>
			<Box sx={{ minWidth: 0, flex: 1 }}>
				<Typography variant='caption' sx={{ color: 'error.main' }}>
					{row.reason}
				</Typography>
			</Box>
			<Box sx={{ flexShrink: 0, pt: 0.25 }}>
				<AlertTriangleIcon sx={{ fontSize: 18, color: 'error.main' }} />
			</Box>
		</Box>
	)
}
