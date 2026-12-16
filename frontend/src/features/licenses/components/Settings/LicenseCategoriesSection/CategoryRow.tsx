import type { FC } from 'react'
import { Box, Button, Chip, IconButton, Stack, TableCell, TableRow } from '@mui/material'
import { PencilIcon, Trash2Icon, XIcon } from 'lucide-mui'

import type { ILicenseCategory, ILicenseCategoryAccess } from '../../../types/license'

interface Props {
	category: ILicenseCategory
	grants: ILicenseCategoryAccess[]
	subjectLabel: (g: ILicenseCategoryAccess) => string
	onAddAccess: (categoryId: string) => void
	onEdit: (category: ILicenseCategory) => void
	onDelete: (category: ILicenseCategory) => void
	onToggleGrant: (grant: ILicenseCategoryAccess) => void
	onDeleteGrant: (grant: ILicenseCategoryAccess) => void
}

export const CategoryRow: FC<Props> = ({
	category,
	grants,
	subjectLabel,
	onAddAccess,
	onEdit,
	onDelete,
	onToggleGrant,
	onDeleteGrant,
}) => {
	return (
		<TableRow hover sx={{ '&:last-child td': { borderBottom: 0 } }}>
			<TableCell sx={{ verticalAlign: 'top', py: 1.5, fontWeight: 600, color: '#111827' }}>
				{category.name}
			</TableCell>
			<TableCell sx={{ verticalAlign: 'top', py: 1.5 }}>
				{grants.length === 0 ? (
					<Chip
						size='small'
						label='Всем (только чтение)'
						sx={{ borderRadius: '6px', bgcolor: '#f1f5f9', color: '#64748b' }}
					/>
				) : (
					<Stack direction='row' spacing={1} useFlexGap sx={{ flexWrap: 'wrap' }}>
						{grants.map(g => (
							<Chip
								key={g.id}
								size='small'
								label={
									<Box
										component='span'
										sx={{ display: 'inline-flex', alignItems: 'center', gap: 0.5 }}
									>
										<Box component='span' sx={{ fontWeight: 600 }}>
											{subjectLabel(g)}
										</Box>
										<Box component='span' sx={{ opacity: 0.75 }}>
											· {g.canWrite ? 'запись' : 'чтение'}
										</Box>
									</Box>
								}
								onClick={() => onToggleGrant(g)}
								onDelete={() => onDeleteGrant(g)}
								deleteIcon={<XIcon sx={{ fontSize: 14 }} />}
								sx={{
									borderRadius: '6px',
									border: '1px solid',
									borderColor: g.canWrite ? '#bfdbfe' : '#e2e8f0',
									bgcolor: g.canWrite ? '#eff6ff' : '#f8fafc',
									color: g.canWrite ? '#1557b0' : '#475569',
									'& .MuiChip-deleteIcon': { color: '#94a3b8', '&:hover': { color: '#dc2626' } },
								}}
							/>
						))}
					</Stack>
				)}
			</TableCell>
			<TableCell align='right' sx={{ verticalAlign: 'top', py: 1.25, whiteSpace: 'nowrap' }}>
				<Button
					size='small'
					variant='outlined'
					onClick={() => onAddAccess(category.id)}
					sx={{ mr: 1, textTransform: 'none' }}
				>
					+ Доступ
				</Button>
				<IconButton onClick={() => onEdit(category)} sx={{ color: '#64748b' }}>
					<PencilIcon sx={{ fontSize: 16 }} />
				</IconButton>
				<IconButton
					onClick={() => onDelete(category)}
					sx={{ color: '#94a3b8', '&:hover': { color: '#dc2626' } }}
				>
					<Trash2Icon sx={{ fontSize: 16 }} />
				</IconButton>
			</TableCell>
		</TableRow>
	)
}
