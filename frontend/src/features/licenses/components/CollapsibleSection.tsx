import { type FC, type ReactNode, useState } from 'react'
import { Box, Button } from '@mui/material'
import { ChevronRightIcon } from 'lucide-mui'

type Props = {
	title: string
	// badge — подпись справа в шапке секции (например, замок у учётных данных).
	badge?: ReactNode
	defaultOpen?: boolean
	children: ReactNode
}

// Сворачиваемая секция формы лицензии — как в мокапе: шапка-кнопка на сером
// фоне с поворачивающимся шевроном, тело под разделителем. Нужна учётным
// данным и «Дополнительно», чтобы форма не распухала.
export const CollapsibleSection: FC<Props> = ({ title, badge, defaultOpen = false, children }) => {
	const [open, setOpen] = useState(defaultOpen)

	return (
		<Box sx={{ border: '1px solid #e5e7eb', borderRadius: '12px', overflow: 'hidden' }}>
			<Button
				type='button'
				fullWidth
				onClick={() => setOpen(v => !v)}
				sx={{
					justifyContent: 'flex-start',
					gap: 1.25,
					px: 2,
					py: 1.5,
					bgcolor: '#f9fafb',
					color: 'inherit',
					textTransform: 'none',
					borderRadius: 0,
					'&:hover': { bgcolor: '#f3f4f6' },
				}}
			>
				<ChevronRightIcon
					sx={{
						fontSize: 16,
						color: '#9ca3af',
						flexShrink: 0,
						transform: open ? 'rotate(90deg)' : 'rotate(0deg)',
						transition: 'transform 0.15s ease',
					}}
				/>
				<Box component='span' sx={{ fontSize: 13, fontWeight: 700, color: '#111827' }}>
					{title}
				</Box>
				{badge && <Box sx={{ ml: 'auto' }}>{badge}</Box>}
			</Button>
			{open && (
				<Box sx={{ px: 2, py: 2, borderTop: '1px solid #f3f4f6', display: 'flex', flexDirection: 'column', gap: 2 }}>
					{children}
				</Box>
			)}
		</Box>
	)
}
