import type { FC } from 'react'
import { Box } from '@mui/material'
import { PackageIcon } from 'lucide-mui'

import { EQUIPMENT_UNIT_LABELS } from '../../types/equipment'
import type { EquipmentRowNode } from './rowMeta'

// Остаток количественной позиции в списке и дереве. У такой карточки нет
// серийного номера, поэтому чип занимает ту же ячейку в строке; на мобильной
// карточке становится рядом с бейджем статуса. Единица берётся из справочника
// типа — «шт. / м / кг / компл.», а не безликое «ед.».
export const QuantityChip: FC<{ node: EquipmentRowNode }> = ({ node }) => {
	if (!node.quantityTracked) return null
	const empty = node.status === 'out_of_stock'

	return (
		<Box
			component='span'
			sx={{
				display: 'inline-flex',
				alignItems: 'center',
				gap: 0.5,
				px: 1,
				py: 0.25,
				borderRadius: '999px',
				fontSize: '0.7rem',
				fontWeight: 600,
				bgcolor: empty ? '#fef3c7' : '#eff6ff',
				color: empty ? '#b45309' : '#2563eb',
				maxWidth: '100%',
				overflow: 'hidden',
				textOverflow: 'ellipsis',
				whiteSpace: 'nowrap',
			}}
		>
			<PackageIcon sx={{ fontSize: 12 }} />
			{`Кол-во: ${node.quantity ?? '0.000'} ${EQUIPMENT_UNIT_LABELS[node.unit] ?? ''}`.trim()}
		</Box>
	)
}
