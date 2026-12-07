import { useMemo, useState } from 'react'
import { Box, Button, Divider, Popover as MuiPopover, Stack, Typography, useMediaQuery, useTheme } from '@mui/material'
import { Columns3Icon, RefreshCwIcon } from 'lucide-mui'

import type { GroupByField } from '../../../constants/taskMaps'
import { isDefaultTableSettings, type TaskTableSettingsState } from '../tableSettings'
import { contextTaskColumns, type ColumnWidthStep, type TaskColumnField } from '../taskView'
import { ColumnRow } from './ColumnRow'
import { DescriptionToggle } from './DescriptionToggle'
import { PresetButtons } from './PresetButtons'
import { SECTION_TITLE_SX } from './styles'

interface Props {
	isArchive: boolean
	groupBy: GroupByField
	groupEnabled: boolean
	hasNoGroups: boolean
	state: TaskTableSettingsState
}

export const TableSettings = ({ isArchive, groupBy, groupEnabled, hasNoGroups, state }: Props) => {
	const theme = useTheme()
	const isMobile = useMediaQuery(theme.breakpoints.down('md'))
	const [anchorEl, setAnchorEl] = useState<HTMLElement | null>(null)
	const { settings, onChange, onReset } = state

	const columns = useMemo(
		() => contextTaskColumns({ isArchive, groupBy, groupEnabled, hasNoGroups }),
		[isArchive, groupBy, groupEnabled, hasNoGroups],
	)

	const hidden = useMemo(() => new Set(settings.hidden), [settings.hidden])
	const visibleCount = columns.filter(col => !hidden.has(col.field)).length
	const customized = !isDefaultTableSettings(settings)

	const handleWidth = (field: TaskColumnField, value: ColumnWidthStep) => {
		const next = { ...settings.widthSteps }
		// 0 = дефолт; не сохраняем, чтобы правка базы/шкалы доходила до всех.
		if (value === 0) delete next[field as keyof typeof next]
		else next[field as keyof typeof next] = value
		onChange({ widthSteps: next })
	}

	const toggleColumn = (field: TaskColumnField, value: boolean) => {
		onChange({
			hidden: value ? settings.hidden.filter(item => item !== field) : [...settings.hidden, field],
		})
	}

	// На мобильных таблицы нет — карточки, и настройки колонок там не применимы.
	if (isMobile) return null

	return (
		<>
			<Button
				variant='outlined'
				color='inherit'
				onClick={e => setAnchorEl(e.currentTarget)}
				sx={{
					flexShrink: 0,
					height: 40,
					borderColor: '#c4c4c4',
					textTransform: 'none',
					whiteSpace: 'nowrap',
					color: customized ? 'primary.main' : '#9ca3af',
				}}
			>
				<Columns3Icon sx={{ fontSize: 18, mr: 1 }} />
				Колонки
			</Button>

			<MuiPopover
				open={Boolean(anchorEl)}
				anchorEl={anchorEl}
				onClose={() => setAnchorEl(null)}
				anchorOrigin={{ vertical: 'bottom', horizontal: 'right' }}
				transformOrigin={{ vertical: 'top', horizontal: 'right' }}
				slotProps={{
					paper: {
						sx: {
							borderRadius: '10px',
							boxShadow: '0 10px 30px rgba(0,0,0,0.12)',
							mt: 0.5,
							maxHeight: 'calc(100vh - 96px)',
							overflowY: 'auto',
						},
					},
				}}
			>
				<Box sx={{ width: 380, p: 2 }}>
					<PopoverHeader customized={customized} onReset={onReset} />

					<Typography sx={SECTION_TITLE_SX}>Набор колонок</Typography>
					<PresetButtons settings={settings} onChange={onChange} />

					<Typography sx={SECTION_TITLE_SX} component='div'>
						<span>Колонки</span>
						<Box
							component='span'
							sx={{
								fontSize: 11,
								fontWeight: 500,
								color: '#9ca3af',
								textTransform: 'none',
								letterSpacing: 0,
							}}
						>
							показано {visibleCount} из {columns.length}
						</Box>
					</Typography>
					<Stack spacing={1.25}>
						{columns.map(col => (
							<ColumnRow
								key={col.field}
								column={col}
								settings={settings}
								isHidden={hidden.has(col.field)}
								isLastVisible={!hidden.has(col.field) && visibleCount === 1}
								onToggle={toggleColumn}
								onWidthChange={handleWidth}
							/>
						))}
					</Stack>

					<Divider sx={{ my: 1.5 }} />
					<DescriptionToggle settings={settings} onChange={onChange} />
				</Box>
			</MuiPopover>
		</>
	)
}

const PopoverHeader = ({ customized, onReset }: { customized: boolean; onReset: () => void }) => (
	<Box
		sx={{
			display: 'flex',
			alignItems: 'flex-start',
			justifyContent: 'space-between',
			gap: 1,
			mb: 1.5,
		}}
	>
		<Box>
			<Typography sx={{ fontSize: 15, fontWeight: 600, color: '#111827' }}>Настройки таблицы</Typography>
			<Typography sx={{ fontSize: 11.5, color: '#9ca3af' }}>Изменения применяются сразу</Typography>
		</Box>
		<Button
			size='small'
			onClick={onReset}
			disabled={!customized}
			startIcon={<RefreshCwIcon sx={{ fontSize: 14 }} />}
			sx={{
				flexShrink: 0,
				mt: -0.25,
				px: 0.75,
				minWidth: 0,
				fontSize: 12.5,
				textTransform: 'none',
				color: customized ? 'primary.main' : '#9ca3af',
			}}
		>
			Сбросить
		</Button>
	</Box>
)
