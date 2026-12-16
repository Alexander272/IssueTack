import type { FC } from 'react'
import { Box, Stack } from '@mui/material'

import { Header, LicenseCategoriesSection, LicenseCategoryAccessSection, LicenseExpirySettingsSection } from '../components/Settings'

// Страница настроек лицензий — как SettingsPage оборудования: белая карточка
// шапки (назад + заголовок) и секции ниже. Пока одна секция; вкладки
// появятся, когда настроек станет больше.
export const SettingsPage: FC = () => (
	<Box sx={{ flexGrow: 1, overflow: 'auto', bgcolor: '#f9fafb' }}>
		<Box sx={{ maxWidth: 'xl', mx: 'auto', p: { xs: 2, sm: 3 } }}>
			<Box
				sx={{
					bgcolor: 'white',
					borderRadius: '12px',
					border: '1px solid #e5e7eb',
					overflow: 'hidden',
					px: 2,
					mb: 3,
				}}
			>
				<Header />
			</Box>

			<Stack spacing={2}>
				<LicenseCategoriesSection />
				<LicenseCategoryAccessSection />
				<LicenseExpirySettingsSection />
			</Stack>
		</Box>
	</Box>
)
