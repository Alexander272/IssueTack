// Границы нативных полей дат в плагине. Нужны, чтобы ручной ввод не давал
// нереальные значения: Chromium разрешает в <input type="date"/"datetime-local">
// расширенные годы, а срок «0583» или «3600» бэкенд либо не разберёт, либо
// запишет в заявку. Одновременно эти границы держат год четырёхзначным (max).
//
// Срок выполнения — с сегодняшнего дня (время не прошло) и не дальше 10 лет:
// дальше — уже не планирование, а опечатка. Архив закрытых заявок — с 2000 года
// (раньше система не существовала) и не позже сегодняшнего дня.

const pad2 = (n: number) => String(n).padStart(2, '0')

// localDate форматирует локальную дату как YYYY-MM-DD (без UTC-сдвига).
const localDate = (d: Date): string =>
	`${d.getFullYear()}-${pad2(d.getMonth() + 1)}-${pad2(d.getDate())}`

// dueDateMin — начало сегодняшнего дня: сегодняшний срок ещё допустим.
export const dueDateMin = (): string => `${localDate(new Date())}T00:00`

// dueDateMax — конец дня через 10 лет. setFullYear, а не Date.UTC-арифметика,
// чтобы не потерять день на переходе через високосный год.
export const dueDateMax = (): string => {
	const d = new Date()
	d.setFullYear(d.getFullYear() + 10)
	return `${localDate(d)}T23:59`
}

// ARCHIVE_DATE_MIN — нижняя граница фильтров архива.
export const ARCHIVE_DATE_MIN = '2000-01-01'

// archiveDateMax — сегодняшний день: закрыть заявку в будущем нельзя.
export const archiveDateMax = (): string => localDate(new Date())

// clampArchiveDate держит значение фильтра в диапазоне архива. Атрибуты
// min/max ограничивают календарь, но ручной ввод в фильтр (он не отправляет
// форму, поэтому браузерная валидация не срабатывает) всё равно проходит в
// onChange. Обрезаем по краям на blur, а не на каждый символ: иначе набор года
// с нуля («2» → 0002) сразу прыгал бы в 2000-01-01.
export const clampArchiveDate = (value: string): string => {
	if (!value) return value
	if (value < ARCHIVE_DATE_MIN) return ARCHIVE_DATE_MIN
	const max = archiveDateMax()
	return value > max ? max : value
}
