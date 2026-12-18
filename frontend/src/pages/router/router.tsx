import { createBrowserRouter, type RouteObject } from 'react-router'

import { AppRoutes } from './routes'
import { AdminPermissions, PermRules } from '@/features/access/constants/permissions'
import { Layout } from '@/components/Layout/Layout'
import ErrorPage from '@/pages/error/ErrorPage'
import { Auth } from '@/pages/auth/AuthLazy'
import { Home } from '@/pages/home/HomeLazy'
import { Tasks } from '@/pages/tasks/TasksLazy'
import { TaskDetail } from '@/pages/tasks/TaskDetailLazy'
import { Favorites } from '@/pages/favorites/FavoritesLazy'
import { Statistics } from '@/pages/statistics/StatisticsLazy'
import { Sites } from '@/pages/sites/SitesLazy'
import { Departments } from '@/pages/departments/DepartmentsLazy'
import { Groups } from '@/pages/groups/GroupsLazy'
import { Categories } from '@/pages/categories/CategoriesLazy'
import { Equipment, EquipmentSettings } from '@/pages/equipment/EquipmentLazy'
import { Licenses, LicensesSettings } from '@/pages/licenses/LicensesLazy'
import { NotificationSettings } from '@/pages/settings/NotificationSettingsLazy'
import { Dashboard } from '@/pages/accesses/dashboard/DashboardLazy'
import { Realms } from '@/pages/accesses/realms/RealmsLazy'
import { Users } from '@/pages/accesses/users/UsersLazy'
import { Role } from '@/pages/accesses/role/RoleLazy'
import { Permissions } from '@/pages/accesses/permissions/PermsLazy'
import PrivateRoute from './PrivateRoute'
import RoleRoute from './RoleRoute'

const config: RouteObject[] = [
	{
		element: <Layout />,
		errorElement: <ErrorPage />,
		children: [
			{
				path: AppRoutes.Auth,
				element: <Auth />,
			},
			{
				path: AppRoutes.Home,
				element: <PrivateRoute />,
				children: [
					{
						index: true,
						element: <Home />,
					},
					{
						path: AppRoutes.Tasks,
						element: <Tasks />,
					},
					{
						path: AppRoutes.TaskDetail,
						element: <TaskDetail />,
					},
					{
						path: AppRoutes.Favorites,
						element: <Favorites />,
					},
					{
						path: AppRoutes.Statistics,
						element: <Statistics />,
					},
					{
						path: AppRoutes.Sites,
						element: <RoleRoute manager />,
						children: [
							{
								index: true,
								element: <Sites />,
							},
						],
					},
					{
						path: AppRoutes.Departments,
						element: <RoleRoute manager />,
						children: [
							{
								index: true,
								element: <Departments />,
							},
						],
					},
					{
						path: AppRoutes.Equipment,
						element: <RoleRoute permission={PermRules.Equipment.Read} />,
						children: [
							// Одна страница на оба пути: EquipmentPage сама читает :id
							// через useMatch (deep-link в карточку). Вложенный маршрут без
							// element давал варнинг «Matched leaf route … does not have
							// an element» на пустом Outlet.
							{ index: true, element: <Equipment /> },
							{ path: ':id', element: <Equipment /> },
							{
								path: AppRoutes.EquipmentSettings,
								element: <RoleRoute permission={PermRules.Equipment.Write} />,
								children: [{ index: true, element: <EquipmentSettings /> }],
							},
						],
					},
					{
						path: AppRoutes.Licenses,
						element: <RoleRoute permission={PermRules.Licenses.Read} />,
						children: [
							// Как у оборудования выше: страница сама читает :id через
							// useMatch; маршруты без element давали варнинг про пустой
							// leaf route и лишний рендер Outlet.
							{ index: true, element: <Licenses /> },
							{ path: ':id', element: <Licenses /> },
							{
								path: AppRoutes.LicensesSettings,
								element: <RoleRoute permission={PermRules.Licenses.Write} />,
								children: [{ index: true, element: <LicensesSettings /> }],
							},
						],
					},
					{
						path: AppRoutes.Groups,
						element: <RoleRoute manager />,
						children: [
							{
								index: true,
								element: <Groups />,
							},
						],
					},
					{
						path: AppRoutes.Categories,
						element: <RoleRoute manager />,
						children: [
							{
								index: true,
								element: <Categories />,
							},
						],
					},
					{
						path: AppRoutes.NotificationSettings,
						element: <RoleRoute managerOrMember />,
						children: [
							{
								index: true,
								element: <NotificationSettings />,
							},
						],
					},

					{
						path: AppRoutes.Accesses,
						children: [
							{
								element: <RoleRoute anyOfPermissions={AdminPermissions} />,
								children: [
									{
										index: true,
										element: <Dashboard />,
									},
									{
										path: AppRoutes.Realms,
										element: <RoleRoute permission={PermRules.Realms.Write} />,
										children: [{ index: true, element: <Realms /> }],
									},
									{
										path: AppRoutes.UserAccess,
										element: <RoleRoute permission={PermRules.Users.Write} />,
										children: [{ index: true, element: <Users /> }],
									},
									{
										path: AppRoutes.RoleAccess,
										element: <RoleRoute permission={PermRules.Roles.Write} />,
										children: [{ index: true, element: <Role /> }],
									},
									{
										path: AppRoutes.Permissions,
										element: <RoleRoute permission={PermRules.Permissions.Write} />,
										children: [{ index: true, element: <Permissions /> }],
									},
								],
							},
						],
					},
				],
			},
		],
	},
]

export const router = createBrowserRouter(config)
