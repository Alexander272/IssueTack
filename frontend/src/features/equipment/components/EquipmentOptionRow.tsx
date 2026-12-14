import { type FC, type HTMLAttributes } from 'react'
import { Box, Typography } from '@mui/material'

type Props = {
	// Пропсы варианта от MUI (key уже вынесен вызывающей стороной на сам элемент
	// массива — иначе React ругается на отсутствие key).
	optionProps: HTMLAttributes<HTMLLIElement>
	label: string
	// Строки деталей под названием (номера, затем держатель/место). Раньше
	// одной строкой с ellipsis: в узких селектах конец обрезался — и серийник,
	// и место терялись из вида. Теперь строки переносятся, а не режутся.
	details?: string[]
}

export const EquipmentOptionRow: FC<Props> = ({ optionProps, label, details }) => (
	<Box component='li' {...optionProps}>
		{/* MUI делает option flex-строкой с align-items: center: без отдельной
		    колонки подпись встала бы рядом с названием, а не под ним. */}
		<Box sx={{ display: 'flex', flexDirection: 'column', minWidth: 0, width: '100%' }}>
			<Typography component='span' sx={{ fontSize: 14, lineHeight: 1.3 }}>
				{label}
			</Typography>
			{details?.map((line, i) => (
				<Typography
					key={i}
					component='span'
					sx={{ fontSize: 12, lineHeight: 1.3, color: 'text.secondary' }}
				>
					{line}
				</Typography>
			))}
		</Box>
	</Box>
)
