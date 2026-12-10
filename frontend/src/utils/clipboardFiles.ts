// Файлы из буфера обмена (скриншот, файл из проводника). Опираться на
// navigator.clipboard нельзя: на LAN без TLS это не secure context и API нет.
// В событии paste clipboardData доступен всегда, поэтому Ctrl+V работает везде,
// в том числе без HTTPS.
// Возвращает null, если файлов нет: текстовую вставку вызывающий не гасит.
export const clipboardFiles = (event: ClipboardEvent): File[] | null => {
	const data = event.clipboardData
	if (!data) return null
	if (data.files && data.files.length > 0) return Array.from(data.files)

	// Скриншот в разных браузерах может лежать только в items, а не в files.
	const fromItems = Array.from(data.items ?? [])
		.filter(item => item.kind === 'file')
		.map(item => item.getAsFile())
		.filter((file): file is File => file !== null)
	return fromItems.length > 0 ? fromItems : null
}
