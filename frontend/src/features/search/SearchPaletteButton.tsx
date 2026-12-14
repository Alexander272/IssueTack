import type { FC } from 'react'
import { IconButton, InputAdornment, Tooltip } from '@mui/material'
import { ScanSearchIcon } from 'lucide-mui'

import { PermRules } from '@/features/access/constants/permissions'
import { useCheckPermissions } from '@/features/access/hooks/checkPerms'
import { OPEN_SEARCH_PALETTE_EVENT } from './types'

/**
 * Кнопка открытия глобального поиска (палитра Ctrl+K) для поля обычного поиска
 * страницы. Видна только тем, у кого есть и заявки, и оборудование: палитра
 * ищет по обоим реестрам сразу, а у остальных своё поле и так ведёт в нужный
 * реестр. Само открытие — кастомным событием на window (палитра смонтирована
 * в Layout и слушает его вместе с горячими клавишами).
 */
export const SearchPaletteButton: FC = () => {
	const canSearch = useCheckPermissions({ allOf: [PermRules.Tasks.Read, PermRules.Equipment.Read] })
	if (!canSearch) return null

	return (
		<InputAdornment position='end'>
			<Tooltip title='Глобальный поиск (Ctrl+K)'>
				<IconButton
					size='small'
					aria-label='Глобальный поиск'
					onClick={() => window.dispatchEvent(new Event(OPEN_SEARCH_PALETTE_EVENT))}
				>
					<ScanSearchIcon sx={{ fontSize: 18 }} />
				</IconButton>
			</Tooltip>
		</InputAdornment>
	)
}
