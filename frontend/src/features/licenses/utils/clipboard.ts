// Копирование в буфер обмена: на LAN без TLS navigator.clipboard недоступен,
// поэтому fallback через временный textarea + execCommand (как в FileDropZone).
export const copyTextToClipboard = async (text: string): Promise<void> => {
	try {
		await navigator.clipboard.writeText(text)
	} catch {
		const textarea = document.createElement('textarea')
		textarea.value = text
		document.body.appendChild(textarea)
		textarea.select()
		document.execCommand('copy')
		textarea.remove()
	}
}
