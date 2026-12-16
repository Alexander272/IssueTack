import { type FC, useState } from 'react'
import {
	Autocomplete,
	Box,
	Button,
	Dialog,
	DialogActions,
	DialogContent,
	DialogTitle,
	IconButton,
	Stack,
	TextField,
	Typography,
	useMediaQuery,
	useTheme,
} from '@mui/material'
import { PlusIcon, ScissorsIcon, XIcon } from 'lucide-mui'
import { toast } from 'react-toastify'

import { pluralize } from '@/utils/plural'
import { useGetRealmUsersQuery } from '@/features/user/usersApiSlice'
import type { IUserData } from '@/features/user/types/user'
import type { ILicense, ILicenseAssignment } from '../types/license'
import { useSplitLicenseAssignmentMutation } from '../licensesApiSlice'
import { findHolderUser, splitFreeNameIntoPeople } from '../utils/holderName'
import { Field } from './Field'

type RealmUser = { id: string; lastName: string; firstName: string; username: string }

const userLabel = (u: RealmUser) => {
	const full = `${u.lastName} ${u.firstName}`.trim()
	return full ? `${full} (${u.username})` : u.username
}

type PartDraft = {
	key: number
	label: string
	user: IUserData | null
}

type Props = {
	license: ILicense
	assignment: ILicenseAssignment
	onClose: () => void
}

