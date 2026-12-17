import { type FC, useCallback, useState } from 'react'
import { useMatch, useNavigate, useSearchParams } from 'react-router'
import { Box } from '@mui/material'

import { useCheckPermissions } from '@/features/access/hooks/checkPerms'
import { PermRules } from '@/features/access/constants/permissions'
import { AppRoutes } from '@/pages/router/routes'
import { Header } from '../components/Header'
import type { ILicense } from '../types/license'
import { LicensesList } from '../components/List'
import { LicenseDetailModal } from '../components/LicenseDetailModal'
import { LicenseDialog } from '../components/LicenseDialog'
import { LicenseImportDialog } from '../components/LicenseImportDialog'
import { useLazyGetLicensesExportQuery } from '../licensesApiSlice'
import { buildLicenseFilter, parseLicenseFilterParams } from '../utils/licenseFilter'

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

	// Фильтры списка (фасет, поиск, площадка) живут в LicensesList и в URL —
	// фасетные счётчики считаются по ним же. Экспорт в шапке собирает тот же
	// фильтр из URL тем же хелпером, что и список, — без пагинации.
	const [searchParams] = useSearchParams()
	const [exportList] = useLazyGetLicensesExportQuery()
	const handleExport = useCallback(async () => {
		const parsed = parseLicenseFilterParams(searchParams)
		const filter = buildLicenseFilter({
			search: parsed.search,
			focus: parsed.focus,
			values: parsed.values,
			sort: parsed.sort,
			groupBy: parsed.groupBy,
		})
		await exportList({
			filter,
			filename: `licenses-${new Date().toISOString().slice(0, 10)}.xlsx`,
		}).unwrap()
	}, [exportList, searchParams])
	const [dialogOpen, setDialogOpen] = useState(false)
	const [dialogSeq, setDialogSeq] = useState(0)
	// Редактирование из строки реестра («Продлить» у истекающих): та же форма,
	// что и у кнопки «Редактировать» в карточке, отдельным экземпляром.
	const [editLicense, setEditLicense] = useState<ILicense | null>(null)
	const [editSeq, setEditSeq] = useState(0)
	const openEdit = (license: ILicense) => {
		setEditLicense(license)
		setEditSeq(s => s + 1)
	}
	const [importOpen, setImportOpen] = useState(false)
	const openCreate = () => {
		setDialogSeq(s => s + 1)
		setDialogOpen(true)
	}

	return (
		<Box sx={{ p: { xs: 2, sm: 3 } }}>
			<Header onCreate={openCreate} onImport={() => setImportOpen(true)} onExport={handleExport} />

			<LicensesList onOpen={setPickedId} onCreate={openCreate} onEdit={openEdit} />

			<LicenseDialog
				key={`create-${dialogSeq}`}
				open={dialogOpen}
				onClose={() => setDialogOpen(false)}
				license={null}
				canDelete={canDelete}
			/>

			<LicenseDialog
				key={`edit-${editSeq}`}
				open={Boolean(editLicense)}
				onClose={() => setEditLicense(null)}
				license={editLicense}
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
