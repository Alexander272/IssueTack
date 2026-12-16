import { useCallback, useEffect, useMemo, useState, type FC, type KeyboardEvent as ReactKeyboardEvent } from 'react'
import {
	Box,
	CircularProgress,
	Dialog,
	DialogContent,
	InputAdornment,
	List,
	ListItemButton,
	ListItemText,
	TextField,
	Typography,
} from '@mui/material'
import { InboxIcon, MonitorIcon, SearchIcon, UsersIcon } from 'lucide-mui'
import { useNavigate } from 'react-router'

import { AppRoutes } from '@/pages/router/routes'
import { useDebounce } from '@/hooks/useDebounce'
import { STATUS_MAP } from '@/features/tasks/constants/taskMaps'
import { getEquipmentStatus, type EquipmentStatus } from '@/features/equipment/types/equipment'
import { LICENSE_STATUS_LABELS, expiringSoonLabel, licenseDaysLeft, licenseStatusOf } from '@/features/licenses/utils/licenseStatus'
import { PermRules } from '@/features/access/constants/permissions'
import { useCheckPermissions } from '@/features/access/hooks/checkPerms'
import { useGetGlobalSearchQuery } from './searchApiSlice'
import { OPEN_SEARCH_PALETTE_EVENT, type IGlobalSearchResults } from './types'

const EMPTY_RESULTS: IGlobalSearchResults = { tickets: [], equipment: [], licenses: [], people: [] }
const MIN_QUERY_LENGTH = 2

type PaletteItem = {
	key: string
	title: string
	subtitle?: string
	run: () => void
}

type PaletteGroup = {
	title: string
	items: PaletteItem[]
}

// Глобальный поиск (Ctrl/Cmd+K): заявки, оборудование и люди одним запросом.
// Выбор результата ведёт сразу в сущность (заявка, карточка оборудования по
// deep-link, список заявок человека), поэтому переход «инв. номер → единица →
// её заявки» занимает два клика вместо обхода нескольких экранов.
// Форма видна только тем, у кого есть и заявки, и оборудование (как кнопка в
// обычном поиске): остальным палитра не нужна — их реестр один. Бэкенд при
// этом всё равно гейтит каждую группу своим Enforce.
export const SearchPalette: FC = () => {
	const canSearch = useCheckPermissions({ allOf: [PermRules.Tasks.Read, PermRules.Equipment.Read] })
	if (!canSearch) return null
	return <SearchPaletteDialog />
}

