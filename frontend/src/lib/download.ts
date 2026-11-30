/** Saves a file the page made. The object URL is revoked a moment later, not
 * right after the click: some browsers start the download after it. */
export function downloadFile(name: string, data: Blob): void {
  const url = URL.createObjectURL(data)
  const a = document.createElement('a')
  a.href = url
  a.download = name
  a.click()
  setTimeout(() => URL.revokeObjectURL(url), 1000)
}
