import { type FC, useCallback, useState } from 'react'
import { useMatch, useNavigate } from 'react-router'
import { Box } from '@mui/material'

import { AppRoutes } from '@/pages/router/routes'
import { useDebounce } from '@/hooks/useDebounce'
import { EquipmentDialog, EquipmentImportDialog, EquipmentKitDialog } from '../components/Dialogs'
import { DetailModal } from '../components/Detail'
import { EquipmentList } from '../components/List'
import { Header } from '../components/Header'
import { createDefaultEquipmentFilters, toEquipmentFilter, type EquipmentFilters } from '../components/Toolbar/types'
import { useLazyGetEquipmentExportQuery } from '../equipmentApiSlice'

// Страница оборудования: состояние открытой карточки, модалок и фильтров.
// Фильтры подняты сюда, чтобы экспорт в шапке собирал тот же срез, что и список;
// само дерево/пагинация живут в EquipmentList.
export const EquipmentPage: FC = () => {
	const navigate = useNavigate()

	// Карточка единицы открывается локально: клик по строке или по связанной
	// единице в модалке URL не меняет. Роут /equipment/:id — только вход для
	// deep-link (ссылка на оборудование из заявки, прямая ссылка): он задаёт
	// openId до тех пор, пока пользователь не выбрал карточку сам.
	const match = useMatch({ path: AppRoutes.EquipmentDetail, end: true })
	const deepLinkId = match?.params.id ?? null
	const [pickedId, setPickedId] = useState<string | null>(null)
	const openId = pickedId ?? deepLinkId

	const closeDetail = () => {
		setPickedId(null)
		// Если карточку открыли по ссылке, убираем её из адреса — иначе закрытие
		// карточки на возврате на страницу снова открыло бы её.
		if (deepLinkId) navigate(AppRoutes.Equipment, { replace: true })
	}

	const [dialogOpen, setDialogOpen] = useState(false)
	const [dialogKit, setDialogKit] = useState(false)
	const [dialogSeq, setDialogSeq] = useState(0)
	// Импорт — отдельный диалог: он не создаёт единицу по форме, а читает файл
	// и показывает отчёт по строкам.
	const [importOpen, setImportOpen] = useState(false)

	const openCreate = (kit: boolean) => {
		setDialogKit(kit)
		setDialogSeq(s => s + 1)
		setDialogOpen(true)
	}

	// Фильтры списка — на странице (экспорт в шапке), сброс страницы/дерева при
	// смене остаётся в EquipmentList обёрткой вокруг этих сеттеров.
	const [filters, setFilters] = useState<EquipmentFilters>(createDefaultEquipmentFilters)
	const handleFiltersChange = useCallback((updates: Partial<EquipmentFilters>) => {
		setFilters(prev => ({ ...prev, ...updates }))
	}, [])
	const handleResetFilters = useCallback(() => {
		setFilters(createDefaultEquipmentFilters())
	}, [])

	// Экспорт — вся выборка по текущим фильтрам (без пагинации дерева/списка):
	// та же форма параметров, что у плоского запроса, минус limit/offset.
	const debouncedSearch = useDebounce(filters.search, 300)
	const [exportList] = useLazyGetEquipmentExportQuery()
	const handleExport = useCallback(async () => {
		await exportList({
			filter: toEquipmentFilter(filters, debouncedSearch.trim()),
			filename: `equipment-${new Date().toISOString().slice(0, 10)}.xlsx`,
		}).unwrap()
	}, [exportList, filters, debouncedSearch])

	return (
		<Box sx={{ p: { xs: 2, sm: 3 } }}>
			<Header onCreate={openCreate} onImport={() => setImportOpen(true)} onExport={handleExport} />

			<EquipmentList
				onOpen={setPickedId}
				onCreate={() => openCreate(false)}
				filters={filters}
				onFiltersChange={handleFiltersChange}
				onResetFilters={handleResetFilters}
			/>

			{/* Комплект собирается в своей модалке: она шлёт единицу и состав одним
			    запросом, а обычная форма единицы — нет. */}
			{dialogKit ? (
				<EquipmentKitDialog
					key={dialogSeq}
					open={dialogOpen}
					onClose={() => setDialogOpen(false)}
				/>
			) : (
				<EquipmentDialog
					key={dialogSeq}
					open={dialogOpen}
					onClose={() => setDialogOpen(false)}
					unit={null}
				/>
			)}

			<DetailModal
				key={openId ?? 'closed'}
				open={Boolean(openId)}
				unitId={openId}
				onClose={closeDetail}
				onOpenUnit={setPickedId}
			/>

			<EquipmentImportDialog open={importOpen} onClose={() => setImportOpen(false)} />
		</Box>
	)
}
