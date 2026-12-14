import { Box } from '@mui/material'

import { LicensesPage } from '@/features/licenses/pages/LicensesPage'

export default function Licenses() {
	return (
		<Box sx={{ flexGrow: 1, overflow: 'auto' }}>
			<LicensesPage />
		</Box>
	)
}
