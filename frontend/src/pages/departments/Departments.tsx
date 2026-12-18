import { Box } from '@mui/material'
import { DepartmentsView } from '@/features/departments/pages/DepartmentsView'

export default function Departments() {
	return (
		<Box sx={{ flexGrow: 1, overflow: 'auto' }}>
			<DepartmentsView />
		</Box>
	)
}
