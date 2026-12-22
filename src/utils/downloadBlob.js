/** Saves a blob as a file on the user's computer. */
export function downloadBlob(blob, filename) {
  const url = URL.createObjectURL(blob)
  const anchor = document.createElement('a')
  anchor.href = url
  anchor.download = filename
  document.body.appendChild(anchor)
  anchor.click()
  anchor.remove()
  // The download has to start first.
  setTimeout(() => URL.revokeObjectURL(url), 10_000)
}