// Разбиение свободной выдачи из импорта на отдельных держателей: текст
// разбирается строгим правилом (сегмент целиком из «Фамилия И.О.»), каждую
// часть можно тут же привязать к сотруднику или оставить свободным именем.
// Мест на часть — по одному; итог сверяется с лимитом лицензии до отправки.
export const SplitAssignmentDialog: FC<Props> = ({ license, assignment, onClose }) => {
	const theme = useTheme()
	const isMobile = useMediaQuery(theme.breakpoints.down('sm'))
	const [splitAssignment, { isLoading }] = useSplitLicenseAssignmentMutation()
	const { data: usersData } = useGetRealmUsersQuery('all')

	const [text, setText] = useState(assignment.holderName)
	const [parts, setParts] = useState<PartDraft[] | null>(null)
	const [nextKey, setNextKey] = useState(1)

	const users = usersData?.data ?? []

	// Разбор: каждую часть пытаемся сразу сопоставить сотруднику (те же правила,
	// что у импорта — прямые ключи, фамилия+имя, инициалы; неоднозначность =
	// не подставляем). Подставленного можно поменять селектом в строке части.
	const parseText = () => {
		let key = nextKey
		const parsed = text
			.split('\n')
			.flatMap(line => splitFreeNameIntoPeople(line))
			.map(label => ({ key: key++, label, user: findHolderUser(label, users) }))
		setNextKey(key)
		setParts(parsed)
	}

	const validParts = (parts ?? []).filter(p => p.user || p.label.trim() !== '')
	const projectedUsed = license.usedSeats - assignment.seats + validParts.length
	const overLimit = license.totalSeats > 0 && projectedUsed > license.totalSeats
	const canSubmit = parts !== null && validParts.length >= 2 && !overLimit && !isLoading

	const updatePart = (key: number, patch: Partial<PartDraft>) =>
		setParts(prev => prev?.map(p => (p.key === key ? { ...p, ...patch } : p)) ?? null)

	const handleSubmit = async () => {
		if (!canSubmit) return
		await splitAssignment({
			id: license.id,
			assignmentId: assignment.id,
			body: {
				parts: validParts.map(p =>
					p.user ? { holderUserId: p.user.id } : { holderName: p.label.trim() },
				),
			},
		}).unwrap()
		toast.success(`Выдача разделена на ${validParts.length} ${pluralize(validParts.length, ['часть', 'части', 'частей'])}`)
		onClose()
	}

	return (
		<Dialog
			open
			onClose={onClose}
			fullWidth
			fullScreen={isMobile}
			maxWidth='sm'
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
				<Box>
					<Typography variant='h6' sx={{ fontWeight: 'bold' }}>
						Разбить на людей
					</Typography>
					<Typography variant='caption' component='p' sx={{ color: 'text.secondary' }}>
						Исходная выдача будет заменена отдельными по числу частей
					</Typography>
				</Box>
				<IconButton onClick={onClose} sx={{ color: 'text.secondary' }}>
					<XIcon sx={{ fontSize: 18 }} />
				</IconButton>
			</DialogTitle>

			<DialogContent dividers sx={{ display: 'flex', flexDirection: 'column', gap: 2, px: { xs: 1.5, sm: 3 }, py: 2 }}>
				<Field label='Свободное имя из импорта'>
					<TextField
						fullWidth
						multiline
						minRows={3}
						value={text}
						onChange={e => {
							setText(e.target.value)
							setParts(null)
						}}
						placeholder='Кононец В.А. Маркова М.Д. Бабин АВ.'
					/>
				</Field>
				<Box>
					<Button
						size='small'
						variant='outlined'
						startIcon={<ScissorsIcon sx={{ fontSize: 14 }} />}
						onClick={parseText}
						sx={{ textTransform: 'none' }}
					>
						Разобрать на людей
					</Button>
					{parts !== null && parts.length < 2 && (
						<Typography variant='caption' sx={{ display: 'block', mt: 1, color: 'text.secondary' }}>
							Автоматически разделить не удалось — добавьте части кнопкой ниже или отредактируйте построчно и разберите снова.
						</Typography>
					)}
				</Box>

				{parts !== null && (
					<Stack spacing={1}>
						{parts.map(part => (
							<Box key={part.key} sx={{ display: 'flex', gap: 1, alignItems: 'center' }}>
								<TextField
									size='small'
									value={part.label}
									onChange={e => updatePart(part.key, { label: e.target.value, user: null })}
									sx={{ flexGrow: 1, minWidth: 0 }}
									placeholder='Фамилия И.О.'
								/>
								<Autocomplete
									options={users}
									getOptionLabel={userLabel}
									getOptionKey={option => option.id}
									isOptionEqualToValue={(o, v) => o.id === v.id}
									value={part.user}
									onChange={(_e, value) => updatePart(part.key, { user: value })}
									noOptionsText='Нет пользователей'
									sx={{ width: { xs: 170, sm: 220 }, flexShrink: 0 }}
									renderInput={params => <TextField {...params} placeholder='Сотрудник (не обязательно)' />}
								/>
								<IconButton
									size='small'
									aria-label='Убрать часть'
									disabled={parts.length <= 1}
									onClick={() => setParts(prev => prev?.filter(p => p.key !== part.key) ?? null)}
									sx={{ color: 'text.secondary', flexShrink: 0 }}
								>
									<XIcon sx={{ fontSize: 16 }} />
								</IconButton>
							</Box>
						))}
						<Button
							size='small'
							variant='text'
							startIcon={<PlusIcon sx={{ fontSize: 14 }} />}
							onClick={() => {
								setParts(prev => [...(prev ?? []), { key: nextKey, label: '', user: null }])
								setNextKey(k => k + 1)
							}}
							sx={{ textTransform: 'none', alignSelf: 'flex-start', px: 0.5 }}
						>
							Добавить часть
						</Button>
						<Typography variant='caption' sx={{ color: overLimit ? 'error.main' : 'text.secondary' }}>
							{license.totalSeats > 0
								? overLimit
									? `Не хватает мест: станет ${projectedUsed} из ${license.totalSeats}`
									: `Мест станет: ${projectedUsed} из ${license.totalSeats}`
								: `Частей: ${validParts.length}`}
						</Typography>
					</Stack>
				)}
			</DialogContent>

			<DialogActions sx={{ justifyContent: 'space-between', bgcolor: 'grey.50', px: { xs: 1.5, sm: 2 }, py: 2 }}>
				<Button type='button' onClick={onClose} variant='outlined' sx={{ textTransform: 'none', color: 'text.primary', borderColor: 'grey.300', backgroundColor: 'white' }}>
					Отмена
				</Button>
				<Button
					variant='contained'
					disabled={!canSubmit}
					onClick={handleSubmit}
					startIcon={<ScissorsIcon sx={{ fontSize: 18 }} />}
					sx={{ textTransform: 'none', px: 3 }}
				>
					Разбить
				</Button>
			</DialogActions>
		</Dialog>
	)
}
