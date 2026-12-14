// Подпись секции и кнопки секций — те же значения, что в деталях оборудования
// (features/equipment/components/Detail/consts.ts): визуальный язык разделов
// один, поэтому и константы те же, только локальные для фичи лицензий.
export const sectionLabelSx = {
	fontSize: 12,
	fontWeight: 700,
	letterSpacing: '0.06em',
	textTransform: 'uppercase' as const,
	color: '#94a3b8',
}

export const softButtonSx = {
	borderRadius: '10px',
	textTransform: 'none' as const,
	fontSize: 12,
	fontWeight: 600,
	px: 1.5,
	py: 0.5,
	minWidth: 0,
	border: '1px solid #7b9fee',
	bgcolor: '#f8fafd',
	color: '#2563eb',
	'&:hover': { bgcolor: '#e5f0ff' },
}

export const solidButtonSx = {
	...softButtonSx,
	border: '1px solid #2563eb',
	bgcolor: '#2563eb',
	color: '#fff',
	'&:hover': { bgcolor: '#2564ebc7' },
}

// Акцент лицензий в иконных плитках строк/карточек (индиго — как у комплектов
// оборудования фиолетовый, но свой для раздела).
export const LICENSE_ACCENT = '#6366f1'
