import type { FC } from 'react'
import { Box, Button, Typography } from '@mui/material'
import { FileKeyIcon, InboxIcon, PlusIcon } from 'lucide-mui'

import { solidButtonSx } from '../detailConsts'

type Props = {
	// Реестр пуст целиком (не результат фильтров): текст и кнопка создания —
	// фильтровать нечего, подсказка про фильтры была бы ложью.
	registryEmpty?: boolean
	canAdd?: boolean
	onAdd?: () => void
}

// Пустые состояния списка лицензий: общие для таблицы и мобильных карточек.
export const EmptyState: FC<Props> = ({ registryEmpty, canAdd, onAdd }) =>
	registryEmpty ? (
		<Box sx={{ display: 'flex', flexDirection: 'column', alignItems: 'center', gap: 0.5 }}>
			<FileKeyIcon sx={{ fontSize: 36, color: '#d1d5db', mb: 0.5 }} />
			<Typography sx={{ fontSize: '0.875rem', fontWeight: 500, color: '#6b7280' }}>Лицензий пока нет</Typography>
			<Typography sx={{ fontSize: '0.75rem', color: '#9ca3af', textAlign: 'center' }}>
				Добавьте первую, чтобы следить за сроками и местами
			</Typography>
			{canAdd && onAdd && (
				<Button
					size='small'
					startIcon={<PlusIcon sx={{ fontSize: 16 }} />}
					onClick={onAdd}
					sx={{ ...solidButtonSx, mt: 2, height: 36, px: 2, fontSize: 13 }}
				>
					Добавить лицензию
				</Button>
			)}
		</Box>
	) : (
		<Box sx={{ display: 'flex', flexDirection: 'column', alignItems: 'center', gap: 0.5 }}>
			<InboxIcon sx={{ fontSize: 36, color: '#d1d5db', mb: 0.5 }} />
			<Typography sx={{ fontSize: '0.875rem', fontWeight: 500, color: '#6b7280' }}>Ничего не найдено</Typography>
			<Typography sx={{ fontSize: '0.75rem', color: '#9ca3af' }}>
				Попробуйте изменить фильтры или сбросить поиск
			</Typography>
		</Box>
	)
