import { type FC, useState } from 'react'
import { Box, Tab, Tabs, useMediaQuery, useTheme } from '@mui/material'

import { Header, LicenseCategoriesSection, LicenseExpirySettingsSection } from '../components/Settings'

// Страница настроек лицензий — как SettingsPage оборудования: вкладки.
// «Категории и доступ» — справочник категорий и гранты доступа по ним
// (единая таблица); «Задачи на продление» — авто-задача.
export const SettingsPage: FC = () => {
	const theme = useTheme()
	const isMobile = useMediaQuery(theme.breakpoints.down('sm'))
	const [tab, setTab] = useState(0)

	return (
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

					<Box sx={{ mt: 1 }}>
						<Tabs
							value={tab}
							onChange={(_e, v) => setTab(v)}
							variant={isMobile ? 'scrollable' : 'standard'}
							scrollButtons='auto'
							allowScrollButtonsMobile
						>
							<Tab label='Категории и доступ' />
							<Tab label='Задачи на продление' />
						</Tabs>
					</Box>
				</Box>

				<Box sx={{ flexGrow: 1, overflow: 'auto' }}>
					{tab === 0 && <LicenseCategoriesSection />}
					{tab === 1 && <LicenseExpirySettingsSection />}
				</Box>
			</Box>
		</Box>
	)
}
