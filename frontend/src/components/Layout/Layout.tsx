import { useState, Suspense } from 'react'
import { Outlet, useLocation } from 'react-router'
import { Box, Stack } from '@mui/material'

import { useAppSelector } from '@/hooks/redux'
import { getCurrentCapabilities, getHasNoGroups, getIsManager } from '@/features/user/userSlice'
import { AdminPermissions, PermRules } from '@/features/access/constants/permissions'
import { useCheckPermissions } from '@/features/access/hooks/checkPerms'
import { Fallback } from '@/components/Fallback/Fallback'
import { MobileHeader } from './MobileHeader'
import { Sidebar } from './Sidebar'
import { sidebarRules } from './sidebarConf'
import { AppRoutes } from '@/pages/router/routes'
import { SearchPalette } from '@/features/search/SearchPalette'

const managerOnlyRoutes = new Set([AppRoutes.Groups, AppRoutes.Categories, AppRoutes.Sites, AppRoutes.Departments])

// Разделы, недоступные «обычному пользователю» без групп: рабочие списки
// («Задачи»), аналитика («Статистика») и «Избранное» ему не нужны.
const grouplessHiddenRoutes = new Set([AppRoutes.Tasks, AppRoutes.Favorites, AppRoutes.Statistics])

export const Layout = () => {
	const location = useLocation()
	const isManager = useAppSelector(getIsManager)
	const hasNoGroups = useAppSelector(getHasNoGroups)
	const { memberGroupIds } = useAppSelector(getCurrentCapabilities)
	const isMember = memberGroupIds.length > 0
	const isAdminAccess = useCheckPermissions({ anyOf: AdminPermissions })
	const canViewEquipment = useCheckPermissions({ anyOf: [PermRules.Equipment.Read] })
	const canViewLicenses = useCheckPermissions({ anyOf: [PermRules.Licenses.Read] })
	const canSettingsEquipment = useCheckPermissions({
		allOf: [PermRules.Equipment.Read, PermRules.Equipment.Write],
	})
	const sidebarConfig = sidebarRules.find(r => r.match(location.pathname))?.config
	const [mobileOpen, setMobileOpen] = useState(false)

	const filteredConfig = sidebarConfig
		? {
				...sidebarConfig,
				items: sidebarConfig.items.filter(item => {
					if (!isManager && managerOnlyRoutes.has(item.path as '/groups')) return false
					if (hasNoGroups && grouplessHiddenRoutes.has(item.path as '/tasks')) return false
					if (item.path === AppRoutes.NotificationSettings && !isManager && !isMember) return false
					if (item.path === AppRoutes.Equipment && !canViewEquipment) return false
					if (item.path === AppRoutes.Licenses && !canViewLicenses) return false
					if (item.path === AppRoutes.EquipmentSettings && !canSettingsEquipment) return false
					if (location.pathname.startsWith(AppRoutes.Accesses) && !isAdminAccess) return false
					return true
				}),
			}
		: undefined

	const isAuth = location.pathname === AppRoutes.Auth

	return (
		<Box sx={{ minHeight: '100vh', height: '100vh', display: 'flex', flexDirection: 'column', pb: 2 }}>
			{!isAuth && <MobileHeader onMenuClick={() => setMobileOpen(v => !v)} />}

			<Stack direction='row' sx={{ flexGrow: 1, overflow: 'hidden' }}>
				{filteredConfig && !isAuth && (
					<Sidebar
						config={filteredConfig}
						mobileOpen={mobileOpen}
						onMobileClose={() => setMobileOpen(false)}
					/>
				)}

				<Suspense key={location.key} fallback={<Fallback />}>
					<Outlet />
				</Suspense>
			</Stack>

			{!isAuth && <SearchPalette />}
		</Box>
	)
}

export default Layout
