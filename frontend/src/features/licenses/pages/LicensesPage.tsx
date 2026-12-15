import { type FC, useState } from 'react'
import { useMatch, useNavigate } from 'react-router'
import { Box } from '@mui/material'

import { useCheckPermissions } from '@/features/access/hooks/checkPerms'
import { PermRules } from '@/features/access/constants/permissions'
import { AppRoutes } from '@/pages/router/routes'
import { Header } from '../components/Header'
import { LicensesList } from '../components/List'
import { LicenseDetailModal } from '../components/LicenseDetailModal'
import { LicenseDialog } from '../components/LicenseDialog'
import { LicenseImportDialog } from '../components/LicenseImportDialog'

// Страница лицензий — как EquipmentPage: тонкий контейнер композиции.
// Состояние открытой карточки и диалогов — здесь, фильтры/запросы/пагинация
// живут в LicensesList, шапка и тулбар — презентационные компоненты.
export const LicensesPage: FC = () => {
	const navigate = useNavigate()
	const canDelete = useCheckPermissions({ anyOf: [PermRules.Licenses.Delete] })

	// Карточка открывается локально; роут /licenses/:id — только deep-link.
	const match = useMatch({ path: AppRoutes.LicenseDetail, end: true })
	const deepLinkId = match?.params.id ?? null
	const [pickedId, setPickedId] = useState<string | null>(null)
	const openId = pickedId ?? deepLinkId
	const closeDetail = () => {
		setPickedId(null)
		if (deepLinkId) navigate(AppRoutes.Licenses, { replace: true })
	}

	const [dialogOpen, setDialogOpen] = useState(false)
	const [dialogSeq, setDialogSeq] = useState(0)
	const [importOpen, setImportOpen] = useState(false)
	const openCreate = () => {
		setDialogSeq(s => s + 1)
		setDialogOpen(true)
	}

	return (
		<Box sx={{ p: { xs: 2, sm: 3 } }}>
			<Header onCreate={openCreate} onImport={() => setImportOpen(true)} />

			<LicensesList onOpen={setPickedId} onCreate={openCreate} />

			<LicenseDialog
				key={dialogSeq}
				open={dialogOpen}
				onClose={() => setDialogOpen(false)}
				license={null}
				canDelete={canDelete}
			/>

			<LicenseImportDialog open={importOpen} onClose={() => setImportOpen(false)} />

			<LicenseDetailModal
				key={openId ?? 'closed'}
				open={Boolean(openId)}
				licenseId={openId}
				onClose={closeDetail}
			/>
		</Box>
	)
}
