import type { FC } from 'react'
import { Box, TableCell, TableRow, Typography } from '@mui/material'
import { ChevronDownIcon } from 'lucide-mui'

import { LICENSES_TABLE_COLUMNS } from './LicensesTable'

export interface CategoryGroupHeaderProps {
	label: string
	count: number
	collapsed: boolean
	onToggle: () => void
}

// Содержимое заголовка группы категорий: шеврон, название капсом и счётчик —
// как заголовок группы в таблице заявок (TaskTableGrouped).
const GroupHeaderContent: FC<Omit<CategoryGroupHeaderProps, 'onToggle'>> = ({ label, count, collapsed }) => (
	<Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
		<ChevronDownIcon
			aria-hidden='true'
			sx={{ fontSize: 16, color: '#6b7280', transform: collapsed ? 'rotate(-90deg)' : 'rotate(0deg)', transition: 'transform 0.2s ease', flexShrink: 0 }}
		/>
		<Typography sx={{ fontWeight: 700, color: '#374151', fontSize: '0.75rem', textTransform: 'uppercase', letterSpacing: '0.05em' }}>
			{label}
		</Typography>
		<Typography sx={{ fontSize: '0.75rem', color: '#6b7280', fontWeight: 500 }}>({count})</Typography>
	</Box>
)

/** Строка-заголовок группы категорий в десктопной таблице лицензий. */
export const TableCategoryGroupHeader: FC<CategoryGroupHeaderProps> = ({ label, count, collapsed, onToggle }) => (
	<TableRow
		sx={{ bgcolor: '#f9fafb', cursor: 'pointer', userSelect: 'none', '&:hover': { bgcolor: '#f3f4f6' } }}
		onClick={onToggle}
	>
		<TableCell colSpan={LICENSES_TABLE_COLUMNS} sx={{ px: 3, py: 1.5 }}>
			<GroupHeaderContent label={label} count={count} collapsed={collapsed} />
		</TableCell>
	</TableRow>
)

/** Заголовок группы категорий над мобильными карточками (тот же вид, без строки таблицы). */
export const MobileCategoryGroupHeader: FC<CategoryGroupHeaderProps> = ({ label, count, collapsed, onToggle }) => (
	<Box
		onClick={onToggle}
		sx={{ bgcolor: '#f9fafb', border: '1px solid #e5e7eb', borderRadius: 2, px: 2, py: 1.25, cursor: 'pointer', userSelect: 'none' }}
	>
		<GroupHeaderContent label={label} count={count} collapsed={collapsed} />
	</Box>
)
