import { useMemo } from 'react'

import { useGetAllSiteLocationsQuery, useGetAllSitesQuery } from '@/features/sites/sitesApiSlice'

export type PlaceOption =
	| { kind: 'site'; key: string; siteId: string; siteName: string; isHidden: boolean }
	| {
			kind: 'location'
			key: string
			siteId: string
			siteName: string
			isHidden: boolean
			locationId: string
			locationName: string
	  }

const byName = (a: string, b: string) => a.localeCompare(b, 'ru')

export const placeOptionLabel = (option: PlaceOption) =>
	option.kind === 'site' ? option.siteName : `${option.siteName} · ${option.locationName}`

// Сплющенный список мест: площадка, сразу её локации, следующая площадка.
// Используется и одиночным селектором форм, и мультиселектом фильтра.
export const usePlaceOptions = () => {
	const { data: sitesData, isLoading: sitesLoading } = useGetAllSitesQuery({ includeHidden: true })
	const { data: locationsData, isLoading: locationsLoading } = useGetAllSiteLocationsQuery({ includeHidden: true })

	const options = useMemo<PlaceOption[]>(() => {
		const sites = (sitesData?.data ?? []).filter(site => !site.isArchived)
		const locations = locationsData?.data ?? []
		const bySite = new Map<string, typeof locations>()
		for (const location of locations) {
			const list = bySite.get(location.siteId) ?? []
			list.push(location)
			bySite.set(location.siteId, list)
		}

		const result: PlaceOption[] = []
		for (const site of [...sites].sort((a, b) => byName(a.name, b.name))) {
			result.push({
				kind: 'site',
				key: `site:${site.id}`,
				siteId: site.id,
				siteName: site.name,
				isHidden: site.isHidden,
			})
			for (const location of (bySite.get(site.id) ?? []).sort((a, b) => byName(a.name, b.name))) {
				result.push({
					kind: 'location',
					key: `location:${location.id}`,
					siteId: site.id,
					siteName: site.name,
					isHidden: site.isHidden,
					locationId: location.id,
					locationName: location.name,
				})
			}
		}
		return result
	}, [sitesData?.data, locationsData?.data])

	return { options, isLoading: sitesLoading || locationsLoading }
}
