import { type FC, useState } from 'react'
import {
	Box,
	Button,
	Dialog,
	DialogActions,
	DialogContent,
	DialogContentText,
	DialogTitle,
	Tab,
	Tabs,
	Typography,
} from '@mui/material'

import { useAppSelector } from '@/hooks/redux'
import { getCurrentCapabilities, getIsManager } from '@/features/user/userSlice'
import { getRealm } from '@/features/realms/realmSlice'
import { BroadcastTab, PriorityRemindersTab, SubscriptionsTab } from '../components/NotificationSettings'
import { DeadlineRemindersTab } from '../components/DeadlineReminderSettings'

type TabKey = 'subscriptions' | 'deadlines' | 'reminders' | 'broadcast'

const TAB_LABELS: Record<TabKey, string> = {
	subscriptions: 'Подписки',
	deadlines: 'Сроки',
	reminders: 'Напоминания',
	broadcast: 'Рассылка',
}

export const NotificationSettings: FC = () => {
	const isManager = useAppSelector(getIsManager)
	const { memberGroupIds, isRealmAdmin } = useAppSelector(getCurrentCapabilities)
	const realm = useAppSelector(getRealm)
	const isMember = memberGroupIds.length > 0

	// Рассылка — действие начальника области, и только когда известен активный
	// реалм: сообщение уходит через Mattermost именно его бота.
	const showBroadcast = isRealmAdmin && Boolean(realm?.id)

	// Напоминания по приоритету — настройки области, их меняет начальник области
	// того же активного реалма (бэкенд повторно проверяет право в сервисе).
	const showReminders = isRealmAdmin && Boolean(realm?.id)

	const visibleTabs: TabKey[] = []
	if (isManager) visibleTabs.push('subscriptions')
	if (isMember) visibleTabs.push('deadlines')
	if (showReminders) visibleTabs.push('reminders')
	if (showBroadcast) visibleTabs.push('broadcast')

	const [activeTab, setActiveTab] = useState<TabKey>(visibleTabs[0] ?? 'deadlines')
	const [dirty, setDirty] = useState(false)
	const [pendingTab, setPendingTab] = useState<TabKey | null>(null)

	// Страховка на случай смены прав/реалма: активной может оказаться только доступная вкладка.
	const resolvedTab: TabKey = visibleTabs.includes(activeTab) ? activeTab : (visibleTabs[0] ?? 'deadlines')

	const handleTabChange = (next: TabKey) => {
		if (next === resolvedTab) return
		if (dirty) {
			setPendingTab(next)
			return
		}
		setActiveTab(next)
	}

	const confirmSwitch = () => {
		if (pendingTab) setActiveTab(pendingTab)
		setPendingTab(null)
		// Черновик покинутой вкладки потерян — иначе следующий переход снова
		// спросил бы про те же несохранённые изменения.
		setDirty(false)
	}

	return (
		<Box sx={{ flexGrow: 1, overflow: 'auto' }}>
			<Box sx={{ px: 3, pt: 3 }}>
				<Typography variant='h5' sx={{ fontWeight: 700, color: '#1f2937' }}>
					Уведомления
				</Typography>
				<Typography variant='body2' sx={{ color: '#6b7280', display: { xs: 'none', sm: 'block' } }}>
					Управляйте подписками, напоминаниями о сроках и рассылками от бота
				</Typography>
			</Box>

			{visibleTabs.length > 1 && (
				<Tabs
					value={resolvedTab}
					onChange={(_, value: TabKey) => handleTabChange(value)}
					sx={{ px: 3, borderBottom: '1px solid #e5e7eb' }}
				>
					{visibleTabs.map(tab => (
						<Tab key={tab} value={tab} label={TAB_LABELS[tab]} sx={{ textTransform: 'none', fontWeight: 600 }} />
					))}
				</Tabs>
			)}

			<Box sx={{ p: 3 }}>
				{resolvedTab === 'subscriptions' && <SubscriptionsTab onDirtyChange={setDirty} />}
				{resolvedTab === 'deadlines' && <DeadlineRemindersTab onDirtyChange={setDirty} />}
				{resolvedTab === 'reminders' && realm?.id && (
					<PriorityRemindersTab realmId={realm.id} onDirtyChange={setDirty} />
				)}
				{resolvedTab === 'broadcast' && realm?.id && <BroadcastTab realmId={realm.id} />}
			</Box>

			<Dialog open={Boolean(pendingTab)} onClose={() => setPendingTab(null)}>
				<DialogTitle>Несохранённые изменения</DialogTitle>
				<DialogContent>
					<DialogContentText>
						Изменения на вкладке «{TAB_LABELS[resolvedTab]}» не сохранены. Перейти на вкладку «
						{TAB_LABELS[pendingTab ?? resolvedTab]}» и потерять их?
					</DialogContentText>
				</DialogContent>
				<DialogActions>
					<Button onClick={() => setPendingTab(null)} color='inherit' sx={{ textTransform: 'none' }}>
						Отмена
					</Button>
					<Button onClick={confirmSwitch} color='error' variant='contained' sx={{ textTransform: 'none' }}>
						Перейти
					</Button>
				</DialogActions>
			</Dialog>
		</Box>
	)
}