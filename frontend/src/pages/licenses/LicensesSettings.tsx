import { Box } from '@mui/material'

import { SettingsPage } from '@/features/licenses/pages/SettingsPage'

export default function LicensesSettings() {
	return (
		<Box sx={{ flexGrow: 1, overflow: 'auto' }}>
			<SettingsPage />
		</Box>
	)
}
