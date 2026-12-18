import dayjs from 'dayjs'

// formatForecastMonth — человекочитаемая подпись месяца «2026-12» -> «дек 2026».
export const formatForecastMonth = (month: string) => dayjs(`${month}-01`).format('MMM YYYY')
