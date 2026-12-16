import type { FC } from 'react'
import {
	Autocomplete,
	Box,
	Button,
	Dialog,
	DialogActions,
	DialogContent,
	DialogTitle,
	IconButton,
	MenuItem,
	Stack,
	TextField,
	Typography,
	useMediaQuery,
	useTheme,
} from '@mui/material'
import { XIcon } from 'lucide-mui'

import type { ILicenseCategory } from '../../../types/license'
import type { AccessLevel, GrantDraft, SubjectType } from './types'
import { SegmentedToggleGroup } from '@/components/SegmentedToggleGroup/SegmentedToggleGroup'

interface Props {
	open: boolean
	draft: GrantDraft | null
	categories: ILicenseCategory[]
	subjectOptions: { id: string; label: string }[]
	onClose: () => void
	onChange: (draft: GrantDraft) => void
	onSubmit: () => void
}

export const GrantDialog: FC<Props> = ({ open, draft, categories, subjectOptions, onClose, onChange, onSubmit }) => {
	const theme = useTheme()
	const isMobile = useMediaQuery(theme.breakpoints.down('sm'))

	return (
		<Dialog
			open={open}
			onClose={onClose}
			fullWidth
			fullScreen={isMobile}
			maxWidth='sm'
			slotProps={{ paper: { sx: { borderRadius: { xs: 0, sm: '16px' } } } }}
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
				<Box>
					<Typography variant='h6' sx={{ fontWeight: 'bold' }}>
						Выдать доступ
					</Typography>
					<Typography variant='caption' component='p' sx={{ color: 'text.secondary' }}>
						Настройте, кто видит категорию и может менять лицензии в ней
					</Typography>
				</Box>
				<IconButton onClick={onClose} sx={{ color: 'text.secondary' }}>
					<XIcon sx={{ fontSize: 18 }} />
				</IconButton>
			</DialogTitle>

			<DialogContent dividers sx={{ px: { xs: 1.5, sm: 3 }, py: 2.5 }}>
				<Stack spacing={2}>
					<TextField
						select
						label='Категория'
						size='small'
						value={draft?.categoryId ?? ''}
						onChange={e => draft && onChange({ ...draft, categoryId: e.target.value })}
						fullWidth
					>
						{categories.map(c => (
							<MenuItem key={c.id} value={c.id}>
								{c.name}
							</MenuItem>
						))}
					</TextField>

					<TextField
						select
						label='Кому выдать'
						size='small'
						value={draft?.subjectType ?? 'group'}
						onChange={e =>
							draft && onChange({ ...draft, subjectType: e.target.value as SubjectType, subjectId: '' })
						}
						fullWidth
					>
						<MenuItem value='group'>Группа</MenuItem>
						<MenuItem value='user'>Пользователь</MenuItem>
					</TextField>

					<Autocomplete
						size='small'
						options={subjectOptions}
						value={subjectOptions.find(o => o.id === (draft?.subjectId ?? '')) ?? null}
						onChange={(_e, v) => draft && onChange({ ...draft, subjectId: v?.id ?? '' })}
						getOptionLabel={o => o.label}
						isOptionEqualToValue={(o, v) => o.id === v.id}
						renderInput={params => (
							<TextField
								{...params}
								label={draft?.subjectType === 'user' ? 'Пользователь' : 'Группа'}
								placeholder={
									draft?.subjectType === 'user'
										? 'Начните вводить имя...'
										: 'Начните вводить название...'
								}
							/>
						)}
						noOptionsText='Ничего не найдено'
					/>

					<Box>
						<Typography sx={{ fontSize: 13, color: '#475569', mb: 1 }}>Уровень доступа</Typography>
						<SegmentedToggleGroup<AccessLevel>
							value={draft?.level ?? 'write'}
							onChange={v => draft && onChange({ ...draft, level: v })}
							ariaLabel='Уровень доступа'
							options={[
								{ value: 'read', label: 'Только чтение' },
								{ value: 'write', label: 'Чтение и запись' },
							]}
						/>
						<Typography sx={{ fontSize: 12, color: '#94a3b8', mt: 1 }}>
							«Запись» включает просмотр. Нажмите на существующее правило в таблице, чтобы быстро
							переключить уровень.
						</Typography>
					</Box>
				</Stack>
			</DialogContent>

			<DialogActions sx={{ bgcolor: 'grey.50', px: { xs: 1.5, sm: 2 }, py: 2 }}>
				<Button
					onClick={onClose}
					variant='outlined'
					sx={{ textTransform: 'none', color: 'text.primary', borderColor: 'grey.300' }}
				>
					Отмена
				</Button>
				<Button
					variant='contained'
					onClick={onSubmit}
					disabled={!draft?.categoryId || !draft?.subjectId}
					sx={{ textTransform: 'none', px: 3 }}
				>
					Сохранить
				</Button>
			</DialogActions>
		</Dialog>
	)
}