const SearchPaletteDialog: FC = () => {
	const navigate = useNavigate()
	const [open, setOpen] = useState(false)
	const [query, setQuery] = useState('')
	const [activeIndex, setActiveIndex] = useState(0)

	const debouncedQuery = useDebounce(query, 200)
	const trimmed = debouncedQuery.trim()
	const searchEnabled = open && trimmed.length >= MIN_QUERY_LENGTH

	const { data, isFetching } = useGetGlobalSearchQuery(trimmed, { skip: !searchEnabled })
	const results = searchEnabled ? (data?.data ?? EMPTY_RESULTS) : EMPTY_RESULTS

	useEffect(() => {
		// По e.code, а не e.key: на русской раскладке e.key приходит как «к»,
		// и проверка по key-му букву не срабатывала (работало только после
		// переключения на английскую). KeyK — физическая позиция клавиши, от
		// раскладки не зависит. Кириллический fallback по e.key здесь противопоказан:
		// на русской раскладке физическая R — это буква «К», и проверка по e.key
		// ловила Ctrl+R / Ctrl+Shift+R (перезагрузку) вместо палитры. Shift/Alt
		// исключены: Ctrl+Shift+K — консоль браузера, а не наш хоткей.
		const onKeyDown = (e: KeyboardEvent) => {
			const isK = e.code === 'KeyK' || e.key.toLowerCase() === 'k'
			if ((e.ctrlKey || e.metaKey) && !e.shiftKey && !e.altKey && isK) {
				e.preventDefault()
				setOpen(prev => !prev)
			}
		}
		const onOpenEvent = () => setOpen(true)
		window.addEventListener('keydown', onKeyDown)
		window.addEventListener(OPEN_SEARCH_PALETTE_EVENT, onOpenEvent)
		return () => {
			window.removeEventListener('keydown', onKeyDown)
			window.removeEventListener(OPEN_SEARCH_PALETTE_EVENT, onOpenEvent)
		}
	}, [])

	const close = useCallback(() => {
		setOpen(false)
		setQuery('')
		setActiveIndex(0)
	}, [])

	const groups = useMemo<PaletteGroup[]>(() => {
		const groups: PaletteGroup[] = []

		if (results.tickets.length > 0) {
			groups.push({
				title: 'Заявки',
				items: results.tickets.map(ticket => ({
					key: `ticket-${ticket.id}`,
					title: ticket.number != null ? `№${ticket.number} · ${ticket.title}` : ticket.title,
					subtitle: STATUS_MAP[ticket.status as 'open']?.label ?? ticket.status,
					run: () => navigate(`${AppRoutes.Tasks}/${ticket.id}`),
				})),
			})
		}

		if (results.equipment.length > 0) {
			groups.push({
				title: 'Оборудование',
				items: results.equipment.map(unit => ({
					key: `equipment-${unit.id}`,
					title: unit.name,
					subtitle: [
						unit.serialNumber ? `S/N ${unit.serialNumber}` : '',
						unit.inventoryNumber ? `Инв. №${unit.inventoryNumber}` : '',
						unit.holder,
						getEquipmentStatus(unit.status as EquipmentStatus).label,
					]
						.filter(Boolean)
						.join(' · '),
					run: () => navigate(`${AppRoutes.Equipment}/${unit.id}`),
				})),
			})
		}

		if (results.licenses.length > 0) {
			groups.push({
				title: 'Лицензии',
				items: results.licenses.map(license => ({
					key: `license-${license.id}`,
					title: license.name,
					subtitle: [
						license.vendor,
						license.version,
						license.edition,
						license.externalId,
						// Лейбл expiring в общем словаре — голое состояние («Истекает скоро»,
						// отсчёт под датой в реестре), в поиске нужна полная фраза с датой.
						licenseStatusOf(license) === 'expiring' && licenseDaysLeft(license) !== null
							? expiringSoonLabel(licenseDaysLeft(license)!)
							: LICENSE_STATUS_LABELS[licenseStatusOf(license)],
					]
						.filter(Boolean)
						.join(' · '),
					run: () => navigate(`${AppRoutes.Licenses}/${license.id}`),
				})),
			})
		}

		if (results.people.length > 0) {
			groups.push({
				title: 'Люди',
				items: results.people.map(person => ({
					key: `person-${person.id}`,
					title: person.label,
					subtitle: person.username ? `@${person.username}` : undefined,
					run: () => navigate(`${AppRoutes.Tasks}?assigneeId=${person.id}`),
				})),
			})
		}

		return groups
	}, [results, navigate])

	const flatItems = useMemo(() => groups.flatMap(group => group.items), [groups])
	const clampedActive = flatItems.length > 0 ? Math.min(activeIndex, flatItems.length - 1) : 0

	const selectItem = useCallback(
		(item: PaletteItem) => {
			close()
			item.run()
		},
		[close],
	)

	const handleKeyDown = (e: ReactKeyboardEvent) => {
		if (flatItems.length === 0) return
		if (e.key === 'ArrowDown') {
			e.preventDefault()
			setActiveIndex(prev => (prev + 1) % flatItems.length)
		} else if (e.key === 'ArrowUp') {
			e.preventDefault()
			setActiveIndex(prev => (prev - 1 + flatItems.length) % flatItems.length)
		} else if (e.key === 'Enter') {
			e.preventDefault()
			const item = flatItems[clampedActive]
			if (item) selectItem(item)
		}
	}

	let runningIndex = -1

	return (
		<Dialog open={open} onClose={close} fullWidth maxWidth='sm'>
			<Box sx={{ p: 2, pb: 1 }}>
				<TextField
					autoFocus
					fullWidth
					value={query}
					onChange={e => {
						setQuery(e.target.value)
						setActiveIndex(0)
					}}
					onKeyDown={handleKeyDown}
					placeholder='Поиск: заявка, оборудование, лицензия, человек…'
					slotProps={{
						input: {
							startAdornment: (
								<InputAdornment position='start'>
									<SearchIcon sx={{ fontSize: 18 }} />
								</InputAdornment>
							),
							endAdornment: isFetching ? (
								<InputAdornment position='end'>
									<CircularProgress size={18} />
								</InputAdornment>
							) : undefined,
						},
					}}
				/>
			</Box>
			<DialogContent dividers sx={{ px: 1, py: 1, minHeight: 120 }}>
				{trimmed.length < MIN_QUERY_LENGTH ? (
					<Typography sx={{ color: 'text.secondary', fontSize: '0.875rem', p: 1 }}>
						Введите минимум {MIN_QUERY_LENGTH} символа — поиск по заявкам, оборудованию и людям.
					</Typography>
				) : flatItems.length === 0 && !isFetching ? (
					<Typography sx={{ color: 'text.secondary', fontSize: '0.875rem', p: 1 }}>Ничего не найдено</Typography>
				) : (
					groups.map(group => (
						<Box key={group.title} sx={{ mb: 1 }}>
							<Typography
								sx={{
									px: 1.5,
									pt: 0.5,
									fontSize: 11,
									fontWeight: 700,
									letterSpacing: '0.06em',
									textTransform: 'uppercase',
									color: 'text.secondary',
								}}
							>
								{group.title}
							</Typography>
							<List dense disablePadding>
								{group.items.map(item => {
									runningIndex += 1
									const index = runningIndex
									return (
										<ListItemButton
											key={item.key}
											selected={index === clampedActive}
											onMouseEnter={() => setActiveIndex(index)}
											onClick={() => selectItem(item)}
										>
											{group.title === 'Заявки' && <InboxIcon sx={{ fontSize: 18, mr: 1.5, color: 'text.secondary' }} />}
											{group.title === 'Оборудование' && (
												<MonitorIcon sx={{ fontSize: 18, mr: 1.5, color: 'text.secondary' }} />
											)}
											{group.title === 'Люди' && <UsersIcon sx={{ fontSize: 18, mr: 1.5, color: 'text.secondary' }} />}
											<ListItemText primary={item.title} secondary={item.subtitle} />
										</ListItemButton>
									)
								})}
							</List>
						</Box>
					))
				)}
			</DialogContent>
		</Dialog>
	)
}
