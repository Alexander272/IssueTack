import { type FC } from 'react'
import {
	Box,
	IconButton,
	Paper,
	Stack,
	Table,
	TableBody,
	TableCell,
	TableContainer,
	TableHead,
	TableRow,
	Tooltip,
	Typography,
} from '@mui/material'
import { BuildingIcon, EditIcon, EyeIcon } from 'lucide-mui'
import dayjs from 'dayjs'

import type { ISite } from '../types/site'

type Props = {
	sites: ISite[]
	onView: (site: ISite) => void
	onEdit: (site: ISite) => void
}

const thStyle = { py: 2, px: 4, color: 'text.secondary', fontSize: '0.875rem' }

export const SitesTable: FC<Props> = ({ sites, onView, onEdit }) => {
	return (
		<TableContainer
			component={Paper}
			elevation={0}
			sx={{ borderRadius: 3, border: '1px solid', borderColor: 'divider', overflow: 'hidden', overflowX: 'auto' }}
		>
			<Table sx={{ minWidth: 900 }}>
				<TableHead>
					<TableRow sx={{ borderBottom: '1px solid #f3f4f6' }}>
						<TableCell sx={thStyle}>Название</TableCell>
						<TableCell sx={thStyle}>Адрес</TableCell>
						<TableCell sx={thStyle}>Расположения</TableCell>
						<TableCell sx={thStyle}>Создана</TableCell>
						<TableCell sx={thStyle}>Обновлена</TableCell>
						<TableCell align='right' sx={{ p: 0, width: 120 }}></TableCell>
					</TableRow>
				</TableHead>

				<TableBody sx={{ '& tr:not(:last-child)': { borderBottom: '1px solid #f3f4f6' } }}>
					{sites.map(site => (
						<TableRow
							key={site.id}
							hover
							sx={{
								'&:hover': { bgcolor: '#fafafa' },
								opacity: site.isArchived ? 0.72 : 1,
							}}
						>
							<TableCell sx={{ py: 1.5, px: 4 }}>
								<Stack direction='row' spacing={2} sx={{ alignItems: 'center' }}>
									<Box
										sx={{
											width: 36,
											height: 36,
											borderRadius: '8px',
											bgcolor: site.isArchived ? '#f3f4f6' : '#dbeafe',
											color: site.isArchived ? '#6b7280' : '#2563eb',
											display: 'flex',
											alignItems: 'center',
											justifyContent: 'center',
											flexShrink: 0,
										}}
									>
										<BuildingIcon sx={{ fontSize: 16 }} />
									</Box>
									<Box sx={{ minWidth: 0 }}>
										<Typography sx={{ fontWeight: 600, color: '#111827', fontSize: '0.875rem' }}>
											{site.name}
										</Typography>
										{site.isArchived && (
											<Typography sx={{ fontSize: '0.75rem', color: '#9ca3af' }}>В архиве</Typography>
										)}
										{site.isHidden && (
											<Typography sx={{ fontSize: '0.75rem', color: '#9ca3af' }}>Только в оборудовании</Typography>
										)}
									</Box>
								</Stack>
							</TableCell>

							<TableCell sx={{ py: 2, px: 4 }}>
								<Typography
									sx={{
										fontSize: '0.875rem',
										color: '#6b7280',
										maxWidth: 320,
										overflow: 'hidden',
										textOverflow: 'ellipsis',
										whiteSpace: 'nowrap',
									}}
								>
									{site.address}
								</Typography>
							</TableCell>

							<TableCell sx={{ py: 2, px: 4, color: '#111827', fontSize: '0.875rem' }}>
								{site.locationsCount}
							</TableCell>

							<TableCell sx={{ py: 2, px: 3, color: '#6b7280', fontSize: '0.8125rem' }}>
								{dayjs(site.createdAt).locale('ru').format('DD MMMM YYYY')}
							</TableCell>

							<TableCell sx={{ py: 2, px: 3, color: '#6b7280', fontSize: '0.8125rem' }}>
								{dayjs(site.updatedAt).locale('ru').format('DD MMMM YYYY')}
							</TableCell>

							<TableCell align='center' sx={{ p: 0, pr: 1 }}>
								<Stack direction='row' sx={{ justifyContent: 'flex-end' }}>
									<Tooltip title='Просмотр'>
										<IconButton
											onClick={() => onView(site)}
											size='large'
											sx={{ ':hover': { svg: { color: '#f59e0b' } } }}
										>
											<EyeIcon sx={{ fontSize: 18, color: '#9ca3af' }} />
										</IconButton>
									</Tooltip>
									<Tooltip title='Редактировать'>
										<IconButton
											onClick={() => onEdit(site)}
											size='large'
											sx={{ ':hover': { svg: { color: '#3b82f6' } } }}
										>
											<EditIcon sx={{ fontSize: 18, color: '#9ca3af' }} />
										</IconButton>
									</Tooltip>
								</Stack>
							</TableCell>
						</TableRow>
					))}
					{!sites.length ? (
						<TableRow>
							<TableCell colSpan={6} align='center' sx={{ py: 3, color: 'text.secondary' }}>
								Площадки не найдены.
							</TableCell>
						</TableRow>
					) : null}
				</TableBody>
			</Table>
		</TableContainer>
	)
}
