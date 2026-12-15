import { type FC } from 'react'
import { Box, Stack, Typography } from '@mui/material'
import { ArrowRightIcon } from 'lucide-mui'

import { Loader } from '@/components/Fallback/Loader'
import { getDate } from '@/utils/date'
import { useGetLicenseKeyHistoryQuery } from '../licensesApiSlice'
import { DetailCard } from './DetailCard'
import { SecretValue } from './SecretValue'

// Бэкенд без license:write отдаёт оба ключа маской из восьми точек.
const isMaskedKey = (value: string) => value === '••••••••'

type Props = {
	licenseId: string
}

// Вкладка истории ключей: смена ключа фиксируется при продлении (сервис пишет
// строку в той же транзакции, что и обновление лицензии). Без license:write
// бэкенд отдаёт оба ключа маской — видны только даты и автор.
export const LicenseKeyHistoryTab: FC<Props> = ({ licenseId }) => {
	const { data, isLoading } = useGetLicenseKeyHistoryQuery(licenseId)
	const history = data?.data ?? []

	if (isLoading) {
		return (
			<Box sx={{ py: 6, display: 'flex', justifyContent: 'center' }}>
				<Loader />
			</Box>
		)
	}

	return (
		<DetailCard title={`История ключей (${history.length})`}>
			{history.length === 0 ? (
				<Typography variant='body2' sx={{ color: '#6b7280' }}>
					Ключ ещё ни разу не менялся. Смена при продлении запишется сюда автоматически.
				</Typography>
			) : (
				<Stack spacing={1.25}>
					{history.map(entry => (
						<Box
							key={entry.id}
							sx={{
								display: 'flex',
								alignItems: 'center',
								gap: 1.5,
								px: 2,
								py: 1.5,
								border: '1px solid #e9eef5',
								borderRadius: '12px',
								flexWrap: 'wrap',
							}}
						>
							<Box sx={{ display: 'flex', alignItems: 'center', gap: 1, flexWrap: 'wrap', flexGrow: 1, minWidth: 220 }}>
								<SecretValue value={entry.oldKey} masked={isMaskedKey(entry.oldKey)} />
								<ArrowRightIcon sx={{ fontSize: 14, color: '#94a3b8', flexShrink: 0 }} />
								<SecretValue value={entry.newKey} masked={isMaskedKey(entry.newKey)} />
							</Box>
							<Typography variant='body2' sx={{ color: '#6b7280', whiteSpace: 'nowrap' }}>
								{getDate(entry.createdAt)}
								{entry.changedByName ? ` · ${entry.changedByName}` : ''}
							</Typography>
						</Box>
					))}
				</Stack>
			)}
		</DetailCard>
	)
}
